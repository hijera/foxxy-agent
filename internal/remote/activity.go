package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
)

// controlUpdateSender is an optional in-process console boundary. It is kept
// separate from acp.UpdateSender so private controls never become wire updates.
type controlUpdateSender interface {
	SendControlUpdate(sessionID string, update any) error
}

// ActivityUpdate is a backend-local control notification for the console, not
// an ACP protocol extension. Revision orders REST reads against live events.
// It describes the server's turn independently of any request owned here.
type ActivityUpdate struct {
	TurnActive bool   `json:"turnActive"`
	Revision   uint64 `json:"-"`
}

// CancelUpdate reports acknowledgement or failure without declaring the server
// idle: admission may still be releasing after a successful cancel request.
type CancelUpdate struct {
	Error string
}

// RefreshSessionState hydrates Stop and queue controls off the caller's
// goroutine. A newer read or lifecycle event invalidates the activity answer;
// queue recovery is fenced against newer reads and deliveries independently
// of activity. No transcript is subscribed.
func (h *Handler) RefreshSessionState(sessionID string) {
	h.mu.Lock()
	st := h.sessions[sessionID]
	if st == nil || h.controlCtx.Err() != nil {
		h.mu.Unlock()
		return
	}
	h.activitySeq++
	revision := h.activitySeq
	st.activityRevision = revision
	st.queue.snapshot++
	fence := queueFence{state: st, epoch: st.queue.epoch, revision: st.queue.revision, snapshot: st.queue.snapshot}
	h.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(h.controlCtx, restTimeout)
		defer cancel()
		activity, err := h.sessionActivity(ctx, sessionID)
		if err != nil {
			if ctx.Err() == nil {
				h.log.Warn("remote session activity", "session", sessionID, "error", err)
			}
		} else {
			h.mu.Lock()
			current := h.sessions[sessionID] == st && st.activityRevision == revision && ctx.Err() == nil
			h.mu.Unlock()
			if current {
				h.sendActivity(sessionID, activity.active, revision)
			}
			// A turn finished background tasks started is running: this
			// client opened the session - or came back to the server - after
			// the wake was announced, and follows the turn from here.
			if activity.active && activity.wokenTurn != "" {
				h.followTurn(sessionID, activity.wokenTurn)
			}
		}

		cancel()
		h.refreshQueue(sessionID, fence)
	}()
}

// Recovery has its own timeout: a slow activity read must not consume the
// queue's entire budget. Retries renew the delivery revision, but keep the
// owner and epoch fixed so they never supersede a newer refresh.
func (h *Handler) refreshQueue(sessionID string, fence queueFence) {
	ctx, cancel := context.WithTimeout(h.controlCtx, restTimeout)
	defer cancel()
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
		h.mu.Lock()
		st := h.sessions[sessionID]
		current := st == fence.state && st != nil && ctx.Err() == nil &&
			st.queue.snapshot == fence.snapshot && st.queue.epoch == fence.epoch
		if current && attempt > 0 {
			fence.revision = st.queue.revision
		}
		h.mu.Unlock()
		if !current {
			return
		}
		var queue queueResponse
		err := h.getJSON(ctx, queuePath(sessionID), &queue)
		if err == nil && h.publishQueue(sessionID, queue, fence) {
			return
		}
		if isNotFound(err) || ctx.Err() != nil {
			return
		}
		if attempt == 2 {
			if err != nil {
				h.log.Warn("remote session queue", "session", sessionID, "error", err)
			} else {
				h.log.Warn("remote session queue snapshot remained stale", "session", sessionID)
			}
		}
	}
}

// sessionActivity is what GET .../activity says about the session's turn:
// whether one runs, and - for a turn finished background tasks started - its
// start, which names the turn to a follower (followTurn).
type sessionActivity struct {
	active    bool
	wokenTurn string
}

func (h *Handler) sessionActivity(ctx context.Context, sessionID string) (sessionActivity, error) {
	var out struct {
		SessionID      string          `json:"sessionId"`
		TurnActive     *bool           `json:"turnActive"`
		TurnStartedAt  string          `json:"turnStartedAt"`
		BackgroundWake json.RawMessage `json:"backgroundWake"`
	}
	err := h.getJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(sessionID)+"/activity", &out)
	if isNotFound(err) {
		return sessionActivity{}, nil // a newly minted remote session has no bundle yet
	}
	if err != nil {
		return sessionActivity{}, err
	}
	if out.TurnActive == nil || (out.SessionID != "" && out.SessionID != sessionID) {
		return sessionActivity{}, fmt.Errorf("remote foxxycode: invalid session activity answer")
	}
	res := sessionActivity{active: *out.TurnActive}
	if raw := strings.TrimSpace(string(out.BackgroundWake)); raw != "" && raw != "null" {
		res.wokenTurn = strings.TrimSpace(out.TurnStartedAt)
	}
	return res, nil
}

func (h *Handler) applyActivityEvent(sessionID string, active bool) {
	h.mu.Lock()
	st := h.sessions[sessionID]
	if st == nil || h.controlCtx.Err() != nil {
		h.mu.Unlock()
		return
	}
	h.activitySeq++
	revision := h.activitySeq
	st.activityRevision = revision
	h.mu.Unlock()
	h.sendActivity(sessionID, active, revision)
}

func (h *Handler) sendActivity(sessionID string, active bool, revision uint64) {
	if sender, ok := h.currentSender().(controlUpdateSender); ok && h.controlCtx.Err() == nil {
		_ = sender.SendControlUpdate(sessionID, ActivityUpdate{TurnActive: active, Revision: revision})
	}
}

func sendCancelUpdate(sender acp.UpdateSender, sessionID string, update CancelUpdate) {
	if controls, ok := sender.(controlUpdateSender); ok {
		_ = controls.SendControlUpdate(sessionID, update)
		return
	}
	// session/cancel has no response in ACP; a standard text chunk keeps a
	// failure visible without adding a private shape to the protocol.
	if sender != nil && update.Error != "" {
		_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
			SessionUpdate: acp.UpdateTypeAgentMessageChunk,
			Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: "Could not stop the turn: " + update.Error + "\n"},
		})
	}
}

func (h *Handler) refreshKnownSessions() {
	h.mu.Lock()
	ids := make([]string, 0, len(h.sessions))
	for id := range h.sessions {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		h.RefreshSessionState(id)
		if refresh := h.prepareSettingsRefresh(id); refresh != nil {
			go refresh()
		}
	}
}

// SettingsRefresh asks the console to read the latest local snapshot. Its
// server version can be lower than the one before a server restart.
type SettingsRefresh struct{}

// The event stream does not replay missed settings. Fence a small history
// read against live events, local choices and subsequent connections.
func (h *Handler) prepareSettingsRefresh(id string) func() {
	h.mu.Lock()
	st := h.sessions[id]
	if st == nil || h.controlCtx.Err() != nil || (!st.hasSettings && !st.historyLoaded) {
		h.mu.Unlock()
		return nil
	}
	// The server may have restarted. Allow the first live event to
	// establish the new baseline even before the GET finishes.
	st.awaitingSettings = true
	st.settingsRevision++
	revision, versions := st.settingsRevision, st.versions
	h.mu.Unlock()
	return func() {
		ctx, cancel := context.WithTimeout(h.controlCtx, restTimeout)
		defer cancel()
		var res messagesResponse
		if err := h.getJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id)+"/messages?limit=1", &res); err != nil || res.Settings == nil {
			return
		}
		snap := *res.Settings
		h.mu.Lock()
		if ctx.Err() != nil || h.sessions[id] != st || st.settingsRevision != revision || st.versions != versions ||
			st.pendingModel != "" || st.pendingReasoning != "" || len(st.pendingSettings) != 0 {
			h.mu.Unlock()
			return
		}
		// Versions are process-local. Only a fresh read that no other
		// update has overtaken can establish a new baseline.
		st.settingsVersion = 0
		h.mirrorSettingsLocked(st, snap)
		h.mu.Unlock()
		if sender, ok := h.currentSender().(controlUpdateSender); ok {
			_ = sender.SendControlUpdate(id, SettingsRefresh{})
		}
	}
}
