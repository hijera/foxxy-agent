package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

func newLoadTestManager(t *testing.T, root string, fs *FileStore) *Manager {
	t.Helper()
	return NewManager(&config.Config{}, nil, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)), root, fs)
}

// A session that is already live must survive a load: rebuilding a second
// State for the same id puts two writers on one bundle, and the replacement's
// snapshot was read before the running turn's messages landed, so its saves
// overwrite the history the live state is still producing.
func TestSessionLoadKeepsLiveSession(t *testing.T) {
	root := t.TempDir()
	fs := &FileStore{Root: root}
	mgr := newLoadTestManager(t, root, fs)

	dir, err := fs.EnsureLayout("s1")
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	live := &State{ID: "s1", CWD: root, SessionDir: dir}
	live.AddMessage(llm.Message{Role: llm.RoleUser, Content: "hello"})
	live.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "ok"})
	if err := fs.Save(live); err != nil {
		t.Fatalf("save: %v", err)
	}
	// A message the turn produced but has not persisted yet - the window the
	// racing load used to read an empty snapshot over a live history.
	live.AddMessage(llm.Message{Role: llm.RoleUser, Content: "unflushed"})
	if _, ok := mgr.registerSession("s1", live); !ok {
		t.Fatalf("registerSession: live state did not win an empty map")
	}

	res, err := mgr.HandleSessionLoad(context.Background(), acp.SessionLoadParams{SessionID: "s1"})
	if err != nil {
		t.Fatalf("HandleSessionLoad: %v", err)
	}
	if res == nil {
		t.Fatalf("HandleSessionLoad returned no result")
	}
	if got := mgr.SessionByID("s1"); got != live {
		t.Fatalf("session/load replaced the live state")
	}
	if msgs := live.GetMessages(); len(msgs) != 3 {
		t.Fatalf("live history lost messages: %d left", len(msgs))
	}
}

// A cold load still reads the bundle, and a second load of the now-live
// session returns the same state instead of rebuilding it.
func TestSessionLoadColdReadsSnapshot(t *testing.T) {
	root := t.TempDir()
	fs := &FileStore{Root: root}
	mgr := newLoadTestManager(t, root, fs)

	dir, err := fs.EnsureLayout("s1")
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	st := &State{ID: "s1", CWD: root, SessionDir: dir}
	st.AddMessage(llm.Message{Role: llm.RoleUser, Content: "hello"})
	st.AddMessage(llm.Message{Role: llm.RoleAssistant, Content: "ok"})
	if err := fs.Save(st); err != nil {
		t.Fatalf("save: %v", err)
	}

	if _, err := mgr.HandleSessionLoad(context.Background(), acp.SessionLoadParams{SessionID: "s1"}); err != nil {
		t.Fatalf("HandleSessionLoad: %v", err)
	}
	got := mgr.SessionByID("s1")
	if got == nil || got == st {
		t.Fatalf("expected a freshly loaded state, got %v", got)
	}
	if msgs := got.GetMessages(); len(msgs) != 2 {
		t.Fatalf("expected 2 messages from the snapshot, got %d", len(msgs))
	}

	if _, err := mgr.HandleSessionLoad(context.Background(), acp.SessionLoadParams{SessionID: "s1"}); err != nil {
		t.Fatalf("second HandleSessionLoad: %v", err)
	}
	if mgr.SessionByID("s1") != got {
		t.Fatalf("a second load replaced the live state")
	}
}

// registerSession is compare-and-swap: the first writer keeps the slot, a
// loser is handed back so its caller can discard the duplicate state.
func TestRegisterSessionKeepsFirstWriter(t *testing.T) {
	mgr := newLoadTestManager(t, t.TempDir(), nil)
	a, b := &State{ID: "s1"}, &State{ID: "s1"}

	if w, ok := mgr.registerSession("s1", a); !ok || w != a {
		t.Fatalf("first registration must win")
	}
	if w, ok := mgr.registerSession("s1", b); ok || w != a {
		t.Fatalf("a second writer must not replace the live session")
	}
}

// What a surface lets go of is set aside once and handed back once: the
// registration of the next load takes it, a change written to a state already
// let go of is set aside with it, and a session being deleted leaves nothing
// behind, live or not (#362).
func TestKeptProcessSettingsFollowTheSessionsLife(t *testing.T) {
	mgr := newLoadTestManager(t, t.TempDir(), nil)
	first := &State{ID: "s1"}
	first.SetPermissionMode("bypass")
	first.ArmTurnOverride(SettingModel, "p/m", 2)
	if _, ok := mgr.registerSession("s1", first); !ok {
		t.Fatal("registerSession lost an empty map")
	}
	mgr.ForgetLiveSession("s1")
	kept, ok := mgr.keptProcessSettings("s1")
	if !ok || kept.permissionMode != "bypass" || kept.armed[SettingModel].turnsLeft != 2 {
		t.Fatalf("set aside %+v (%v), want bypass and the model armed for 2 turns", kept, ok)
	}

	// A change that reaches the state after it was let go of is set aside too.
	first.SetPermissionMode("accept_edits")
	mgr.keepIfLetGo("s1", first)
	if kept, _ := mgr.keptProcessSettings("s1"); kept.permissionMode != "accept_edits" {
		t.Fatalf("a change to a state let go of was lost: %+v", kept)
	}

	again := &State{ID: "s1"}
	if _, ok := mgr.registerSession("s1", again); !ok {
		t.Fatal("registerSession did not take the id back")
	}
	if _, ok := mgr.keptProcessSettings("s1"); ok {
		t.Fatal("the registration left the set-aside settings behind")
	}

	// Deleted while nothing holds it live: the set-aside entry goes too.
	again.SetPermissionMode("bypass")
	mgr.ForgetLiveSession("s1")
	if _, ok := mgr.keptProcessSettings("s1"); !ok {
		t.Fatal("nothing set aside for the second let-go")
	}
	mgr.markDeleting([]string{"s1"}, true)
	mgr.ForgetLiveSession("s1")
	mgr.markDeleting([]string{"s1"}, false)
	if _, ok := mgr.keptProcessSettings("s1"); ok {
		t.Fatal("a deleted session left its settings set aside")
	}
}

func TestSessionLoadRejectsSnapshotDeletedBeforeRegistration(t *testing.T) {
	fs, old := savedState(t, "sess_reused", 2)
	m := newLoadTestManager(t, t.TempDir(), fs)
	m.testHooks.afterSnapshotRead = func() {
		if err := m.DeleteSessionTree(old.ID, nil); err != nil {
			t.Fatal(err)
		}
		// The same path exists again before the load resumes. A stat alone
		// cannot distinguish the two lifetimes.
		dir, err := fs.EnsureLayout(old.ID)
		if err != nil {
			t.Fatal(err)
		}
		replacement := &State{ID: old.ID, SessionDir: dir, CWD: t.TempDir(), Mode: ModeAgent}
		replacement.SetTitleAuto("replacement")
		if err := fs.Save(replacement); err != nil {
			t.Fatal(err)
		}
	}
	_, err := m.HandleSessionLoad(t.Context(), acp.SessionLoadParams{SessionID: old.ID, CWD: t.TempDir()})
	if stale := m.SessionByID(old.ID); stale != nil {
		stale.SetTitleAuto("stale")
	}
	snap, readErr := fs.ReadSnapshot(old.ID)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !errors.Is(err, ErrSessionGone) || m.SessionByID(old.ID) != nil || snap.Meta.TitleAuto != "replacement" {
		t.Fatalf("load error=%v, live=%t, title=%q", err, m.SessionByID(old.ID) != nil, snap.Meta.TitleAuto)
	}
}

func TestSessionLoadMissingIDsDoNotRetainDeletionFlags(t *testing.T) {
	root := t.TempDir()
	fs := &FileStore{Root: root}
	mgr := newLoadTestManager(t, root, fs)
	for i := range 256 {
		_, err := mgr.HandleSessionLoad(t.Context(), acp.SessionLoadParams{SessionID: fmt.Sprintf("sess_absent_%d", i)})
		if err == nil {
			t.Fatal("unexpected success")
		}
	}
	fs.msgCacheMu.Lock()
	defer fs.msgCacheMu.Unlock()
	if n := len(fs.bundleDeletions); n > 0 {
		t.Errorf("%d stale flags after 256 missed loads", n)
	}
}
