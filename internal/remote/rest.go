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
	"sort"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
)

// restTimeout bounds plain REST calls; streaming requests manage their own
// lifetime through the turn context.
const restTimeout = 30 * time.Second

type errorEnvelope struct {
	Error struct {
		Message string `json:"message"`
		// Code is the machine-readable reason some routes carry (the message
		// queue does), so a client branches on it instead of on prose.
		Code string `json:"code"`
	} `json:"error"`
}

// apiError carries the HTTP status so callers can branch on 404 vs failure.
type apiError struct {
	// code is the error envelope's machine-readable reason, when it had one.
	code    string
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

// isNotFound reports whether err is a remote 404.
func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.status == http.StatusNotFound
}

// newRequest builds a request with auth and JSON headers against the remote base.
func (h *Handler) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, h.opts.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	if h.opts.Token != "" {
		req.Header.Set("Authorization", "Bearer "+h.opts.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	return req, nil
}

// remoteError turns a non-2xx response into a readable error. The auth gate
// answers with plain-text "unauthorized", everything else uses the JSON
// error envelope.
func (h *Handler) remoteError(res *http.Response, body []byte) error {
	if res.StatusCode == http.StatusUnauthorized {
		return &apiError{status: res.StatusCode, message: fmt.Sprintf("remote foxxycode %s: unauthorized (check --remote-token or FOXXYCODE_REMOTE_TOKEN)", h.opts.BaseURL)}
	}
	var env errorEnvelope
	if json.Unmarshal(body, &env) == nil && strings.TrimSpace(env.Error.Message) != "" {
		// Servers predating the structured code used this exact pre-turn
		// refusal. Other 409s can mean busy or a failed plan command.
		if res.StatusCode == http.StatusConflict && env.Error.Code == "" && env.Error.Message == "session workspace changed during attachment hydration; retry the request" {
			env.Error.Code = "workspace_changed"
		}
		return &apiError{status: res.StatusCode, code: strings.TrimSpace(env.Error.Code), message: "remote foxxycode: " + env.Error.Message}
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	if msg == "" {
		msg = res.Status
	}
	return &apiError{status: res.StatusCode, message: "remote foxxycode: " + msg}
}

// getJSON performs GET path and decodes the response into out.
func (h *Handler) getJSON(ctx context.Context, path string, out interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, restTimeout)
	defer cancel()
	req, err := h.newRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	res, err := h.hc.Do(req)
	if err != nil {
		return fmt.Errorf("remote foxxycode %s: %w", h.opts.BaseURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if res.StatusCode != http.StatusOK {
		return h.remoteError(res, body)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(body, out)
}

// postJSON performs POST path with the given body; out may be nil. Any 2xx is
// success: the queue answers a new message with 201 Created.
func (h *Handler) postJSON(ctx context.Context, path string, in interface{}, out interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, restTimeout)
	defer cancel()
	var rd io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := h.newRequest(ctx, http.MethodPost, path, rd)
	if err != nil {
		return err
	}
	res, err := h.hc.Do(req)
	if err != nil {
		return fmt.Errorf("remote foxxycode %s: %w", h.opts.BaseURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	limit := int64(4 << 20)
	queued := res.StatusCode == http.StatusCreated && strings.HasSuffix(path, "/queue")
	if queued {
		// The receipt includes both the new message and the queue snapshot.
		limit = QueueResponseLimit
	}
	body, readErr := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if queued && (readErr != nil || len(body) == 0 || int64(len(body)) > limit) {
		return errQueueReceipt
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return h.remoteError(res, body)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		if queued {
			return errQueueReceipt
		}
		return err
	}
	return nil
}

// deleteJSON performs DELETE path and decodes the answer into out (may be nil).
func (h *Handler) deleteJSON(ctx context.Context, path string, out interface{}) error {
	return h.deleteJSONWithin(ctx, path, out, 4<<20)
}

func (h *Handler) deleteJSONWithin(ctx context.Context, path string, out interface{}, limit int64) error {
	ctx, cancel := context.WithTimeout(ctx, restTimeout)
	defer cancel()
	req, err := h.newRequest(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	res, err := h.hc.Do(req)
	if err != nil {
		return fmt.Errorf("remote foxxycode %s: %w", h.opts.BaseURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > limit {
		return fmt.Errorf("remote foxxycode: DELETE response exceeds %d bytes", limit)
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return h.remoteError(res, body)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}

// queueErrorCode returns the machine-readable reason a remote refusal carried.
func queueErrorCode(err error) string {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.code
	}
	return ""
}

// patchJSON performs PATCH path with the given body.
func (h *Handler) patchJSON(ctx context.Context, path string, in interface{}) error {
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
	return nil
}

// ---- models ----

type modelRow struct {
	ID               string   `json:"id"`
	OwnedBy          string   `json:"owned_by"`
	Multimodal       bool     `json:"multimodal,omitempty"`
	ReasoningLevels  []string `json:"reasoning_levels,omitempty"`
	ReasoningDefault string   `json:"reasoning_default,omitempty"`
	// Default marks the row the server runs a session that selected no model on.
	Default bool `json:"default,omitempty"`
	// Toolset is the toolsets[] preset the model names.
	Toolset string `json:"toolset,omitempty"`
}

type modelsResponse struct {
	Data []modelRow `json:"data"`
}

// ModelMultimodal reports the remote catalog value and whether the
// model is known. A console must not consult its local models for this.
func (h *Handler) ModelMultimodal(id string) (bool, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.catalogStale {
		return false, false
	}
	if id == "" {
		id = h.defModel
	}
	for _, m := range h.models {
		if m.ID == id {
			return m.Multimodal, true
		}
	}
	return false, false
}

var errInlineFilesUnsupported = errors.New("remote server cannot confirm required attachment support. Update the server or remove the files")

// Check the server that will receive the files, including after a restart.
// Older servers ignore require_inline_files and may silently run text alone.
func (h *Handler) checkInlineFiles(ctx context.Context, parts []acp.ImagePartRef) error {
	for _, part := range parts {
		if err := session.ValidateInlineFile(part.DataURL); err != nil {
			return err
		}
	}
	var info struct {
		RequireInlineFiles bool `json:"requireInlineFiles"`
	}
	if err := h.getJSON(ctx, "/foxxycode/info", &info); err != nil {
		return fmt.Errorf("%w: %w", errInlineFilesUnsupported, err)
	}
	if !info.RequireInlineFiles {
		return errInlineFilesUnsupported
	}
	return nil
}

// ImagesRefused identifies an attachment request rejected before generation.
func ImagesRefused(err error) bool {
	var ae *apiError
	if errors.Is(err, errInlineFilesUnsupported) || errors.Is(err, session.ErrInvalidInlineFile) {
		return true
	}
	return errors.As(err, &ae) && (ae.code == "model_not_multimodal" || ae.code == "model_changed" || ae.code == "settings_changed" ||
		ae.code == "picture_budget_exceeded" || ae.code == "attachment_save_failed" || ae.code == "workspace_changed")
}

// ensureModels fetches the remote model catalog once. It doubles as the
// connectivity and authentication probe.
func (h *Handler) ensureModels(ctx context.Context) error {
	h.mu.Lock()
	loaded := len(h.models) > 0 && !h.catalogStale
	h.mu.Unlock()
	if loaded {
		return nil
	}
	return h.refreshModels(ctx)
}

func (h *Handler) invalidateCatalog() {
	h.mu.Lock()
	h.catalogRevision++
	h.catalogStale = true
	h.mu.Unlock()
}

// The initial ready event can arrive during session/new. Never return
// success for a discarded reply while the replacement is still pending.
func (h *Handler) refreshModels(ctx context.Context) error {
	for {
		current, err := h.loadCatalog(ctx)
		if current || err != nil {
			return err
		}
	}
}

func (h *Handler) loadCatalog(ctx context.Context) (bool, error) {
	h.mu.Lock()
	revision := h.catalogRevision
	h.mu.Unlock()
	var res modelsResponse
	if err := h.getJSON(ctx, "/v1/models", &res); err != nil {
		return false, err
	}
	var models []remoteModel
	var profiles []string
	defModel := ""
	for _, row := range res.Data {
		if row.OwnedBy == "foxxycode" {
			// A session profile (agent, plan, docs, ...), not a selectable backend.
			// Remembered so the mode list follows the remote instead of a hardcoded
			// pair: this fork ships more profiles than upstream does.
			profiles = append(profiles, row.ID)
			continue
		}
		if row.Default && defModel == "" {
			defModel = row.ID
		}
		models = append(models, remoteModel{
			ID:               row.ID,
			OwnedBy:          row.OwnedBy,
			Multimodal:       row.Multimodal,
			ReasoningLevels:  row.ReasoningLevels,
			ReasoningDefault: row.ReasoningDefault,
			Toolset:          row.Toolset,
		})
	}
	// The presets the server names: what a session it has not created yet
	// can pick, before any snapshot of its own says so. An older server names
	// none, and the console then offers no toolset until one does.
	var info struct {
		Toolsets []string `json:"toolsets"`
	}
	infoErr := h.getJSON(ctx, "/foxxycode/info", &info)
	h.mu.Lock()
	if revision != h.catalogRevision {
		// A concurrent refresh may already have published the new catalog.
		current := !h.catalogStale
		h.mu.Unlock()
		return current, nil
	}
	h.catalogStale = false
	if infoErr == nil {
		h.serverToolsets = info.Toolsets
	}
	h.profiles = profiles
	h.models = models
	// A server that marks no row (agent.model empty, or an older server)
	// leaves the first backend as the best guess.
	h.defModel = defModel
	if h.defModel == "" && len(models) > 0 {
		h.defModel = models[0].ID
	}
	h.mu.Unlock()
	return true, nil
}

// ---- sessions ----

type sessionListResponse struct {
	Sessions []struct {
		ID        string `json:"id"`
		Title     string `json:"title,omitempty"`
		UpdatedAt string `json:"updatedAt,omitempty"`
		CWD       string `json:"cwd,omitempty"`
		Origin    string `json:"origin,omitempty"`
		Pinned    bool   `json:"pinned,omitempty"`
	} `json:"sessions"`
	NextCursor string `json:"nextCursor,omitempty"`
}

// listSessions reads one page of the server's session list; a non-empty cwd
// narrows it to that workspace, the way ACP session/list does, and
// includePrint adds the runs of one-shot print mode the listing leaves out.
func (h *Handler) listSessions(ctx context.Context, cursor, cwd string, includePrint bool) (*sessionListResponse, error) {
	return h.listSessionsQuery(ctx, cursor, cwd, includePrint, false)
}

func (h *Handler) listSessionsQuery(ctx context.Context, cursor, cwd string, includePrint, legacy bool) (*sessionListResponse, error) {
	q := url.Values{"limit": {"100"}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if cwd != "" {
		q.Set("cwd", cwd)
	}
	if includePrint {
		if legacy {
			q.Set("include_print", "true")
		} else {
			q.Set("origin", string(session.OriginPrint))
		}
	}
	var res sessionListResponse
	if err := h.getJSON(ctx, "/foxxycode/sessions?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	return &res, nil
}

type messageRow struct {
	Role       string `json:"role"`
	Content    string `json:"content"`
	Reasoning  string `json:"reasoning,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	ToolCalls  []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls,omitempty"`
	CompactionPromptBytes int  `json:"compaction_prompt_bytes,omitempty"`
	CompactionSummary     bool `json:"compaction_summary,omitempty"`
	// BackgroundWake marks the first message of a turn a finished background
	// task started; it is replayed as the wake, not as a user message.
	BackgroundWake *llm.BackgroundWake `json:"background_wake,omitempty"`
	// GoalTurn marks the first message of a turn the session supervisor
	// started; it is replayed as the goal row, not as the instruction text
	// the model read.
	GoalTurn *llm.GoalTurn `json:"goal_turn,omitempty"`
}

type messagesResponse struct {
	Messages []messageRow `json:"messages"`
	// MessagesRev is the revision of the history these messages were read at:
	// a follower of the session's running turn passes it back as since_rev,
	// so the relay leaves out what the transcript already holds.
	MessagesRev       uint64 `json:"messagesRev"`
	SelectedModelID   string `json:"selectedModelId,omitempty"`
	SelectedReasoning string `json:"selectedReasoning,omitempty"`
	Model             string `json:"model,omitempty"`
	Mode              string `json:"mode,omitempty"`
	// Settings is the session's settings snapshot: what a surface entering
	// the session shows, its permission mode included (#362).
	Settings *acp.SessionSettings `json:"settings,omitempty"`
	// Goal is the session goal, versioned like the session_goal frames; its
	// goal is null when the session has none.
	Goal *goalPayload `json:"goal,omitempty"`
}

func (h *Handler) sessionMessages(ctx context.Context, id string) (*messagesResponse, error) {
	var res messagesResponse
	if err := h.getJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id)+"/messages", &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// DeleteSession removes a session and everything it spawned on the server
// (DELETE /foxxycode/sessions/{id}): how an --ephemeral print run leaves nothing
// behind there.
func (h *Handler) DeleteSession(ctx context.Context, id string) error {
	return h.deleteJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id), nil)
}

func (h *Handler) cancelSession(ctx context.Context, id string) error {
	return h.postJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id)+"/cancel", nil, nil)
}

func (h *Handler) patchSelectedModel(ctx context.Context, id, model string) error {
	return h.patchJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id), map[string]interface{}{
		"selectedModelId": model,
	})
}

func (h *Handler) patchSelectedReasoning(ctx context.Context, id, reasoning string) error {
	return h.patchJSON(ctx, "/foxxycode/sessions/"+url.PathEscape(id), map[string]interface{}{
		"selectedReasoning": reasoning,
	})
}

// ToolCallResult fetches the persisted full output of one tool call (ctrl+o
// expand in the console). Mirrors Manager.ToolCallResult.
func (h *Handler) ToolCallResult(sessionID, toolCallID string) (string, bool) {
	var res struct {
		Result string `json:"result"`
	}
	path := "/foxxycode/sessions/" + url.PathEscape(sessionID) + "/tool-calls/" + url.PathEscape(toolCallID)
	if err := h.getJSON(context.Background(), path, &res); err != nil {
		return "", false
	}
	if res.Result == "" {
		return "", false
	}
	return res.Result, true
}

// ---- command catalogs ----

type commandItemsResponse struct {
	Items []struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
	} `json:"items"`
}

// commandCatalog merges built-in commands and skill slash commands from the
// remote server into one ACP catalog (best effort; errors are logged).
func (h *Handler) commandCatalog(ctx context.Context, sessionID string) []acp.AvailableCommand {
	seen := map[string]bool{}
	var out []acp.AvailableCommand
	var builtins commandItemsResponse
	if err := h.getJSON(ctx, "/foxxycode/commands", &builtins); err != nil {
		h.log.Warn("remote commands catalog", "error", err)
	}
	for _, it := range builtins.Items {
		if it.Name == "" || seen[it.Name] {
			continue
		}
		seen[it.Name] = true
		out = append(out, acp.AvailableCommand{Name: it.Name, Description: it.Description})
	}
	q := url.Values{"page": {"1"}, "page_size": {"200"}}
	req, err := h.newRequest(ctx, http.MethodGet, "/foxxycode/slash-commands?"+q.Encode(), nil)
	if err == nil {
		if sessionID != "" {
			req.Header.Set("X-FoxxyCode-Session-ID", sessionID)
		}
		rctx, cancel := context.WithTimeout(ctx, restTimeout)
		defer cancel()
		req = req.WithContext(rctx)
		if res, derr := h.hc.Do(req); derr == nil {
			body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
			_ = res.Body.Close()
			var skillsPage commandItemsResponse
			if res.StatusCode == http.StatusOK && json.Unmarshal(body, &skillsPage) == nil {
				for _, it := range skillsPage.Items {
					if it.Name == "" || seen[it.Name] {
						continue
					}
					seen[it.Name] = true
					out = append(out, acp.AvailableCommand{Name: it.Name, Description: it.Description})
				}
			}
		} else {
			h.log.Warn("remote slash-commands catalog", "error", derr)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
