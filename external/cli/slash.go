//go:build cli

package cli

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/cli/tui"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// dispatchSlash intercepts client-side slash commands. Returns true when the
// text was handled locally; /compact, /plugin, skill commands and settings
// commands followed by a message fall through to the agent.
func (a *App) dispatchSlash(text string) bool {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return false
	}
	fields := strings.Fields(trimmed)
	cmd := strings.TrimPrefix(fields[0], "/")
	if cmd == "mode" {
		if len(fields) > 1 && a.knownMode(fields[1]) {
			mode := fields[1]
			a.applySettings(session.SettingsChange{Mode: &mode})
		} else {
			a.openModeSelector()
		}
		return true
	}
	if a.dispatchSettings(text, fields) {
		return true
	}
	switch cmd {
	case "resume":
		a.openResumeSelector()
		return true
	case "new":
		a.newSession()
		return true
	case "theme":
		a.openThemeSelector()
		return true
	case "hotkeys":
		a.showHotkeys()
		return true
	case "queue":
		a.dispatchQueueCommand(strings.Join(fields[1:], " "))
		return true
	case "usage":
		a.showUsage()
		return true
	case "tasks":
		a.openTasksOverlay()
		return true
	case "mcp":
		a.openMCP()
		return true
	case "goal":
		// A bare /goal opens the goal menu; anything after it is a command
		// the session manager answers, sent like a prompt.
		if len(fields) == 1 {
			a.openGoalMenu()
			return true
		}
		return false
	case "docs", "help":
		a.openDocsOverlay(strings.Join(fields[1:], " "))
		return true
	case "quit", "exit":
		a.requestQuit(nil)
		return true
	}
	return false
}

// dispatchSettings handles the settings commands (session.ParseSettingsCommands):
// /model, /reasoning (/effort), /think, /nothink, /agent, /plan, /ask and
// /permissions, with --once or --count=N. A bare /model, /reasoning or
// /permissions opens its picker. Commands followed by a message are not
// taken here: the prompt goes to the agent, whose manager takes them before
// the turn that message starts, so both halves land in the same turn.
func (a *App) dispatchSettings(text string, fields []string) bool {
	trimmed := strings.TrimSpace(text)
	cmd, ok := session.LookupSettingsCommand(fields[0])
	if !ok {
		return false
	}
	if len(fields) == 1 {
		switch cmd.Setting {
		case session.SettingModel:
			a.openModelSelector()
			return true
		case session.SettingReasoning:
			if cmd.Name == "reasoning" {
				if a.busyWithLocalShell() {
					return true
				}
				a.openReasoningSelector()
				return true
			}
		case session.SettingPermissionMode:
			a.openPermissionSelector()
			return true
		case session.SettingToolset:
			a.openToolsetSelector()
			return true
		}
	}
	line, err := session.ParseSettingsCommands(trimmed)
	if err != nil {
		a.restoreDraft(text)
		a.appendStatus(roleWarning, err.Error())
		return true
	}
	if line.Empty() || strings.TrimSpace(line.Rest) != "" {
		// A typed "/model <id> <prompt>" is a session-scoped pick on this
		// surface even though the manager applies it inside the turn: the
		// console remembers it like a menu pick (turn-scoped forms live in
		// line.Turns and never reach this).
		if m := line.Session.Model; m != nil && slices.Contains(a.modelIDs(), *m) {
			a.rememberModel(*m)
		}
		return false
	}
	if a.busyWithLocalShell() {
		a.restoreDraft(text)
		return true
	}
	// Bare session-scoped commands (e.g. "/model <id>") are remembered
	// before the worker runs, so a following "/new" does not race the file.
	if m := line.Session.Model; m != nil && slices.Contains(a.modelIDs(), *m) {
		a.rememberModel(*m)
	}
	changes := make([]session.SettingsChange, 0, 1+len(line.Turns))
	if !line.Session.Empty() {
		changes = append(changes, line.Session)
	}
	changes = append(changes, line.Turns...)
	a.applySettings(changes...)
	return true
}

// A standalone permission pick can pass a compound command waiting for
// image delivery. Serialize only the actual permission writes, so a newer
// successful pick cannot be undone by the delayed command.
type permissionOrder struct {
	next    uint64 // assigned by the UI before dispatch
	mu      sync.Mutex
	applied atomic.Uint64 // UI can check completion without waiting on I/O
}

func (a *App) nextPermission() (*permissionOrder, uint64) {
	if a.permissionOrder == nil {
		a.permissionOrder = make(map[string]*permissionOrder)
	}
	order := a.permissionOrder[a.sessionID]
	if order == nil {
		order = &permissionOrder{}
		a.permissionOrder[a.sessionID] = order
	}
	order.next++
	return order, order.next
}

// An inline permission command belongs to the original submission, even
// when it waits for a selector, a queue choice or a busy-session retry.
type promptPermission struct {
	order *permissionOrder
	seq   uint64
}

func (a *App) promptPermission(text string) promptPermission {
	line, err := session.ParseSettingsCommands(text)
	if err != nil || line.Empty() {
		return promptPermission{}
	}
	hasPermission := func(c session.SettingsChange) bool { return c.PermissionMode != nil }
	if !hasPermission(line.Session) && !slices.ContainsFunc(line.Turns, hasPermission) {
		return promptPermission{}
	}
	order, seq := a.nextPermission()
	return promptPermission{order, seq}
}

func (p promptPermission) current(text string) string {
	if p.order == nil || p.order.applied.Load() <= p.seq {
		return text
	}
	line, err := session.ParseSettingsCommands(text)
	if err != nil || line.Empty() {
		return text
	}
	changes := append([]session.SettingsChange{line.Session}, line.Turns...)
	for i := range changes {
		changes[i].PermissionMode = nil
	}
	if prefix := session.FormatSettingsCommands(changes); prefix != "" {
		return prefix + "\n" + line.Rest
	}
	return line.Rest
}

// applySettings sends settings changes to the manager in order. The notice
// comes back as a session_settings update (updates.go), which is where the
// footer follows the change too.
func (a *App) applySettings(changes ...session.SettingsChange) {
	sessionID := a.sessionID
	// Permission changes affect the next tool call of an active turn.
	// Keep them ordered with one another, even while a model is pending.
	permissions := len(changes) == 1 && changes[0].PermissionMode != nil &&
		changes[0].Model == nil && changes[0].Reasoning == nil && changes[0].Mode == nil && changes[0].Toolset == nil
	var order *permissionOrder
	var seq uint64
	if slices.ContainsFunc(changes, func(ch session.SettingsChange) bool { return ch.PermissionMode != nil }) {
		order, seq = a.nextPermission()
	}
	apply := func(ch session.SettingsChange) bool {
		if ch.PermissionMode != nil {
			order.mu.Lock()
			defer order.mu.Unlock()
			if seq < order.applied.Load() {
				ch.PermissionMode = nil
				if ch.Empty() {
					return true
				}
			}
		}
		ch.Source = "console"
		snap, err := a.mgr.ApplySessionSettings(context.Background(), sessionID, ch)
		if err != nil {
			_ = a.Sender().SendSessionUpdate(sessionID, statusErr{msg: err.Error()})
			return false
		}
		if ch.PermissionMode != nil {
			order.applied.Store(seq)
		}
		_ = a.Sender().SendSessionUpdate(sessionID, settingsApplied{settings: snap})
		return true
	}
	a.orderWrite(sessionID, permissions, func() bool {
		for _, ch := range changes {
			if !apply(ch) {
				return false
			}
		}
		return true
	})
}

func (a *App) orderSettings(sessionID string, apply func() bool) {
	a.orderWrite(sessionID, false, apply)
}

// Register each selection immediately. If a submission is waiting for its
// predecessor, start this worker only after the UI has dispatched that
// submission. Later submissions already belong to this selection.
func (a *App) orderWrite(id string, permissions bool, apply func() bool) {
	lane := &a.settingsTail
	if permissions {
		lane = &a.permissionTail
	}
	if *lane == nil {
		*lane = make(map[string]*settingsWrite)
	}
	tail := *lane
	prev := tail[id]
	write := &settingsWrite{done: make(chan struct{})}
	tail[id] = write
	start := func() {
		write.deferred = false
		sends := a.imageSends[id]
		if permissions {
			sends = nil
		} else {
			delete(a.imageSends, id)
		}
		sends.after(func() {
			a.workers.Go(func() {
				defer close(write.done)
				if prev != nil {
					select {
					case <-prev.done:
					case <-a.closed:
						return
					}
				}
				success := apply()
				a.postUI(func() {
					if tail[id] == write {
						delete(tail, id)
					}
					for _, resume := range write.waiting {
						resume(success)
					}
				})
			})
		})
	}
	if prev != nil && prev.deferred {
		write.deferred = true
		prev.waiting = append(prev.waiting, func(bool) { start() })
		return
	}
	start()
}

type settingsWrite struct {
	done     chan struct{}
	waiting  []func(bool)
	deferred bool
}

// Leave the UI responsive while a previous command selects the model.
// Freeze the attachments now, before the next edit or session switch.
func (a *App) waitForSettings(text string, independent []acp.ImagePartRef, menu bool, permission promptPermission, resume func(string, []acp.ImagePartRef)) bool {
	id := a.sessionID
	writes := []*settingsWrite{a.settingsTail[id], a.permissionTail[id]}
	if a.resumingSubmit || (writes[0] == nil && writes[1] == nil) {
		return false
	}
	files := append(independent, a.imagePartsFor(text)...)
	draft, _ := submittedDraft(text, files)
	a.holdPromptImages(text, independent, 1)
	// The submission itself occupies a place in the model sequence. Even
	// when only permissions are pending, a later model must wait for it.
	if a.settingsTail == nil {
		a.settingsTail = make(map[string]*settingsWrite)
	}
	gate := &settingsWrite{done: make(chan struct{}), deferred: true}
	a.settingsTail[id] = gate
	pending, success := 0, true
	var ready func(bool)
	ready = func(ok bool) {
		success = success && ok
		pending--
		if pending != 0 {
			return
		}
		// A later standalone permission can run ahead of this submission.
		// Let it finish before deciding whether the inline pick still applies.
		if tail := a.permissionTail[id]; permission.order != nil && tail != nil {
			pending++
			tail.waiting = append(tail.waiting, ready)
			return
		}
		defer func() {
			if a.settingsTail[id] == gate {
				delete(a.settingsTail, id)
			}
			close(gate.done)
			for _, next := range gate.waiting {
				next(success)
			}
		}()
		draft = permission.current(draft)
		if id != a.sessionID {
			if menu {
				return
			}
			r := a.otherReturns[id]
			r.holdPromptImages(text, independent, -1)
			r.holdReturn(queueResult{text: draft, images: files})
			a.saveReturns(id, r)
			return
		}
		a.holdPromptImages(text, independent, -1)
		if !success {
			if !menu {
				a.restoreRefusedDraft(draft, files, independent)
			}
			return
		}
		a.resumingSubmit = true
		defer func() { a.resumingSubmit = false }()
		resume(draft, independent)
	}
	for _, write := range writes {
		if write != nil {
			pending++
			write.waiting = append(write.waiting, ready)
		}
	}
	return true
}

// settingsApplied is an internal update carrying the snapshot a change
// answered with, so the footer follows it even when no event arrives (a
// remote server's events stream that is not connected).
type settingsApplied struct{ settings acp.SessionSettings }

// adoptSettingsSnapshot shows the settings of a session just entered, its
// permission mode and its turn overrides included (#362). Entering a session
// starts the version order over: the snapshots of the session left behind are
// dropped by their session id, not by their version.
func (a *App) adoptSettingsSnapshot(snap acp.SessionSettings) {
	a.settingsVersion = 0
	a.applySettingsSnapshot(snap)
}

// applySettingsSnapshot adopts a settings snapshot: the model and the
// reasoning the footer shows, the mode, the permission mode and the turn
// overrides. A snapshot older than the one already shown is dropped.
func (a *App) applySettingsSnapshot(snap acp.SessionSettings) {
	if snap.Version != 0 && snap.Version < a.settingsVersion {
		return
	}
	a.settingsVersion = snap.Version
	if snap.Model != "" {
		a.modelID = snap.Model
	}
	a.reasoning = snap.Reasoning
	if snap.Mode != "" {
		a.modeID = snap.Mode
		a.foot.SetSession("", a.modeID)
	}
	a.foot.SetSettings(snap.PermissionMode, snap.Overrides)
	a.foot.SetToolset(snap.Toolset)
	a.adoptToolsetOption(snap)
	a.refreshFooterModel()
	a.screen.RequestRender()
}

// adoptToolsetOption brings the toolset option in line with a settings
// snapshot: the presets and the session's toolset, or no option while the
// snapshot names no preset. It is how a console over --remote hears that the
// server's presets changed, since its picker reads this option.
func (a *App) adoptToolsetOption(snap acp.SessionSettings) {
	opts := make([]acp.ConfigOption, 0, len(a.configOpts)+1)
	at := -1
	for _, o := range a.configOpts {
		if o.ID == "toolset" {
			at = len(opts)
			continue
		}
		opts = append(opts, o)
	}
	if len(snap.ToolsetChoices) > 0 {
		values := make([]acp.ConfigOptionValue, 0, len(snap.ToolsetChoices))
		for _, c := range snap.ToolsetChoices {
			values = append(values, acp.ConfigOptionValue{Value: c, Name: c})
		}
		opt := acp.ConfigOption{ID: "toolset", Name: "Toolset", Category: "_toolset",
			Type: "select", CurrentValue: snap.Toolset, Options: values}
		if at < 0 {
			// Before the permission mode, where the manager puts it.
			at = len(opts)
			for i, o := range opts {
				if o.ID == "permission_mode" {
					at = i
					break
				}
			}
		}
		opts = append(opts[:at], append([]acp.ConfigOption{opt}, opts[at:]...)...)
	}
	a.configOpts = opts
}

// openPermissionSelector is the /permissions picker: when tools ask for
// approval in this session (#292). The session's choice is part of its
// metadata and survives a restart (#512).
func (a *App) openPermissionSelector() {
	if a.busyWithLocalShell() {
		return
	}
	items := []tui.SelectItem{
		{Value: "ask", Label: "ask", Description: "Ask before commands and file writes"},
		{Value: "accept_edits", Label: "accept_edits", Description: "File writes pass; commands still ask"},
		{Value: "bypass", Label: "bypass", Description: "Nothing asks for approval"},
	}
	sel := newSelectorModal(a.theme, "Permission mode", items, 4, a.screen.RequestRender)
	for i, it := range items {
		if it.Value == a.foot.permission {
			sel.list.SetSelectedIndex(i)
			break
		}
	}
	sel.OnDone = func(item *tui.SelectItem) {
		a.closeModal()
		if item == nil {
			a.screen.RequestRender()
			return
		}
		mode := item.Value
		a.applySettings(session.SettingsChange{PermissionMode: &mode})
	}
	a.openModal(sel)
}

// availableModes follows the modes advertised by the session, including the
// fork's docs and debug modes.
func (a *App) availableModes() []acp.SessionMode {
	if len(a.modes) > 0 {
		return a.modes
	}
	return []acp.SessionMode{
		{ID: "agent", Name: "Agent", Description: "Full tool access"},
		{ID: "plan", Name: "Plan", Description: "Read-only planning tools"},
		{ID: "docs", Name: "Docs", Description: "Documentation editing"},
		{ID: "ask", Name: "Ask", Description: "Read-only research and answers"},
		{ID: "debug", Name: "Debug", Description: "Diagnose before changing code"},
	}
}

func (a *App) knownMode(id string) bool {
	for _, mode := range a.availableModes() {
		if mode.ID == id {
			return true
		}
	}
	return false
}

func (a *App) openModeSelector() {
	if a.busyWithLocalShell() {
		return
	}
	modes := a.availableModes()
	items := make([]tui.SelectItem, 0, len(modes))
	current := 0
	for i, mode := range modes {
		desc := mode.Description
		if desc == "" {
			desc = mode.Name
		}
		items = append(items, tui.SelectItem{Value: mode.ID, Label: mode.ID, Description: desc})
		if mode.ID == a.modeID {
			current = i
		}
	}
	sel := newSelectorModal(a.theme, "Select mode", items, len(items)+2, a.screen.RequestRender)
	sel.list.SetSelectedIndex(current)
	sel.OnDone = func(item *tui.SelectItem) {
		a.closeModal()
		if item == nil {
			a.screen.RequestRender()
			return
		}
		mode := item.Value
		a.applySettings(session.SettingsChange{Mode: &mode})
	}
	a.openModal(sel)
}

func (a *App) openThemeSelector() {
	if a.busyWithLocalShell() {
		return
	}
	items := []tui.SelectItem{
		{Value: "dark", Label: "dark", Description: "FoxxyCode dark palette"},
		{Value: "light", Label: "light", Description: "FoxxyCode light palette"},
	}
	sel := newSelectorModal(a.theme, "Select theme", items, 4, a.screen.RequestRender)
	sel.OnDone = func(item *tui.SelectItem) {
		a.closeModal()
		if item != nil && item.Value != a.themeName {
			a.switchTheme(item.Value)
		}
		a.screen.RequestRender()
	}
	a.openModal(sel)
}

// switchTheme rebuilds themed content in place, preserving the editor text.
func (a *App) switchTheme(name string) {
	pendingText := a.editor.Text()
	a.applyTheme(name)
	// Rebuild the static chrome; transcript components keep their pre-baked
	// colors (documented v1 limitation, matches a fresh-session restart).
	a.header = newHeader(a.theme)
	a.header.SetExpanded(a.expanded)
	a.populateHeader()
	previous := a.foot
	a.foot = newFooter(a.theme, a.config().Paths.CWD)
	if previous != nil {
		// What the footer shows is state, not chrome: the token and context
		// counters, the permission mode and the turn overrides, the MCP count,
		// the running tasks, the session goal and the usage line all survive
		// the theme. Only the palette, the folder and its branch are taken
		// afresh.
		kept := *previous
		kept.theme, kept.cwd, kept.gitBranch = a.foot.theme, a.foot.cwd, a.foot.gitBranch
		a.foot = &kept
	}
	a.refreshFooterModel()
	a.foot.SetSession("", a.modeID)
	a.editor = a.newDraftEditor()
	a.editor.SetAutocomplete(a.newCompletion(), selectListTheme(a.theme), tui.SelectListLayout{MinPrimaryColumnWidth: 12, MaxPrimaryColumnWidth: 40}, a.screen.RequestRender)

	root := a.screen.Root
	root.Clear()
	root.AddChild(a.header)
	root.AddChild(a.chat)
	root.AddChild(a.status)
	root.AddChild(a.plan)
	// The queue is state like the usage line: the same widget goes back on the
	// screen, repainted in the new palette. Leaving it out of the rebuilt tree
	// hid every follow-up waiting for the running turn until the next restart.
	a.queue.theme = a.theme
	a.queue.SetRows(a.queue.rows)
	root.AddChild(a.queue)
	a.editorWrap = &tui.Container{}
	a.editorWrap.AddChild(a.editor)
	root.AddChild(a.editorWrap)
	root.AddChild(a.foot)
	if pendingText != "" {
		a.editor.SetText(pendingText)
	}
	a.screen.SetFocus(a.editor)
	a.screen.Invalidate()
}

func (a *App) openResumeSelector() {
	// Refuse before the picker opens, not after a session is chosen.
	if a.busyWithLocalShell() {
		return
	}
	sessionID := a.sessionID
	go func() {
		cwd := a.config().Paths.CWD
		res, err := a.mgr.HandleSessionList(context.Background(), acp.SessionListParams{CWD: &cwd})
		if err != nil {
			_ = a.Sender().SendSessionUpdate(sessionID, statusErr{msg: "resume: " + err.Error()})
			return
		}
		select {
		case a.updatesCh <- updateMsg{sessionID: sessionID, update: resumeList{res: res}}:
		case <-a.closed:
		}
	}()
}

func (a *App) showHotkeys() {
	lines := []string{
		"enter send · shift+enter/ctrl+j newline",
		"escape interrupt · ctrl+c clear/exit · ctrl+d exit",
		"ctrl+l model selector · ctrl+p cycle models",
		"shift+tab cycle reasoning · /reasoning [level] · /think · /nothink · ctrl+t thinking · ctrl+o expand",
		"/agent /plan /ask mode · /permissions ask|accept_edits|bypass · add --once or --count=N for a few turns",
		"up/down prompt history · / commands · @ file mention",
		"ctrl+v or alt+v paste a picture: with a display it opens for markup first, Done attaches it",
		"!!<command> run it here, hidden from the agent",
		"/usage provider quota, resets and wallet",
		"/tasks background tasks: enter output · s stop · r refresh · escape back",
		"/mcp MCP servers: enter details · toggle server or tool · approve project trust",
		"/goal session goal: status, last check · pause, resume, clear · /goal <objective> sets one and starts work",
		"F1 or /docs [words] built-in documentation: type to search · enter read · n/p turn pages",
	}
	a.appendStatus(roleDim, strings.Join(lines, "\n"))
}

// resumeList is an internal update carrying the /resume picker data.
type resumeList struct{ res *acp.SessionListResult }

// openResumePicker shows the /resume selector over the fetched session list.
func (a *App) openResumePicker(res *acp.SessionListResult) {
	// The list arrives asynchronously: a command may have started since.
	if a.busyWithLocalShell() {
		return
	}
	if res == nil || len(res.Sessions) == 0 {
		a.appendStatus(roleDim, "No sessions to resume in this folder")
		return
	}
	items := make([]tui.SelectItem, 0, len(res.Sessions))
	for _, s := range res.Sessions {
		label := s.SessionID
		if s.Title != nil && *s.Title != "" {
			label = tui.SanitizeText(*s.Title)
		}
		desc := shortSessionID(s.SessionID)
		if s.UpdatedAt != nil && *s.UpdatedAt != "" {
			desc = relativeTime(*s.UpdatedAt) + " · " + desc
		}
		items = append(items, tui.SelectItem{Value: s.SessionID, Label: label, Description: desc})
	}
	sel := newSelectorModal(a.theme, "Resume Session", items, 10, a.screen.RequestRender)
	sel.OnDone = func(item *tui.SelectItem) {
		a.closeModal()
		if item == nil {
			a.screen.RequestRender()
			return
		}
		a.resumeInto(item.Value)
	}
	a.openModal(sel)
}

// resumeInto switches the transcript to an existing session, serialized the
// same way as /new: never while another switch runs, and only after a live
// turn has ended.
func (a *App) resumeInto(id string) {
	if a.shellActive {
		a.appendStatus(roleWarning, "A local command is running (escape to stop it)")
		return
	}
	if a.switching {
		a.appendStatus(roleWarning, "A session switch is already in progress")
		return
	}
	a.switching = true
	a.deferUntilTurnEnd(func() { a.startResumeWorker(a.sessionID, id) })
}

func (a *App) startResumeWorker(old, id string) {
	a.resetTranscript()
	a.switchSession(id)
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		cwd := a.config().Paths.CWD
		res, err := a.mgr.HandleSessionLoad(a.workCtx, acp.SessionLoadParams{SessionID: id, CWD: cwd})
		if err != nil {
			_ = a.Sender().SendSessionUpdate(id, statusErr{msg: "resume: " + err.Error(), always: true})
			return
		}
		var modes *acp.ModeState
		var opts []acp.ConfigOption
		if res != nil {
			modes = res.Modes
			opts = res.ConfigOptions
		}
		resumed := sessionResumed{id: id, modes: modes, opts: opts}
		// The whole snapshot, so the footer shows what the session has
		// changed for its next turns as well as its permission mode.
		if snap, err := a.mgr.SessionSettings(id); err == nil {
			resumed.settings = &snap
		}
		// And its goal, so the footer names it right away (over --remote
		// the goal the loaded transcript came with).
		if gb := a.goalBackend(); gb != nil {
			if goal, err := gb.SessionGoal(id); err == nil {
				resumed.goal = &goal
			}
		}
		select {
		case a.updatesCh <- updateMsg{sessionID: id, update: resumed}:
		case <-a.closed:
		}
		if old != "" && old != id {
			a.mgr.ForgetLiveSession(old)
		}
		a.mgr.HandleSessionReady(id)
	}()
}

// sessionResumed is an internal update completing /resume.
type sessionResumed struct {
	id       string
	modes    *acp.ModeState
	opts     []acp.ConfigOption
	settings *acp.SessionSettings
	goal     *acp.SessionGoalUpdate
}

// shortSessionID trims a session id to a readable prefix.
func shortSessionID(id string) string {
	if len(id) > 16 {
		return id[:16]
	}
	return id
}

// relativeTime renders an RFC3339 timestamp as a coarse "Nx ago" label.
func relativeTime(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m ago"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h ago"
	default:
		return strconv.Itoa(int(d.Hours()/24)) + "d ago"
	}
}
