package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// SetQueueModePreference saves the operator's answer to the first queued send
// as agent.queue_mode in the server's config.yaml. The server takes the whole
// document on PUT, so the one key is changed on the document it answers with,
// kept as raw JSON: a field this console does not know - a server newer than
// the console - goes back exactly as it came instead of being dropped.
func (h *Handler) SetQueueModePreference(mode session.QueueMode) error {
	if !session.ValidQueueMode(mode) {
		return fmt.Errorf("invalid queue mode %q", mode)
	}
	var doc map[string]json.RawMessage
	if err := h.getJSON(h.controlCtx, "/foxxycode/config", &doc); err != nil {
		return err
	}
	agent := map[string]json.RawMessage{}
	if raw, ok := doc["agent"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &agent); err != nil {
			return fmt.Errorf("read agent config: %w", err)
		}
	}
	value, err := json.Marshal(string(mode))
	if err != nil {
		return err
	}
	agent["queue_mode"] = value
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	if doc["agent"], err = json.Marshal(agent); err != nil {
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	req, err := h.newRequest(h.controlCtx, http.MethodPut, "/foxxycode/config", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	res, err := h.hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return h.remoteError(res, answer)
	}
	return nil
}

// QueueModePreference reads agent.queue_mode from the server's config.
func (h *Handler) QueueModePreference() (session.QueueMode, error) {
	var doc config.ConfigJSON
	if err := h.getJSON(h.controlCtx, "/foxxycode/config", &doc); err != nil {
		return "", err
	}
	return session.QueueMode(doc.Agent.QueueMode), nil
}

// ApplySessionSettings changes the remote session's settings through PATCH
// /foxxycode/sessions/{id}, the setter the server's browser uses, and mirrors
// the snapshot it answers with. The snapshot arrives on the events stream
// too (event: session_settings), like a change any other client makes, and
// like every change the operator makes it carries no notice: the footer
// shows it.
//
// The server pins a session on its first prompt. Until then there is nothing
// to patch: the change is mirrored here and held, and it rides in at the
// start of that prompt as the commands that ask for it (FormatSettingsCommands),
// which the server takes before the turn like any typed command.
func (h *Handler) ApplySessionSettings(ctx context.Context, sessionID string, ch session.SettingsChange) (acp.SessionSettings, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return acp.SessionSettings{}, fmt.Errorf("remote: settings need a session id")
	}
	body := map[string]interface{}{}
	if ch.Model != nil {
		body["selectedModelId"] = *ch.Model
	}
	if ch.Reasoning != nil {
		body["selectedReasoning"] = *ch.Reasoning
	}
	if ch.Toolset != nil {
		body["selectedToolset"] = *ch.Toolset
	}
	if ch.Mode != nil {
		body["mode"] = *ch.Mode
	}
	if ch.PermissionMode != nil {
		body["permissionMode"] = *ch.PermissionMode
		body["sessionOnly"] = ch.SessionOnly
	}
	if ch.Turns > 0 {
		body["turns"] = ch.Turns
	}
	var out struct {
		Settings acp.SessionSettings `json:"settings"`
	}
	err := h.patchJSONInto(ctx, "/foxxycode/sessions/"+url.PathEscape(sid), body, &out)
	st := h.session(sid)
	if err != nil && !isNotFound(err) {
		return acp.SessionSettings{}, err
	}
	h.mu.Lock()
	st.supersedePending(ch)
	if isNotFound(err) {
		st.pendingSettings = append(st.pendingSettings, ch)
		if ch.Turns == 0 {
			if ch.Model != nil {
				st.modelID = *ch.Model
			}
			if ch.Reasoning != nil {
				st.reasoning = *ch.Reasoning
			}
			if ch.Toolset != nil {
				st.toolset = *ch.Toolset
			}
			if ch.Mode != nil {
				st.mode = *ch.Mode
			}
			if ch.PermissionMode != nil {
				st.permissionMode = *ch.PermissionMode
			}
		}
		snap := h.localSettingsLocked(sid, st)
		h.mu.Unlock()
		if sender := h.currentSender(); sender != nil {
			_ = sender.SendSessionUpdate(sid, acp.SessionSettingsUpdate{
				SessionUpdate: acp.UpdateTypeSessionSettings,
				Settings:      snap,
				Source:        "remote",
			})
		}
		return snap, nil
	}
	h.mu.Unlock()
	h.mirrorSettings(sid, out.Settings)
	return out.Settings, nil
}

// EnqueueFollowUp queues what the operator typed during a remote turn. The
// server takes settings commands off its start (they apply at once) and
// answers without a message when nothing was left to queue.
func (h *Handler) EnqueueFollowUp(_ context.Context, sessionID, text, _ string) (session.QueuedMessage, bool, string, error) {
	return h.EnqueueFollowUpWithMode(context.Background(), sessionID, text, "", session.QueueModeSteer, nil)
}

func (h *Handler) EnqueueFollowUpWithMode(ctx context.Context, sessionID, text, source string, mode session.QueueMode, parts []acp.ImagePartRef) (session.QueuedMessage, bool, string, error) {
	return h.EnqueueFollowUpWithLocale(ctx, sessionID, text, source, mode, parts, "")
}

func (h *Handler) EnqueueFollowUpWithLocale(_ context.Context, sessionID, text, _ string, mode session.QueueMode, parts []acp.ImagePartRef, lang string) (session.QueuedMessage, bool, string, error) {
	if len(parts) > 0 {
		if err := h.checkInlineFiles(h.controlCtx); err != nil {
			return session.QueuedMessage{}, false, "", err
		}
	}
	fence := h.queueRequestFence(sessionID)
	var out struct {
		queueResponse
		ImagesDropped int    `json:"images_dropped"`
		Notice        string `json:"notice"`
	}
	if err := h.postJSON(h.controlCtx, queuePath(sessionID), map[string]interface{}{"text": text, "mode": mode, "inline_files": parts, "require_inline_files": len(parts) > 0, "lang": lang}, &out); err != nil {
		return session.QueuedMessage{}, false, "", translateQueueError(err)
	}
	h.publishQueue(sessionID, out.queueResponse, fence)
	if out.ImagesDropped > 0 {
		// Older servers can accept the text alone. Retrying would queue it twice.
		out.Notice = strings.TrimSpace(fmt.Sprintf("%s The server dropped %d attachment(s) because the model does not take images.", out.Notice, out.ImagesDropped))
	}
	if out.Message == nil {
		return session.QueuedMessage{}, false, out.Notice, nil
	}
	return *out.Message, true, out.Notice, nil
}

// Commands and ACP selector metadata for the first prompt of a new session.
type pendingPromptSettings struct {
	pendingSettings                []session.SettingsChange
	pendingModel, pendingReasoning string
}

func (h *Handler) takePendingSettings(st *sessionState) pendingPromptSettings {
	h.mu.Lock()
	defer h.mu.Unlock()
	pending := st.pendingPromptSettings
	st.pendingPromptSettings = pendingPromptSettings{}
	return pending
}

// Only a definite refusal before the turn starts is safe to retry. Keep
// changes made while the request was in flight after the earlier choices.
func (h *Handler) restorePendingSettings(st *sessionState, pending pendingPromptSettings) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if st.pendingModel == "" {
		st.pendingModel = pending.pendingModel
	}
	if st.pendingReasoning == "" {
		st.pendingReasoning = pending.pendingReasoning
	}
	st.pendingSettings = dropPendingArmedBy(append(pending.pendingSettings, st.pendingSettings...), st.overrides)
}

// mirrorSettings adopts the server's snapshot for the footer and selectors.
func (h *Handler) mirrorSettings(sessionID string, snap acp.SessionSettings) {
	st := h.session(sessionID)
	h.mu.Lock()
	defer h.mu.Unlock()
	if snap.Version != 0 && snap.Version < st.settingsVersion {
		return
	}
	st.hasSettings = true
	st.settingsVersion = snap.Version
	if snap.Model != "" {
		st.modelID = snap.Model
	}
	st.reasoning = snap.Reasoning
	if snap.Mode != "" {
		st.mode = snap.Mode
	}
	st.permissionMode = snap.PermissionMode
	if snap.ConfiguredPermissionMode != "" {
		h.serverPermission = snap.ConfiguredPermissionMode
	}
	// Every snapshot names the choices of its model, none included: an
	// empty list clears what an older one offered.
	st.reasoningChoices = append([]string(nil), snap.ReasoningChoices...)
	st.choicesModel = snap.Model
	// No choices means the server has no preset: no toolset selector.
	st.toolset = snap.Toolset
	st.toolsetChoices = append([]string(nil), snap.ToolsetChoices...)
	st.overrides = append([]acp.TurnOverride(nil), snap.Overrides...)
	// A snapshot that already arms a setting this client held for a session
	// the server had not created speaks for the server: the change is armed
	// there, so the held copy would list it twice and ask for it again with
	// the first prompt. Only an armed override covers a held turn-scoped
	// change; an active one is just the running turn's own value.
	st.pendingSettings = dropPendingArmedBy(st.pendingSettings, snap.Overrides)
}

// dropPendingArmedBy removes the turn-scoped fields of the held changes that
// snap already arms, and a change left with none. A session-scoped change
// (Turns == 0) is never listed as an override and stays held.
func dropPendingArmedBy(pending []session.SettingsChange, snap []acp.TurnOverride) []session.SettingsChange {
	armed := armedSettings(snap)
	if len(armed) == 0 {
		return pending
	}
	return withoutPending(pending, armed, true)
}

// A refused first request can still create the session. A later successful
// PATCH must take precedence over the pending command on retry. h.mu is held.
func (p *pendingPromptSettings) supersedePending(ch session.SettingsChange) {
	if ch.Turns != 0 {
		return
	}
	if ch.Model != nil {
		p.pendingModel = ""
	}
	if ch.Reasoning != nil {
		p.pendingReasoning = ""
	}
	if len(p.pendingSettings) == 0 {
		return
	}
	changed := make(map[string]bool)
	for _, name := range settingNames {
		changed[name] = settingValue(ch, name) != nil
	}
	p.pendingSettings = withoutPending(p.pendingSettings, changed, false)
}

func withoutPending(pending []session.SettingsChange, changed map[string]bool, turnsOnly bool) []session.SettingsChange {
	out := make([]session.SettingsChange, 0, len(pending))
	for _, ch := range pending {
		if turnsOnly && ch.Turns == 0 {
			out = append(out, ch)
			continue
		}
		if changed[session.SettingModel] {
			ch.Model = nil
		}
		if changed[session.SettingToolset] {
			ch.Toolset = nil
		}
		if changed[session.SettingReasoning] {
			ch.Reasoning = nil
		}
		if changed[session.SettingMode] {
			ch.Mode = nil
		}
		if changed[session.SettingPermissionMode] {
			ch.PermissionMode = nil
		}
		if !ch.Empty() {
			out = append(out, ch)
		}
	}
	return out
}

// armedSettings names the settings snap arms for the next operator turns.
// An override that is only active is the running turn's own value and arms
// nothing.
func armedSettings(snap []acp.TurnOverride) map[string]bool {
	var armed map[string]bool
	for _, o := range snap {
		if o.TurnsLeft <= 0 {
			continue
		}
		if armed == nil {
			armed = make(map[string]bool, len(snap))
		}
		armed[o.Setting] = true
	}
	return armed
}

// mergeOverrides lists the server snapshot's overrides together with the ones
// this client holds for a session the server has not created yet. A setting
// the server already arms is listed once, from the server: the local copy of
// the same change would show it twice and a consumer would spend its turns
// twice.
func mergeOverrides(server, local []acp.TurnOverride) []acp.TurnOverride {
	out := append([]acp.TurnOverride(nil), server...)
	armed := armedSettings(server)
	for _, o := range local {
		if o.TurnsLeft > 0 && armed[o.Setting] {
			continue
		}
		out = append(out, o)
	}
	return out
}

// SessionSettings returns what this client holds of a session's settings:
// the server's last snapshot it adopted - a loaded session's, a change's -
// with what it holds for a session the server has not created yet. The
// console shows it on entering the session.
func (h *Handler) SessionSettings(sessionID string) (acp.SessionSettings, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return acp.SessionSettings{}, fmt.Errorf("remote: settings need a session id")
	}
	st := h.session(sid)
	h.mu.Lock()
	defer h.mu.Unlock()
	snap := h.localSettingsLocked(sid, st)
	snap.Version = st.settingsVersion
	snap.ConfiguredPermissionMode = h.serverPermission
	if snap.PermissionMode == "" {
		snap.PermissionMode = h.serverPermission
	}
	if st.choicesModel == snap.Model && len(st.reasoningChoices) > 0 {
		snap.ReasoningChoices = append([]string(nil), st.reasoningChoices...)
	}
	snap.Overrides = mergeOverrides(st.overrides, snap.Overrides)
	return snap, nil
}

// localSettingsLocked builds a snapshot from what this client holds, for a
// session the server does not have yet. h.mu is held.
func (h *Handler) localSettingsLocked(sessionID string, st *sessionState) acp.SessionSettings {
	model := st.modelID
	if model == "" {
		model = h.defModel
	}
	snap := acp.SessionSettings{
		SessionID:      sessionID,
		Model:          model,
		Reasoning:      st.reasoning,
		Mode:           st.mode,
		PermissionMode: st.permissionMode,
	}
	snap.Toolset, snap.ToolsetChoices = h.toolsetLocked(st)
	for _, m := range h.models {
		if m.ID == model {
			snap.ReasoningChoices = append([]string(nil), m.ReasoningLevels...)
		}
	}
	// One armed override per setting, the last change winning and listed in
	// the settings' own order: a second change of the same setting replaces
	// the first, the way the server arms them.
	armed := make(map[string]acp.TurnOverride, 4)
	for _, ch := range st.pendingSettings {
		if ch.Turns == 0 {
			continue
		}
		for _, setting := range settingNames {
			value := settingValue(ch, setting)
			if value != nil {
				armed[setting] = acp.TurnOverride{Setting: setting, Value: *value, TurnsLeft: ch.Turns}
			}
		}
	}
	for _, setting := range settingNames {
		if o, ok := armed[setting]; ok {
			snap.Overrides = append(snap.Overrides, o)
		}
	}
	return snap
}

// settingNames are the settings an override can name, in the order they are
// listed in (the session package's settingOrder).
var settingNames = []string{
	session.SettingModel, session.SettingReasoning, session.SettingToolset, session.SettingMode, session.SettingPermissionMode,
}

// settingValue is the value ch names for setting, nil when it leaves it
// alone.
func settingValue(ch session.SettingsChange, setting string) *string {
	switch setting {
	case session.SettingModel:
		return ch.Model
	case session.SettingReasoning:
		return ch.Reasoning
	case session.SettingToolset:
		return ch.Toolset
	case session.SettingMode:
		return ch.Mode
	case session.SettingPermissionMode:
		return ch.PermissionMode
	}
	return nil
}

// applySettingsEvent forwards a server's event: session_settings to the
// console, after mirroring it.
func (h *Handler) applySettingsEvent(data string) {
	var payload struct {
		SessionID string              `json:"sessionId"`
		Settings  acp.SessionSettings `json:"settings"`
		Notice    string              `json:"notice"`
		Source    string              `json:"source"`
	}
	if json.Unmarshal([]byte(data), &payload) != nil || payload.SessionID == "" {
		return
	}
	h.mirrorSettings(payload.SessionID, payload.Settings)
	if sender := h.currentSender(); sender != nil {
		_ = sender.SendSessionUpdate(payload.SessionID, acp.SessionSettingsUpdate{
			SessionUpdate: acp.UpdateTypeSessionSettings,
			Settings:      payload.Settings,
			Notice:        payload.Notice,
			Source:        payload.Source,
		})
	}
}

// patchJSONInto is patchJSON decoding the answer into out.
func (h *Handler) patchJSONInto(ctx context.Context, path string, in interface{}, out interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, restTimeout)
	defer cancel()
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := h.newRequest(ctx, http.MethodPatch, path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	res, err := h.hc.Do(req)
	if err != nil {
		return fmt.Errorf("remote foxxycode %s: %w", h.opts.BaseURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return h.remoteError(res, body)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}
