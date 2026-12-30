package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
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
	st := h.session(sid)
	h.mu.Lock()
	st.writeSeq++
	seq := st.writeSeq
	var base session.SettingsChange
	if ch.Turns > 0 {
		base = st.heldDefaultsFor(&ch)
	}
	h.mu.Unlock()
	var revision *uint64
	if !base.Empty() {
		// Only restore a held default if no intervening PATCH has changed
		// the session. The response carries the revision for the override.
		var err error
		revision, err = h.readSettingsRevision(ctx, sid)
		if err != nil && !isNotFound(err) {
			return acp.SessionSettings{}, err
		}
		if revision == nil {
			// A missing session or older server cannot guard the two
			// writes. Keep the pair ordered on the next prompt instead.
			return h.applySettings(ctx, sid, st, seq, ch, nil, true)
		}
		h.mu.Lock()
		base = st.heldDefaultsFor(&ch)
		h.mu.Unlock()
		if !base.Empty() {
			if _, err := h.applySettings(ctx, sid, st, seq, base, revision, false); err != nil {
				return acp.SessionSettings{}, err
			}
		}
	}
	return h.applySettings(ctx, sid, st, seq, ch, revision, false)
}

// Keep a baseline for comparing the server snapshot after a conflict.
// A newer choice made on another client must also supersede a held default.
type settingsProbe struct {
	Revision *uint64              `json:"settingsRevision"`
	Settings *acp.SessionSettings `json:"settings"`
}

func (h *Handler) probeSettings(ctx context.Context, sid string) (settingsProbe, error) {
	var probe settingsProbe
	err := h.getJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(sid)+"/messages?limit=1", &probe)
	if err == nil && probe.Settings != nil {
		h.mirrorSettings(sid, *probe.Settings)
	}
	return probe, err
}

func (h *Handler) readSettingsRevision(ctx context.Context, sid string) (*uint64, error) {
	probe, err := h.probeSettings(ctx, sid)
	return probe.Revision, err
}

// A temporary selection can arrive before the first prompt is accepted
// or after a refusal. In either case its base must precede it on the server.
func (st *sessionState) heldDefaultsFor(ch *session.SettingsChange) session.SettingsChange {
	held := st.pendingPromptSettings
	if st.turn != nil {
		sent := st.turn.defaults
		sent.discardSuperseded(st)
		held.pendingSettings = append(slices.Clone(sent.pendingSettings), held.pendingSettings...)
		if held.pendingModel == "" {
			held.pendingModel = sent.pendingModel
		}
		if held.pendingReasoning == "" {
			held.pendingReasoning = sent.pendingReasoning
		}
	}
	return held.defaultsFor(ch)
}

func (h *Handler) applySettings(ctx context.Context, sid string, st *sessionState, seq uint64, ch session.SettingsChange, revision *uint64, deferWrite bool) (acp.SessionSettings, error) {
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
	var snap acp.SessionSettings
	var hasSnapshot bool
	var err error
	if !deferWrite {
		if revision != nil {
			h.mu.Lock()
			newer := st.newerWrite(seq, ch)
			h.mu.Unlock()
			if newer {
				return h.SessionSettings(sid)
			}
		}
		snap, hasSnapshot, err = h.patchSettings(ctx, sid, body, revision)
	}
	if err != nil && !isNotFound(err) {
		var ae *apiError
		if revision != nil && errors.As(err, &ae) && ae.code == "settings_changed" {
			h.mu.Lock()
			newer := st.newerWrite(seq, ch)
			h.mu.Unlock()
			if newer {
				return h.SessionSettings(sid)
			}
			// A different client may have won. Do not retry this PATCH
			// or silently replay the superseded default on the next POST.
			if _, refreshErr := h.readSettingsRevision(ctx, sid); refreshErr != nil {
				return acp.SessionSettings{}, errors.Join(err, refreshErr)
			}
		}
		return acp.SessionSettings{}, err
	}
	// A new session cannot validate a PATCH. Check the current server
	// catalog before acknowledging a named preset, even during a reload.
	if (deferWrite || isNotFound(err)) && ch.Toolset != nil && *ch.Toolset != config.ToolsetDefault {
		var info struct {
			Toolsets []string `json:"toolsets"`
		}
		if err := h.getJSON(ctx, "/foxxycode/info", &info); err != nil {
			return acp.SessionSettings{}, fmt.Errorf("check remote toolsets: %w", err)
		}
		if !slices.Contains(info.Toolsets, *ch.Toolset) {
			return acp.SessionSettings{}, fmt.Errorf("unknown toolset %q", *ch.Toolset)
		}
	}
	h.mu.Lock()
	// A reply includes the entire snapshot. A newer write may have
	// completed while this request was in flight, even if one of the
	// PATCHes raced the creation of the session and returned 404.
	superseded := st.recordWrite(seq, ch, snap.Version)
	if len(superseded) > 0 {
		remaining := withoutPending([]session.SettingsChange{ch}, superseded, false)
		if len(remaining) == 0 {
			snap = h.localSettingsLocked(sid, st)
			h.mu.Unlock()
			return snap, nil
		}
		ch = remaining[0]
		st.keepNewerSettings(&snap, superseded)
	}
	if !hasSnapshot {
		// A 204 acknowledges just the named fields. Unlike a missing
		// session, it must never replay the change on the next prompt.
		missing := deferWrite || isNotFound(err)
		st.supersedePending(ch)
		st.applyWithoutSnapshot(ch, missing)
		if missing {
			st.pendingSettings = append(st.pendingSettings, ch)
		}
		snap = h.sessionSettingsLocked(sid, st)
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
	st.supersedePending(ch)
	h.mirrorSettingsLocked(st, snap)
	st.overlayDefaults(&snap)
	h.mu.Unlock()
	return snap, nil
}

func (st *sessionState) newerWrite(seq uint64, ch session.SettingsChange) bool {
	for i, name := range settingNames {
		if st.lastWrite[i] > seq && settingValue(ch, name) != nil {
			return true
		}
	}
	return false
}

// A legacy selector and an ordinary PATCH must disarm the same fields.
func (st *sessionState) applyWithoutSnapshot(ch session.SettingsChange, missing bool) {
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
	if missing {
		return
	}
	st.settingsRevision++
	st.awaitingSettings = false
	st.overrides = slices.DeleteFunc(st.overrides, func(o acp.TurnOverride) bool {
		return settingValue(ch, o.Setting) != nil && (ch.Turns == 0 || !o.Active)
	})
	if ch.Turns > 0 {
		for _, field := range settingNames {
			if v := settingValue(ch, field); v != nil {
				st.overrides = append(st.overrides, acp.TurnOverride{Setting: field, Value: *v, TurnsLeft: ch.Turns})
			}
		}
	}
}

func (h *Handler) patchSettings(ctx context.Context, sid string, body map[string]any, revision *uint64) (acp.SessionSettings, bool, error) {
	if revision != nil {
		body["ifSettingsRevision"] = *revision
	}
	var out struct {
		Revision *uint64              `json:"settingsRevision"`
		Settings *acp.SessionSettings `json:"settings"`
	}
	err := h.patchJSONInto(ctx, "/foxxycode/sessions/"+url.PathEscape(sid), body, &out)
	if revision != nil && out.Revision != nil {
		*revision = *out.Revision
	}
	if out.Settings == nil {
		return acp.SessionSettings{}, false, err
	}
	return *out.Settings, true, err
}

// Between confirmed snapshots the server's version wins, even if it
// applied simultaneous PATCHes in reverse order. A held first-prompt
// choice has no server version, so it still uses local submission order.
func (st *sessionState) recordWrite(seq uint64, ch session.SettingsChange, version uint64) map[string]bool {
	var superseded map[string]bool
	for i, field := range settingNames {
		newerSnapshot := st.lastConfirmed[i] && version > st.settingsVersion
		if st.lastWrite[i] > seq && !newerSnapshot {
			if superseded == nil {
				superseded = make(map[string]bool)
			}
			superseded[field] = true
		} else if settingValue(ch, field) != nil {
			st.lastWrite[i] = max(seq, st.lastWrite[i])
			st.lastConfirmed[i] = version != 0
		}
	}
	return superseded
}

func (st *sessionState) keepNewerSettings(snap *acp.SessionSettings, fields map[string]bool) {
	if fields[session.SettingModel] {
		snap.Model = st.modelID
		snap.ReasoningChoices = st.reasoningChoices
	}
	if fields[session.SettingReasoning] {
		snap.Reasoning = st.reasoning
	}
	if fields[session.SettingToolset] {
		snap.Toolset = st.toolset
	}
	if fields[session.SettingMode] {
		snap.Mode = st.mode
	}
	if fields[session.SettingPermissionMode] {
		snap.PermissionMode = st.permissionMode
	}
	snap.Overrides = slices.DeleteFunc(snap.Overrides, func(o acp.TurnOverride) bool { return fields[o.Setting] })
	for _, o := range st.overrides {
		if fields[o.Setting] {
			snap.Overrides = append(snap.Overrides, o)
		}
	}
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
		if err := h.checkInlineFiles(h.controlCtx, parts); err != nil {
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
		if errors.Is(err, errQueueReceipt) {
			return session.QueuedMessage{Text: text, Mode: mode}, true, err.Error(), nil
		}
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
	// Only the fields changed by another successful setter while the
	// request was in flight must be skipped on restoration.
	versions, turnVersions [len(settingNames)]uint64
	unconfirmed            bool
	refused                bool
}

func (h *Handler) takePendingSettings(st *sessionState) pendingPromptSettings {
	h.mu.Lock()
	defer h.mu.Unlock()
	pending := st.pendingPromptSettings
	if st.turn != nil {
		st.turn.defaults = pending
		st.turn.defaults.pendingSettings = slices.Clone(pending.pendingSettings)
		st.turn.defaults.keepDefaults()
	}
	st.pendingPromptSettings = pendingPromptSettings{versions: pending.versions, turnVersions: pending.turnVersions}
	return pending
}

// Only a definite refusal before the turn starts is safe to retry. Keep
// changes made while the request was in flight after the earlier choices.
func (h *Handler) restorePendingSettings(st *sessionState, pending pendingPromptSettings) {
	h.mu.Lock()
	defer h.mu.Unlock()
	pending.discardSuperseded(st)
	st.unconfirmed = st.unconfirmed || pending.unconfirmed
	st.refused = st.refused || pending.refused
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
	h.mirrorSettingsLocked(st, snap)
}

func (h *Handler) mirrorSettingsLocked(st *sessionState, snap acp.SessionSettings) {
	if snap.Version != 0 && snap.Version < st.settingsVersion {
		return
	}
	st.awaitingSettings = false
	// A refused first POST can create the session before we have seen
	// any events. A subsequent explicit choice wins even if it equals
	// the initial value (in particular, a switch back to asking permission).
	// Keep unrelated defaults and standalone temporary choices.
	if len(snap.WrittenDefaults) > 0 {
		held := st.heldDefaultsFor(nil)
		changed := make(map[string]bool)
		for i, name := range settingNames {
			if slices.Contains(snap.WrittenDefaults, name) && settingValue(held, name) != nil {
				st.versions[i]++
				changed[name] = true
			}
		}
		if len(changed) > 0 {
			st.remove(changed)
		}
	}
	// Older servers only expose changes between ordered snapshots.
	if st.hasSettings && snap.Version > st.settingsVersion {
		var changed session.SettingsChange
		if snap.Model != "" && snap.Model != st.modelID {
			changed.Model = &snap.Model
		}
		if snap.Mode != "" && snap.Mode != st.mode {
			changed.Mode = &snap.Mode
		}
		if snap.Reasoning != st.reasoning {
			changed.Reasoning = &snap.Reasoning
		}
		if snap.Toolset != st.toolset {
			changed.Toolset = &snap.Toolset
		}
		if snap.PermissionMode != st.permissionMode {
			changed.PermissionMode = &snap.PermissionMode
		}
		if !changed.Empty() {
			st.supersedePending(changed)
		}
	}
	st.settingsRevision++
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
	changed := changedFields(ch)
	for i, name := range settingNames {
		if changed[name] {
			if ch.Turns > 0 {
				p.turnVersions[i]++
			} else {
				p.versions[i]++
			}
		}
	}
	if ch.Turns > 0 {
		p.pendingSettings = withoutPending(p.pendingSettings, changed, true)
		return
	}
	p.remove(changed)
}

func changedFields(ch session.SettingsChange) map[string]bool {
	changed := make(map[string]bool)
	for _, name := range settingNames {
		if settingValue(ch, name) != nil {
			changed[name] = true
		}
	}
	return changed
}

// Called with h.mu held, after network I/O during which other clients
// could have selected new values for some of the pending fields.
func (p *pendingPromptSettings) discardSuperseded(st *sessionState) {
	changed := make(map[string]bool)
	for i, name := range settingNames {
		if st.versions[i] != p.versions[i] {
			changed[name] = true
		} else if st.turnVersions[i] != p.turnVersions[i] {
			p.pendingSettings = withoutPending(p.pendingSettings, map[string]bool{name: true}, true)
		}
	}
	if len(changed) > 0 {
		p.remove(changed)
	}
}

func (p *pendingPromptSettings) remove(changed map[string]bool) {
	if changed[session.SettingModel] {
		p.pendingModel = ""
	}
	if changed[session.SettingReasoning] {
		p.pendingReasoning = ""
	}
	p.pendingSettings = withoutPending(p.pendingSettings, changed, false)
}

func (p *pendingPromptSettings) defaultsFor(ch *session.SettingsChange) session.SettingsChange {
	var base session.SettingsChange
	if ch != nil {
		base.Source = ch.Source
	}
	if (ch == nil || ch.Model != nil) && p.pendingModel != "" {
		v := p.pendingModel
		base.Model = &v
	}
	if (ch == nil || ch.Reasoning != nil) && p.pendingReasoning != "" {
		v := p.pendingReasoning
		base.Reasoning = &v
	}
	for _, held := range p.pendingSettings {
		if held.Turns > 0 {
			continue
		}
		if (ch == nil || ch.Model != nil) && held.Model != nil {
			base.Model = held.Model
		}
		if (ch == nil || ch.Reasoning != nil) && held.Reasoning != nil {
			base.Reasoning = held.Reasoning
		}
		if (ch == nil || ch.Toolset != nil) && held.Toolset != nil {
			base.Toolset = held.Toolset
		}
		if (ch == nil || ch.Mode != nil) && held.Mode != nil {
			base.Mode = held.Mode
		}
		if (ch == nil || ch.PermissionMode != nil) && held.PermissionMode != nil {
			base.PermissionMode = held.PermissionMode
			base.SessionOnly = held.SessionOnly
		}
	}
	return base
}

// A lost response is not evidence that a one-turn setting is still unused.
// Only persistent choices are candidates for reconciliation.
func (p *pendingPromptSettings) keepDefaults() {
	p.pendingSettings = slices.DeleteFunc(p.pendingSettings, func(c session.SettingsChange) bool { return c.Turns > 0 })
	p.unconfirmed = p.pendingModel != "" || p.pendingReasoning != "" || len(p.pendingSettings) > 0
}

// Only the permanent fields of the snapshot can confirm a held default.
// A temporary selection on the same field should run before the default.
func (p *pendingPromptSettings) reconcileDefaults(snap acp.SessionSettings) {
	confirmed := make(map[string]bool)
	base := p.defaultsFor(nil)
	for name, value := range map[string]string{session.SettingModel: snap.Model, session.SettingReasoning: snap.Reasoning, session.SettingToolset: snap.Toolset, session.SettingMode: snap.Mode, session.SettingPermissionMode: snap.PermissionMode} {
		if v := settingValue(base, name); v != nil && (*v == value || slices.Contains(snap.WrittenDefaults, name)) {
			confirmed[name] = true
		}
	}
	p.remove(confirmed)
}

// Split out defaults that would disarm another client's upcoming choice.
// The original pending changes stay intact until the request is accepted.
func (p pendingPromptSettings) splitArmed(armed map[string]bool) (pendingPromptSettings, pendingPromptSettings) {
	if len(armed) == 0 {
		return p, pendingPromptSettings{}
	}
	held := p
	other := make(map[string]bool)
	for _, name := range settingNames {
		if !armed[name] {
			other[name] = true
		}
	}
	held.remove(other)
	held.keepDefaults()
	p.remove(armed)
	return p, held
}

// A successful turn may have spent the last temporary choice. Only then
// commit the corresponding default, conditional on that same snapshot.
// Keep outstanding choices for the next turn if the refresh or PATCH fails.
func (h *Handler) finishRetry(ctx context.Context, sid string, st *sessionState, held pendingPromptSettings, seq uint64) {
	probe, err := h.probeSettings(ctx, sid)
	if !held.unconfirmed {
		return
	}
	defer func() {
		if !held.defaultsFor(nil).Empty() {
			h.restorePendingSettings(st, held)
		}
	}()
	if err != nil || probe.Settings == nil || probe.Revision == nil {
		return
	}
	h.mu.Lock()
	held.discardSuperseded(st)
	h.mu.Unlock()
	held.reconcileDefaults(*probe.Settings)
	ready, _ := held.splitArmed(armedSettings(probe.Settings.Overrides))
	if ch := ready.defaultsFor(nil); !ch.Empty() {
		if _, err := h.applySettings(ctx, sid, st, seq, ch, probe.Revision, false); err == nil {
			held.remove(changedFields(ch))
		}
	}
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
	return h.sessionSettingsLocked(sid, st), nil
}

func (h *Handler) sessionSettingsLocked(sid string, st *sessionState) acp.SessionSettings {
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
	return snap
}

// overlayDefaults keeps the server snapshot intact for comparisons with
// later events. A first snapshot can describe defaults that a retry will
// replace with the persistent choices still held by this client.
func (p *pendingPromptSettings) overlayDefaults(snap *acp.SessionSettings) {
	if p.pendingModel != "" {
		snap.Model = p.pendingModel
	}
	if p.pendingReasoning != "" {
		snap.Reasoning = p.pendingReasoning
	}
	for _, ch := range p.pendingSettings {
		if ch.Turns != 0 {
			continue
		}
		if ch.Model != nil {
			snap.Model = *ch.Model
		}
		if ch.Reasoning != nil {
			snap.Reasoning = *ch.Reasoning
		}
		if ch.Mode != nil {
			snap.Mode = *ch.Mode
		}
		if ch.PermissionMode != nil {
			snap.PermissionMode = *ch.PermissionMode
		}
		if ch.Toolset != nil {
			snap.Toolset = *ch.Toolset
		}
	}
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
	st.overlayDefaults(&snap)
	for _, m := range h.models {
		if m.ID == snap.Model {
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
var settingNames = [...]string{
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
	st := h.session(payload.SessionID)
	h.mu.Lock()
	reset := st.awaitingSettings
	if reset {
		st.settingsVersion = 0
	}
	h.mirrorSettingsLocked(st, payload.Settings)
	st.overlayDefaults(&payload.Settings)
	h.mu.Unlock()
	if reset {
		if controls, ok := h.currentSender().(controlUpdateSender); ok {
			_ = controls.SendControlUpdate(payload.SessionID, SettingsRefresh{})
		}
	}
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
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return h.remoteError(res, body)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}
