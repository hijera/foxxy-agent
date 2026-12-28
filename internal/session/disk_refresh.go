package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

// fork(session-disk-refresh): one bundle, two processes.
//
// A session is a folder under the home, and nothing stops two processes from
// holding it live at once: an editor panel's `foxxycode http` keeps the chat it
// shows, and the Telegram gateway can /resume the same session into a chat.
// The turn lock is a file lock, so the two never run a turn at the same time,
// but each keeps the history it read in memory. Without a check, the process
// that ran its turn second re-read nothing, answered on a history missing the
// other one's turn, and its save put that shorter history back on disk.
//
// Two guards close it, both keyed on what this State last knew the file to be:
//   - a turn re-reads the bundle when messages.json changed since then
//     (refreshFromDiskIfChanged, taken under the turn lock);
//   - a save of a State whose history has not moved since then does not
//     rewrite a file somebody else changed (FileStore.Save): a mode switch in
//     a stale panel must not undo the other process's turn.
//
// "Changed" is read from the content, not only from the stamp. Rewind and
// undo persist a rewrite identity with the transcript. Without a new identity,
// a file that is gone or holds a proper prefix of this State's history is older than
// this State, not newer: an older build without these guards wrote its stale
// copy back, or somebody deleted the file. Then this State's history is the
// one worth keeping, and the save writes it back as it always did.
//
// A State that did change its history in memory - the direct
// /v1/chat/completions path replaces it with the client's before it locks -
// is left alone by both: its history is the one the caller asked for, and the
// last writer wins, as before.

// diskStamp is what messages.json looked like when this State last read it
// or a save wrote or confirmed it, with the message revisions the in-memory
// history had at that moment.
type diskStamp struct {
	set     bool
	exists  bool
	size    int64
	modTime time.Time
	rev     uint64
	editRev uint64
}

type sidecarRevisions struct {
	plan, uiLog, grants uint64
}

func (s *State) sidecarVersions() (sidecarRevisions, sidecarRevisions) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sidecarRev, s.savedSidecarRev
}

func (s *State) markSidecarsSaved(revs sidecarRevisions, plan, uiLog, grants bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if plan {
		s.savedSidecarRev.plan = revs.plan
	}
	if uiLog {
		s.savedSidecarRev.uiLog = revs.uiLog
	}
	if grants {
		s.savedSidecarRev.grants = revs.grants
	}
}

func (s *State) markRestoredSidecarsSaved() {
	s.mu.Lock()
	s.savedSidecarRev = s.sidecarRev
	s.mu.Unlock()
}

// statMessages describes the bundle's messages.json as a stamp without
// revisions. A missing file is a state of its own, so a history written later
// by another process still reads as a change.
func statMessages(dir string) diskStamp {
	stamp, _ := statDiskFile(filepath.Join(dir, messagesFile))
	return stamp
}

func statMeta(dir string) diskStamp {
	stamp, _ := statDiskFile(filepath.Join(dir, sessionMetaFile))
	return stamp
}

func statDiskFile(path string) (diskStamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		return diskStamp{set: true}, err
	}
	return diskStamp{set: true, exists: true, size: st.Size(), modTime: st.ModTime()}, nil
}

// sameFile reports whether two stamps describe the same file contents.
func (d diskStamp) sameFile(o diskStamp) bool {
	if d.exists != o.exists {
		return false
	}
	return !d.exists || (d.size == o.size && d.modTime.Equal(o.modTime))
}

// setDiskStamp records the file as seen, together with the revisions the
// history had when it was.
func (s *State) setDiskStamp(messages, meta diskStamp, rev, editRev uint64) {
	messages.rev, messages.editRev = rev, editRev
	s.mu.Lock()
	s.diskMsgs = messages
	s.diskMeta = meta
	s.mu.Unlock()
}

// stampCurrentDisk records the file as seen together with the history's
// current revisions: the two describe the same conversation right now.
func (s *State) stampCurrentDisk(messages, meta diskStamp) {
	s.mu.Lock()
	messages.rev, messages.editRev = s.msgRev, s.msgEditRev
	s.diskMsgs = messages
	s.diskMeta = meta
	s.mu.Unlock()
}

func (s *State) stampCurrentMeta(meta diskStamp) {
	s.mu.Lock()
	s.diskMeta = meta
	s.mu.Unlock()
}

func (s *State) stampCurrentMessages(file diskStamp, rev, editRev uint64) {
	file.rev, file.editRev = rev, editRev
	s.mu.Lock()
	s.diskMsgs = file
	s.mu.Unlock()
}

// SessionCreatedAt identifies this bundle across reloads. Legacy bundles
// and sessions that have not yet been saved have no creation stamp.
func (s *State) SessionCreatedAt() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.persistedMeta == nil {
		return ""
	}
	return s.persistedMeta.CreatedAt
}

func (s *State) lastPersistedMeta() (SessionMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.persistedMeta == nil {
		return SessionMeta{}, false
	}
	return *s.persistedMeta, true
}

func (s *State) recordPersistedMeta(meta SessionMeta) {
	s.mu.Lock()
	s.persistedMeta = &meta
	s.mu.Unlock()
}

// staleAgainstDisk reports whether messages.json holds a newer conversation
// than this State: the file changed since this State last saw it, the history
// in memory stayed where it was then, and what the file holds now is not an
// older copy of it (diskHistoryIsNewer).
func (s *State) staleAgainstDisk(dir string, msgs []llm.Message, rev, editRev uint64, rewriteID string) bool {
	s.mu.RLock()
	stamp := s.diskMsgs
	s.mu.RUnlock()
	if !stamp.set || stamp.rev != rev || stamp.editRev != editRev {
		return false
	}
	if stamp.sameFile(statMessages(dir)) {
		return false
	}
	disk := readMessagesAt(dir)
	return isNewHistoryRewrite(disk.RewriteID, rewriteID) || diskHistoryIsNewer(disk.Messages, msgs)
}

// readMessagesAt decodes the transcript and its rewrite identity together.
// Callers that make destructive decisions must use readMessagesFileAt so a
// damaged transcript cannot be mistaken for an empty one.
func readMessagesAt(dir string) messagesFileData {
	wrap, _ := readMessagesFileAt(dir)
	return wrap
}

func readMessagesFileAt(dir string) (messagesFileData, error) {
	b, err := readFileWithRetry(filepath.Join(dir, messagesFile))
	if err != nil {
		return messagesFileData{}, err
	}
	var wrap messagesFileData
	if err := json.Unmarshal(b, &wrap); err != nil {
		return messagesFileData{}, fmt.Errorf("messages.json: %w", err)
	}
	return wrap, nil
}

func isNewHistoryRewrite(disk, local string) bool {
	return disk != "" && disk != local
}

// TranscriptView is the history and undo offer from one transcript read.
type TranscriptView struct {
	Messages []llm.Message
	Revision uint64
	UILog    []UILogEntry
	Undo     *RewindUndoOffer
}

// ReadTranscript sees a rewind or undo written by another process without
// contending with prompt admission or changing the live session.
func (m *Manager) ReadTranscript(st *State) TranscriptView {
	dir := st.GetPersistedSessionDir()
	st.mu.RLock()
	view := TranscriptView{
		Messages: append([]llm.Message(nil), st.Messages...),
		Revision: st.msgRev,
		UILog:    append([]UILogEntry(nil), st.UILog...),
	}
	stamp, rewriteID := st.diskMsgs, st.historyRewriteID
	clean := stamp.set && stamp.rev == st.msgRev && stamp.editRev == st.msgEditRev
	st.mu.RUnlock()
	if dir == "" || st.IsReadOnlyTranscript() {
		return view
	}
	if m.store != nil && clean && !m.SessionTurnActiveInProcess(st.ID) && !stamp.sameFile(statMessages(dir)) {
		if disk, err := m.store.readSnapshotAt(dir, st.ID); err == nil && isNewHistoryRewrite(disk.HistoryRewriteID, rewriteID) {
			view.Messages = disk.Messages
			view.UILog = disk.UILog
			view.Revision++
			rewriteID = disk.HistoryRewriteID
		}
	}
	snap := readRewindUndoSnapshot(dir)
	if snap != nil && (snap.ID == "" || snap.ID == rewriteID) {
		if id := snap.snapshotID(); id != "" && rewindUndoValid(view.Messages, snap) {
			view.Undo = &RewindUndoOffer{SnapshotID: id, UserMessageIndex: snap.UserMessageIndex}
		}
	}
	return view
}

// diskHistoryIsNewer reports whether the history read from disk is newer than
// ours: anything except no history at all or a prefix of ours, which is where
// an older writer - or a deleted file - leaves the bundle.
func diskHistoryIsNewer(disk, ours []llm.Message) bool {
	if len(disk) == 0 || len(disk) > len(ours) {
		return len(disk) > 0
	}
	for i := range disk {
		a, errA := json.Marshal(disk[i])
		b, errB := json.Marshal(ours[i])
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			return true
		}
	}
	return false
}

// restorePersistedFields copies what a bundle stores into st without
// persisting anything: the history, the plan, the grants, the UI log and the
// meta fields a client can change. Loading a bundle and refreshing a live
// session from it share it, so the two cannot drift apart.
func restorePersistedNonMessageFields(st *State, snap *LoadedSnapshot) {
	mode := Mode(snap.Meta.Mode)
	if !IsValidMode(string(mode)) {
		mode = ModeAgent
	}
	st.RestoreMetaWithoutPersist(mode, snap.Meta.SelectedModelID, snap.Meta.SelectedReasoning, snap.Meta.SelectedToolset, snap.Meta.AgentMemory)
	if !snap.Meta.IsSubagentRun() && !snap.Meta.SchedulerRun && config.IsPermissionMode(snap.Meta.SessionPermissionMode) {
		st.RestorePermissionModeWithoutPersist(snap.Meta.SessionPermissionMode)
	}
	st.SetTitlePinnedWithoutPersist(snap.Meta.TitlePinned)
	st.SetTagsWithoutPersist(snap.Meta.Tags)
	st.SetArchivedWithoutPersist(snap.Meta.Archived, snap.Meta.ArchivedAt)
	st.SetOriginWithoutPersist(snap.Meta.Origin)
	st.SetPinnedWithoutPersist(snap.Meta.Pinned, snap.Meta.PinnedAt, snap.Meta.PinnedRank)
	st.RestoreHookContextWithoutPersist(snap.Meta.HookContext)
	st.SetTitleAutoWithoutPersist(snap.Meta.TitleAuto)
	st.SetPlanWithoutPersist(snap.Plan)
	st.RestorePermissionGrantsWithoutPersist(snap.PermissionCommands, snap.PermissionWriteKeys, snap.PermissionHTTPKeys)
	st.RestoreUILogWithoutPersist(snap.UILog)
	st.markRestoredSidecarsSaved()
	st.recordPersistedMeta(snap.Meta)
}

func restorePersistedFields(st *State, snap *LoadedSnapshot) {
	restorePersistedNonMessageFields(st, snap)
	st.replaceMessagesWithoutPersist(snap.Messages, &snap.HistoryRewriteID)
}

// refreshFromDiskIfChanged re-reads a live session whose messages.json another
// process changed since this State last saw it. It runs under the turn lock,
// so the other process is not in a turn and the file is not moving.
//
// The State is refreshed in place rather than replaced: the turn about to run
// holds this pointer, and so do the MCP clients, the sender and the queue a
// fresh State would not have.
func (m *Manager) refreshFromDiskIfChanged(st *State) {
	if m == nil || m.store == nil || st == nil || st.SessionDir == "" || st.Subagent() != nil {
		return
	}
	st.mu.RLock()
	stamp, metaStamp, rev, editRev, rewriteID := st.diskMsgs, st.diskMeta, st.msgRev, st.msgEditRev, st.historyRewriteID
	st.mu.RUnlock()
	if !stamp.set || stamp.rev != rev || stamp.editRev != editRev {
		return
	}
	// Stat before the read: a write racing the read then still reads as a
	// change the next time, instead of being stamped as already seen.
	file, metaFile := statMessages(st.SessionDir), statMeta(st.SessionDir)
	msgsChanged, metaChanged := !stamp.sameFile(file), !metaStamp.sameFile(metaFile)
	if !msgsChanged && !metaChanged {
		return
	}
	snap, err := m.store.readSnapshotAt(st.SessionDir, st.ID)
	if err != nil {
		m.log.Warn("session changed on disk; re-reading it failed", "session", st.ID, "error", err)
		return
	}
	rewritten := msgsChanged && isNewHistoryRewrite(snap.HistoryRewriteID, rewriteID)
	ours := st.GetMessages()
	if msgsChanged && !rewritten && !diskHistoryIsNewer(snap.Messages, ours) {
		// The file is older than this State: its next save writes it back.
		return
	}
	before := len(ours)
	if msgsChanged {
		restorePersistedFields(st, snap)
	} else {
		restorePersistedNonMessageFields(st, snap)
	}
	st.RestoreActivityFromSnapshot(snap.Meta.ActivitySeq, snap.Meta.ReadActivitySeq, snap.Meta.LastErrorSeq)
	st.stampCurrentDisk(file, metaFile)
	restoreContextBreakdown(st)
	m.sendContextUsageUpdate(st.ID, st)
	m.log.Info("session changed on disk by another process; re-read it before the turn",
		"session", st.ID, "messages_before", before, "messages", len(snap.Messages))
}
