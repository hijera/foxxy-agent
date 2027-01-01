//go:build cli

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/EvilFreelancer/coddy-agent/external/cli/tui"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/docs"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// queueWidget renders the follow-ups waiting for the running turn to read them,
// directly above the input, in the order the agent will see them.
//
// It is a live view of the session's queue rather than a transcript log: a
// message read by the agent arrives as an ordinary user block (the
// user_message_chunk of that read) and leaves this list in the same breath, and
// a message taken back with /queue drop leaves without a trace. Nothing here
// scrolls away, so what is still pending is always the last thing above what
// the operator is typing.
type queueWidget struct {
	tui.Container
	theme *tui.Theme
	rows  []acp.QueuedMessage
	// version is the highest queue version rendered. The same change reaches
	// this console down the turn's stream and down the server's event stream,
	// which are separate connections: without this an older frame could put a
	// message the operator took back on screen again.
	version uint64
	// Remote recovery is ordered by the handler, not by server versions alone.
	remoteEpoch    uint64
	remoteRevision uint64
}

func newQueueWidget(theme *tui.Theme) *queueWidget { return &queueWidget{theme: theme} }

// SetRows replaces what is shown.
//
// A nil receiver is a no-op: an App built without the widget tree (the unit
// tests that drive applyLoopMessage directly) still has to be able to apply an
// update without reaching through a field it never built.
// Apply renders a queue stamped with version, ignoring an update older than
// what is already on screen. Zero is also a snapshot version, not a reset.
func (q *queueWidget) Apply(rows []acp.QueuedMessage, version uint64) {
	if q == nil || version < q.version {
		return
	}
	q.version = version
	q.SetRows(rows)
}

// ApplyControl adopts a handler-fenced view atomically. A newer notification
// can overtake the recovery snapshot, so rows and version must travel together.
func (q *queueWidget) ApplyControl(update remote.QueueControlUpdate) {
	if q == nil || update.Epoch < q.remoteEpoch || update.Revision < q.remoteRevision {
		return
	}
	q.remoteEpoch, q.remoteRevision = update.Epoch, update.Revision
	q.version = update.Version
	q.SetRows(update.Messages)
}

// Reset starts the version history of a newly selected session.
func (q *queueWidget) Reset() {
	if q != nil {
		q.version = 0
		q.remoteEpoch, q.remoteRevision = 0, 0
		q.SetRows(nil)
	}
}

func (q *queueWidget) SetRows(rows []acp.QueuedMessage) {
	if q == nil {
		return
	}
	q.rows = rows
	q.Clear()
	if len(rows) == 0 {
		return
	}
	lines := make([]string, 0, len(rows)+1)
	lines = append(lines, q.theme.Fg(roleDim, fmt.Sprintf("queued messages (%d) · /queue to manage", len(rows))))
	for i, r := range rows {
		// The index is what /queue drop names, so it is shown, not the id: an
		// operator types "2", not "q_17".
		head := q.theme.Fg(roleMuted, fmt.Sprintf("%d. ", i+1))
		mode := r.Mode
		if mode == "" {
			mode = string(session.QueueModeSteer)
		}
		lines = append(lines, head+q.theme.Fg(roleDim, "["+mode+"] "+tui.SanitizeText(queuePreview(r.Text))))
	}
	q.AddChild(tui.NewText(strings.Join(lines, "\n"), 1, 0, nil))
}

// Rows is what the widget is showing, for the /queue command.
func (q *queueWidget) Rows() []acp.QueuedMessage {
	if q == nil {
		return nil
	}
	return q.rows
}

// queuePreview keeps a queued message to one readable line.
const queuePreviewLimit = 96

func queuePreview(text string) string {
	one := strings.Join(strings.Fields(inertImageMarkers(text)), " ")
	if len([]rune(one)) <= queuePreviewLimit {
		return one
	}
	return string([]rune(one)[:queuePreviewLimit-1]) + "…"
}

// enqueuePrompt puts what the operator typed during a turn into the session's
// queue, so the running turn reads it at its next step instead of the console
// refusing a second prompt.
//
// Refusal restores the draft. In particular, queue admission can close before
// the owned prompt returns: that is not permission to start another worker.
func (a *App) enqueuePrompt(text string) {
	a.enqueuePromptWithMode(text, session.QueueModeSteer, false)
}

func oppositeQueueMode(mode session.QueueMode) session.QueueMode {
	if mode == session.QueueModeAfterTurn {
		return session.QueueModeSteer
	}
	return session.QueueModeAfterTurn
}

func (a *App) submitQueueChoice(text string, alternate bool) {
	a.submitQueueChoiceParts(text, alternate, a.takeDraftImages())
}

func (a *App) submitQueueChoiceParts(text string, alternate bool, images []acp.ImagePartRef) {
	mode := a.queuePreference
	if !session.ValidQueueMode(mode) {
		if a.queueChoicePending() {
			// A second message while the choice is still open joins the first
			// rather than replacing it: both wait for the same answer, and the
			// first keeps the key it was sent with.
			if a.pendingQueueText != "" {
				text, alternate = a.pendingQueueText+"\n"+text, a.pendingQueueAlternate
			} else {
				alternate = a.pendingQueueAlternate
			}
			a.pendingQueueImages = append(a.pendingQueueImages, images...)
		} else {
			a.pendingQueuePermission = a.promptPermission(text)
			a.pendingQueueImages = images
		}
		a.pendingQueueText, a.pendingQueueAlternate = text, alternate
		if a.queueChoiceLine == nil {
			a.queueChoiceLine = newStatusLine(a.theme, roleDim, "Choose the default queue mode once: 1 Steer next step · 2 After this turn (Esc restores draft)")
			a.chat.AddChild(a.queueChoiceLine)
		}
		return
	}
	if alternate {
		mode = oppositeQueueMode(mode)
	}
	a.enqueuePromptParts(text, mode, false, images, 0)
}

// queueChoicePending reports whether the first-use question is still open: its
// answer takes the message held in pendingQueueText and pendingQueueImages.
func (a *App) queueChoicePending() bool {
	return a.pendingQueueText != "" || len(a.pendingQueueImages) > 0
}

// dismissQueueChoice takes the queue-mode question off the transcript once it
// is answered or dismissed. It was an ordinary status row that nothing removed:
// a turn this console runs pushes it up with its own output, while under
// --remote, watching another client's turn, it stayed on screen as if still
// waiting for an answer.
func (a *App) dismissQueueChoice() {
	if a.queueChoiceLine == nil {
		return
	}
	a.chat.RemoveChild(a.queueChoiceLine)
	a.queueChoiceLine = nil
	if a.screen != nil {
		a.screen.RequestRender()
	}
}

func (a *App) enqueuePromptWithMode(text string, mode session.QueueMode, savePreference bool) {
	a.enqueuePromptParts(text, mode, savePreference, a.takeDraftImages(), 0)
}

const maxMenuPromptAttempts = 2

// submitMenuPrompt sends a prompt a menu action makes, the goal menu's Resume.
// Nobody typed it, so a refusal never lands in the input: when the turn it
// would queue behind is already over, it is the next turn's prompt instead
// (promptAfterTurn).
func (a *App) submitMenuPrompt(text string) {
	a.dispatchMenuPrompt(text, 1)
}

func (a *App) dispatchMenuPrompt(text string, attempt int) {
	if a.turnActive || a.remoteTurnActive {
		a.enqueuePromptParts(text, session.QueueModeAfterTurn, false, nil, attempt)
		return
	}
	if a.busyWithLocalShell() {
		return
	}
	a.sendPrompt(text, nil, attempt)
}

// heldPrompt is a menu's prompt waiting for the end of the turn the console
// still counts as running, in the session it was made for.
type heldPrompt struct {
	sessionID string
	text      string
	attempt   int
}

// promptAfterTurn sends text as a prompt of its own once no turn runs here:
// now, or when the turn the console still counts as running is seen to end.
// A remote refusal preserves the menu origin for another queue attempt.
func (a *App) promptAfterTurn(text string, attempt int) {
	if !a.turnActive && !a.remoteTurnActive {
		if !a.busyWithLocalShell() {
			a.sendPrompt(text, nil, attempt)
		}
		return
	}
	a.promptsAfterTurn = append(a.promptsAfterTurn, heldPrompt{sessionID: a.sessionID, text: text, attempt: attempt})
}

// flushPromptsAfterTurn sends the first held prompt of the session on screen
// once no turn runs; the rest wait for the turn it starts. A prompt held for
// another session is dropped: the operator left it.
func (a *App) flushPromptsAfterTurn() {
	if a.turnActive || a.remoteTurnActive {
		return
	}
	for len(a.promptsAfterTurn) > 0 {
		held := a.promptsAfterTurn[0]
		a.promptsAfterTurn = a.promptsAfterTurn[1:]
		if held.sessionID == a.sessionID {
			a.promptAfterTurn(held.text, held.attempt)
			return
		}
	}
}

// enqueuePromptParts queues text with the attachments named: what the draft
// carried, or what a prompt the server refused to run brought back. The images
// travel with the message rather than being named and dropped - a terminal
// draft is text only, but the queue holds either.
func (a *App) enqueuePromptParts(text string, mode session.QueueMode, savePreference bool, images []acp.ImagePartRef, menuAttempt int) {
	a.queueAfterSettings(text, mode, savePreference, images, menuAttempt, a.promptPermission(text))
}

func (a *App) queueAfterSettings(text string, mode session.QueueMode, savePreference bool, images []acp.ImagePartRef, menuAttempt int, permission promptPermission) {
	if a.waitForSettings(text, images, menuAttempt != 0, permission, func(body string, files []acp.ImagePartRef) {
		if menuAttempt != 0 {
			a.dispatchMenuPrompt(body, menuAttempt)
		} else {
			a.queueAfterSettings(body, mode, savePreference, files, 0, permission)
		}
	}) {
		return
	}
	text = permission.current(text)
	if a.rejectImages(text, images, true) {
		return
	}
	// A typed message routed only by remote activity can start a prompt
	// if the server says that turn has ended. A session_busy retry cannot.
	var fallback *uint64
	if menuAttempt == 0 && a.remoteURL != "" && a.remoteTurnActive && !a.turnActive {
		revision := a.remoteActivityRevision
		fallback = &revision
	}
	a.enqueueResolved(text, mode, savePreference, append(images, a.imagePartsFor(text)...), menuAttempt, nil, permission, fallback)
}

// enqueueResolved also accepts a turn refused with session_busy. Its
// images have already been resolved, so the retry must not append them again.
func (a *App) enqueueResolved(text string, mode session.QueueMode, savePreference bool, images []acp.ImagePartRef, menuAttempt int, finishSend func(), permission promptPermission, fallback *uint64) {
	body := strings.TrimSpace(text)
	if body == "" && len(images) == 0 {
		return
	}
	sessionID, mgr, local := a.sessionID, a.mgr, a.remoteURL == ""
	preferred := a.queuePreference
	remember := a.promptModelPick(body)
	_, independent := submittedDraft(body, images)
	a.holdPromptImages(body, independent, 1)
	if finishSend == nil {
		finishSend = a.beginImageSend(sessionID, images)
	}
	a.runQueueRequest(sessionID, func() queueResult {
		defer finishSend()
		if savePreference {
			if writer, ok := mgr.(interface{ SetQueueModePreference(session.QueueMode) error }); ok {
				if err := writer.SetQueueModePreference(preferred); err != nil {
					return queueResult{action: "enqueue", text: body, permission: permission, images: images, err: fmt.Errorf("save queue preference: %w", err)}
				}
			}
		}
		ctx := context.Background()
		if permission.order != nil {
			ctx = remote.WithPermissionGuard(ctx, permission.current)
		}
		outbound := permission.current(body)
		// Settings commands at the start apply at once and never reach the
		// model; only the rest waits for the turn (session.EnqueueFollowUp).
		var queued bool
		var notice string
		var message session.QueuedMessage
		var err error
		if withLocale, ok := mgr.(interface {
			EnqueueFollowUpWithLocale(context.Context, string, string, string, session.QueueMode, []acp.ImagePartRef, string) (session.QueuedMessage, bool, string, error)
		}); ok {
			message, queued, notice, err = withLocale.EnqueueFollowUpWithLocale(ctx, sessionID, outbound, "console", mode, images, docs.TurnLangFromEnv(os.Getenv))
		} else if withMode, ok := mgr.(interface {
			EnqueueFollowUpWithMode(context.Context, string, string, string, session.QueueMode, []acp.ImagePartRef) (session.QueuedMessage, bool, string, error)
		}); ok {
			message, queued, _, err = withMode.EnqueueFollowUpWithMode(ctx, sessionID, outbound, "console", mode, images)
		} else {
			message, queued, _, err = mgr.EnqueueFollowUp(ctx, sessionID, outbound, "console")
		}
		if err != nil {
			return queueResult{
				action: "enqueue", text: body, permission: permission, images: images, menuAttempt: menuAttempt,
				fallbackRevision: fallback,
				err:              fmt.Errorf("could not queue the message: %w", err),
			}
		}
		if remember != nil {
			// Local queue work already runs on the UI loop. Posting to its
			// own channel could block the only reader when the buffer fills.
			if local {
				remember()
			} else {
				a.postUI(remember)
			}
		}
		if !queued {
			// Only settings commands queued nothing: the notice arrives as a
			// session_settings update, and the images come back to the draft.
			return queueResult{action: "settings", text: body, images: images, notice: notice}
		}
		// Remote rows arrive as versioned backend updates; the in-process
		// queue is read back here, as the enqueue itself used to answer.
		var rows []session.QueuedMessage
		if local {
			rows, _ = mgr.QueuedTurnMessages(sessionID)
		}
		return queueResult{action: "enqueue", text: body, messageID: message.ID, rows: rows, notice: notice, images: images}
	})
}

// isNoActiveTurn identifies the refusal that needs activity reconciliation.
func isNoActiveTurn(err error) bool {
	if err == nil {
		return false
	}
	if strings.Contains(err.Error(), "no_active_turn") {
		return true
	}
	return strings.Contains(err.Error(), session.ErrNoActiveTurn.Error())
}

// setQueueRows updates the widget and asks for a repaint.
func (a *App) setQueueRows(rows []acp.QueuedMessage) {
	a.queue.SetRows(rows)
	if a.screen != nil {
		a.screen.RequestRender()
	}
}

// dispatchQueueCommand handles /queue, the console's way of seeing and undoing
// what is waiting. The web composer has a cross on every card; a terminal has a
// command, and the same three actions.
func (a *App) dispatchQueueCommand(args string) {
	sessionID, mgr := a.sessionID, a.mgr
	arg := strings.TrimSpace(args)
	a.runQueueRequest(sessionID, func() queueResult { return runQueueCommand(mgr, sessionID, arg) })
}

type queueResult struct {
	notice    string
	action    string
	text      string
	messageID string
	// images are the attachments of the message the action is about: what it
	// brought, or what comes back to the draft with its text.
	images   []acp.ImagePartRef
	reserved imageBudget
	rows     []session.QueuedMessage
	err      error
	// menuAttempt is zero for a typed prompt.
	menuAttempt      int
	permission       promptPermission
	fallbackRevision *uint64
}

// Only remote queue operations involve network I/O. Their rows arrive as
// versioned backend updates; the worker result carries receipts and errors.
func (a *App) runQueueRequest(sessionID string, work func() queueResult) {
	if a.remoteURL == "" {
		a.applyQueueResult(work())
		return
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		_ = a.Sender().SendSessionUpdate(sessionID, work())
	}()
}

func (a *App) refreshRemoteControls() {
	if refresher, ok := a.mgr.(interface{ RefreshSessionState(string) }); ok {
		refresher.RefreshSessionState(a.sessionID)
	}
}

// A successful DELETE reply may be the only copy of a message. Keep the
// reservation and any unclaimed replies with their originating session.
type queueReturns struct {
	imagePins       map[string]int
	sendingImages   imageBudget // independent files until admission is confirmed
	returningImages imageBudget
	heldReturns     []session.QueuedMessage
}

func (r *queueReturns) finishDrop(cost imageBudget) {
	r.returningImages.count = max(0, r.returningImages.count-cost.count)
	r.returningImages.bytes = max(0, r.returningImages.bytes-cost.bytes)
}

func (a *App) saveReturns(id string, r queueReturns) {
	if len(r.heldReturns) == 0 && r.returningImages == (imageBudget{}) && r.sendingImages == (imageBudget{}) && len(r.imagePins) == 0 {
		delete(a.otherReturns, id)
		return
	}
	if a.otherReturns == nil {
		a.otherReturns = make(map[string]queueReturns)
	}
	a.otherReturns[id] = r
}

func (r *queueReturns) holdReturn(u queueResult) {
	r.heldReturns = append(r.heldReturns, session.QueuedMessage{ID: u.messageID, Text: u.text, ImageParts: u.images})
}

func (a *App) applyQueueResult(u queueResult) {
	defer a.restoreHeldReturn()
	if u.action == "drop" {
		a.finishDrop(u.reserved)
	}
	var draft string
	var independent []acp.ImagePartRef
	if u.action == "enqueue" || u.action == "settings" {
		draft, independent = submittedDraft(u.permission.current(u.text), u.images)
		a.holdPromptImages(u.text, independent, -1)
	}
	if u.notice != "" && a.remoteURL != "" {
		a.appendStatus(roleWarning, u.notice)
	}
	if u.err != nil && u.action == "enqueue" && u.menuAttempt > 0 && isNoActiveTurn(u.err) {
		// The turn ended between the menu and the enqueue: the prompt runs
		// as the next turn, as if picked a moment later.
		a.refreshRemoteControls()
		if u.menuAttempt < maxMenuPromptAttempts {
			a.promptAfterTurn(u.text, u.menuAttempt+1)
		} else {
			a.appendStatus(roleWarning, "The remote turn ended again before the menu action could be queued. Try the action again from the menu.")
		}
		return
	}
	if u.err != nil {
		if u.action == "enqueue" && u.menuAttempt == 0 {
			if isNoActiveTurn(u.err) {
				a.refreshRemoteControls()
			}
			// A definitive refusal means the server did not take this message.
			// Never supersede a newer active turn or an in-flight local send.
			if u.fallbackRevision != nil && errors.Is(u.err, session.ErrNoActiveTurn) &&
				!a.turnActive && !a.switching && !a.shellActive &&
				(!a.remoteTurnActive || a.remoteActivityRevision == *u.fallbackRevision) {
				a.remoteTurnActive = false
				a.sendAfterSettings(draft, independent, 0, u.permission)
				return
			}
			a.restoreRefusedDraft(draft, u.images, independent)
		}
		a.appendStatus(roleWarning, u.err.Error())
		return
	}
	// A text that was only settings commands queued nothing: the notice
	// arrives as a session_settings update, and the queue is what it was.
	if u.action == "settings" {
		a.draftImages = append(independent, a.draftImages...)
		return
	}
	if u.action == "prepareDrop" {
		a.startQueueDrop(a.sessionID, u.rows[0])
		return
	}
	if a.remoteURL == "" && u.action != "list" {
		a.setQueueRows(session.QueuedMessagesWire(u.rows))
	}
	switch u.action {
	case "enqueue":
		if a.turnActive && u.messageID != "" && goalEchoPrefix(u.text) != "" {
			if a.goalQueueEchoes == nil {
				a.goalQueueEchoes = make(map[string]struct{})
			}
			a.goalQueueEchoes[u.messageID] = struct{}{}
		}
	case "list":
		if len(u.rows) == 0 {
			a.appendStatus(roleDim, "Nothing is queued.")
		}
		for i, row := range u.rows {
			a.appendStatus(roleDim, fmt.Sprintf("%d. [%s] %s", i+1, row.Mode, queuePreview(row.Text)))
		}
	case "mode":
		a.appendStatus(roleDim, "Queued message mode changed.")
	case "clear":
		a.goalQueueEchoes = nil
		a.appendStatus(roleDim, "The queue is empty.")
	case "drop":
		delete(a.goalQueueEchoes, u.messageID)
		// Taken back before the turn read it: the text returns to the input,
		// the way the browser's cross gives it back - taking a message back is
		// how it gets edited. Its images wait with the draft for the next
		// message, named on screen because a terminal shows no chips.
		if !a.reserveImageRoom(imageCost(u.images), u.messageID) {
			// DELETE already committed. Keep the unbound reply separate from
			// the editor until it fits, without evicting the operator's draft.
			a.holdReturn(u)
			a.appendStatus(roleWarning, "The server returned more files than announced. Send or clear the draft to recover the message in this session.")
			return
		}
		a.restoreTakenMessage(u.text, u.images)
	}
}

// After a round trip through another session even a pinned image can
// have left the paste cache. The request still owns the original bytes.
func (a *App) restoreRefusedDraft(draft string, files, independent []acp.ImagePartRef) {
	for _, file := range files {
		if file.Marker == 0 {
			continue
		}
		if img, ok := a.pasted[file.Marker]; ok && img.sessionID == a.sessionID && img.dataURL == file.DataURL && img.name == file.Name {
			continue
		}
		if !a.reserveImageRoom(imageCost(files), "") {
			a.holdReturn(queueResult{text: draft, images: files})
			a.appendStatus(roleWarning, "Send or clear the current draft to recover the refused message.")
			return
		}
		draft, independent = a.restoreQueueImages(draft, files)
		break
	}
	a.restoreDraft(draft)
	a.restoreDraftImages(independent)
}

// Preserve replies that arrive while another session is on screen.
func (a *App) inactiveQueueResult(id string, u queueResult) {
	r := a.otherReturns[id]
	switch u.action {
	case "prepareDrop":
		a.startQueueDrop(id, u.rows[0])
		return
	case "drop":
		r.finishDrop(u.reserved)
		if u.err == nil {
			r.holdReturn(u)
		}
	case "enqueue", "settings":
		draft, independent := submittedDraft(u.permission.current(u.text), u.images)
		r.holdPromptImages(u.text, independent, -1)
		if u.err != nil && u.menuAttempt == 0 {
			u.text = draft
			r.holdReturn(u)
		} else if u.action == "settings" && len(independent) > 0 {
			r.holdReturn(queueResult{images: independent})
		}
	default:
		return
	}
	a.saveReturns(id, r)
}

func (a *App) restoreTakenMessage(body string, files []acp.ImagePartRef) {
	text, independent := a.restoreQueueImages(body, files)
	a.restoreDraft(text)
	a.restoreDraftImages(independent)
	a.appendStatus(roleDim, "Taken back into the input: "+queuePreview(text))
}

// A late reply must never attach its files to a different draft.
func (a *App) restoreHeldReturn() {
	if len(a.heldReturns) == 0 || !a.editor.IsEmpty() || len(a.draftImages) > 0 || a.queueChoicePending() || a.imageBusy {
		return
	}
	// The row is already charged to the global budget. Moving it to the
	// editor transfers ownership without reserving the same files twice.
	row := a.heldReturns[0]
	if !a.reserveImageRoom(imageBudget{}, row.ID) {
		return
	}
	a.heldReturns[0] = session.QueuedMessage{}
	a.heldReturns = a.heldReturns[1:]
	a.restoreTakenMessage(row.Text, row.ImageParts)
}

// restoreDraftImages holds the images of a taken-back message for the next
// prompt or queue entry, and names them.
func (a *App) restoreDraftImages(images []acp.ImagePartRef) {
	if len(images) == 0 {
		return
	}
	a.draftImages = append(a.draftImages, images...)
	names := make([]string, 0, len(a.draftImages))
	for _, img := range a.draftImages {
		name := strings.TrimSpace(img.Name)
		if name == "" {
			name = "image"
		}
		names = append(names, name)
	}
	a.appendStatus(roleDim, "Attached for the next message: "+strings.Join(names, ", "))
}

// takeDraftImages returns the images waiting with the draft and clears them:
// they ride out with the message this call is about to send or queue.
func (a *App) takeDraftImages() []acp.ImagePartRef {
	images := a.draftImages
	a.draftImages = nil
	return images
}

// restoreDraft puts text back into the input, ahead of anything typed since.
func (a *App) restoreDraft(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if draft := a.editor.PendingText(); draft != "" {
		text += "\n" + draft
	}
	a.editor.SetText(text)
}

// queueVerb is the first word of a /queue argument: "/queue model" is not a
// misspelt "/queue mode".
func queueVerb(arg string) string {
	verb, _, _ := strings.Cut(strings.TrimSpace(arg), " ")
	return verb
}

// takeBackQueuedTurnMessage removes one queued message and hands it back whole.
// Its images travel only here, never in the list every client is sent, so this
// is the drop's only chance at them: both backends answer with the message as
// it was written. A backend that can only cancel falls back to the list row,
// whose text is intact and whose images were never in the list to lose.
func takeBackQueuedTurnMessage(mgr backend, sessionID string, row session.QueuedMessage) (session.QueuedMessage, []session.QueuedMessage, error) {
	if taker, ok := mgr.(interface {
		TakeBackQueuedTurnMessage(sessionID, messageID string) (session.QueuedMessage, []session.QueuedMessage, error)
	}); ok {
		return taker.TakeBackQueuedTurnMessage(sessionID, row.ID)
	}
	left, err := mgr.CancelQueuedTurnMessage(sessionID, row.ID)
	return row, left, err
}

// Reserve room on the UI goroutine between listing the queue and removing
// the row. Other drops and pastes must respect it until DELETE answers.
func (a *App) startQueueDrop(sid string, row session.QueuedMessage) {
	r := &a.queueReturns
	if sid != a.sessionID {
		inactive := a.otherReturns[sid]
		r = &inactive
	}
	cost := imageCost(row.ImageParts)
	dropping := row.ID
	if sid != a.sessionID {
		dropping = ""
	}
	if len(r.heldReturns) > 0 || !a.reserveImageRoom(cost, dropping) {
		a.appendStatus(roleWarning, "Message still queued. Taking it back would exceed 32 pictures or 96 MiB. Send or clear the current draft first.")
		return
	}
	r.returningImages.count += cost.count
	r.returningImages.bytes += cost.bytes
	if sid != a.sessionID {
		a.saveReturns(sid, *r)
	}
	mgr := a.mgr
	a.runQueueRequest(sid, func() queueResult {
		taken, left, err := takeBackQueuedTurnMessage(mgr, sid, row)
		if err != nil {
			err = fmt.Errorf("could not drop that message: %w", err)
		}
		return queueResult{action: "drop", rows: left, text: taken.Text, images: taken.ImageParts, messageID: taken.ID, reserved: cost, err: err}
	})
}

func runQueueCommand(mgr backend, sessionID, arg string) queueResult {
	switch {
	case arg == "" || arg == "list":
		rows, err := mgr.QueuedTurnMessages(sessionID)
		if err != nil {
			err = fmt.Errorf("could not read the queue: %w", err)
		}
		return queueResult{action: "list", rows: rows, err: err}
	case arg == "clear":
		if err := mgr.ClearQueuedTurnMessages(sessionID); err != nil {
			return queueResult{err: fmt.Errorf("could not clear the queue: %w", err)}
		}
		return queueResult{action: "clear"}
	case queueVerb(arg) == "drop":
		rest := strings.TrimSpace(strings.TrimPrefix(arg, "drop"))
		rows, err := mgr.QueuedTurnMessages(sessionID)
		if err != nil {
			return queueResult{err: fmt.Errorf("could not read the queue: %w", err)}
		}
		idx := 0
		if _, err := fmt.Sscanf(rest, "%d", &idx); err != nil || idx < 1 || idx > len(rows) {
			return queueResult{err: fmt.Errorf("Usage: /queue drop <1..%d>", len(rows))}
		}
		return queueResult{action: "prepareDrop", rows: rows[idx-1 : idx]}
	case queueVerb(arg) == "mode":
		var idx int
		var rawMode string
		if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(arg, "mode")), "%d %s", &idx, &rawMode); err != nil || !session.ValidQueueMode(session.QueueMode(rawMode)) {
			return queueResult{err: fmt.Errorf("Usage: /queue mode <n> <steer|after_turn>")}
		}
		rows, err := mgr.QueuedTurnMessages(sessionID)
		if err != nil {
			return queueResult{err: err}
		}
		if idx < 1 || idx > len(rows) {
			return queueResult{err: fmt.Errorf("queue index out of range")}
		}
		setter, ok := mgr.(interface {
			SetQueuedTurnMessageMode(string, string, session.QueueMode) ([]session.QueuedMessage, error)
		})
		if !ok {
			return queueResult{err: fmt.Errorf("queue mode switch is unavailable")}
		}
		left, err := setter.SetQueuedTurnMessageMode(sessionID, rows[idx-1].ID, session.QueueMode(rawMode))
		return queueResult{action: "mode", rows: left, err: err}
	default:
		return queueResult{err: fmt.Errorf("Usage: /queue [list|drop <n>|mode <n> <steer|after_turn>|clear]")}
	}
}
