// Package remote implements a client for a remote foxxycode http server: it
// speaks the OpenAI-compatible SSE surface plus the /foxxycode REST routes and
// exposes them behind the same handler methods session.Manager offers, so the
// console and ACP surfaces can run against a remote agent unchanged.
package remote

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/version"
)

// Options configures a remote foxxycode connection.
type Options struct {
	// BaseURL is the remote server origin, e.g. "http://nas02:19980".
	BaseURL string
	// Token is the optional bearer credential (httpserver.auth_token on the server).
	Token string
	// Log receives client diagnostics; nil uses slog.Default().
	Log *slog.Logger
	// HTTPClient overrides the transport (tests); nil uses a dedicated client.
	HTTPClient *http.Client
	// Insecure marks a plain-http non-loopback target: the bearer token
	// travels cleartext, so surfaces warn the operator once.
	Insecure bool
}

// Handler is a remote-backed implementation of the session handler surface
// (acp.Handler plus the extras the console uses on session.Manager).
type Handler struct {
	opts Options
	hc   *http.Client
	log  *slog.Logger

	mu        sync.Mutex
	sender    acp.UpdateSender
	sessions  map[string]*sessionState
	preferred string
	// nextOrigin is the origin the next HandleSessionNew asks the server to
	// record on a session it creates (SetNextSessionOrigin).
	nextOrigin      string
	models          []remoteModel
	catalogRevision uint64
	catalogStale    bool
	toolsetsStale   bool
	profiles        []string
	defModel        string
	controlCtx      context.Context
	controlStop     context.CancelFunc
	activitySeq     uint64
	// serverToolsets are the presets GET /foxxycode/info named with the catalog.
	serverToolsets []string

	// serverPermission is the server's default for new sessions as the last
	// settings snapshot named it: what a session the server has not pinned
	// yet runs under. Guarded by mu.
	serverPermission string

	// cancelWG tracks server-side cancels posted from HandleSessionCancel.
	cancelWG sync.WaitGroup

	// usageState caches which providers the server reported as having no
	// usage source (usage.go).
	usageState

	// eventsState is the background subscription to the server's event stream
	// (events.go), which is how this client hears about a shared session.
	eventsState

	// detachedPromptsState holds the permission prompts of background
	// subagents the server announced on that stream (detached_prompts.go).
	detachedPromptsState

	// followState is the woken turns this client follows on the composer
	// relay (follow.go).
	followState
}

type sessionState struct {
	// PATCHes for an uncreated session have no server version. Order
	// their fallback writes independently for each settings field.
	writeSeq      uint64
	lastWrite     [len(settingNames)]uint64
	lastConfirmed [len(settingNames)]bool
	// createOrigin is the origin the server is asked to record when the first
	// prompt creates this session (X-FoxxyCode-Session-Origin); empty for a
	// session that exists on the server already.
	createOrigin   string
	mode           string
	pendingProfile *string // unsent ACP session/set_mode selection
	modelID        string
	reasoning      string
	// permissionMode mirrors the server session's permission mode, and
	// settingsVersion the last settings snapshot adopted (settings.go).
	permissionMode   string
	settingsVersion  uint64
	awaitingSettings bool
	settingsRevision uint64 // fences reads on reconnect against newer snapshots
	hasSettings      bool
	// Only explicit choices the server could not yet save go on the wire.
	// A snapshot includes defaults, which must not disarm --once.
	pendingPromptSettings
	pendingReplay    []messageRow
	turn             *remoteTurn
	activityRevision uint64
	queue            queueOrder
	// historyRev is the messagesRev of the transcript this client loaded, and
	// historyLoaded whether it loaded one (follow.go).
	historyRev    uint64
	historyLoaded bool

	// reasoningChoices are the levels the last snapshot offered for
	// choicesModel: the model's own plus off where its provider can turn
	// thinking off, which the model list does not name.
	reasoningChoices []string
	choicesModel     string
	// toolset and toolsetChoices mirror the last snapshot's; no choices
	// means the server has no preset.
	toolset        string
	toolsetChoices []string
	// overrides are what the last snapshot said the session changed for its
	// running and next turns.
	overrides []acp.TurnOverride

	// goal mirrors the session goal and goalVersion the version of the
	// snapshot adopted last (goal.go).
	goal        *acp.SessionGoal
	goalVersion uint64
}

// remoteTurn is the identity of one locally admitted request, not the server's
// activity: a browser-owned turn has no local request or cancellation hook.
type remoteTurn struct {
	defaults  pendingPromptSettings // held choices while the first POST is in flight
	cancel    context.CancelFunc
	cancelled bool
	sender    acp.UpdateSender
}

type remoteModel struct {
	ID               string
	OwnedBy          string
	Multimodal       bool
	ReasoningLevels  []string
	ReasoningDefault string
	Toolset          string
}

// NewHandler validates options and returns a disconnected handler; the first
// session call performs the initial catalog fetch.
func NewHandler(opts Options) (*Handler, error) {
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("remote: base URL is required")
	}
	opts.BaseURL = base
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	controlCtx, controlStop := context.WithCancel(context.Background())
	return &Handler{
		opts:        opts,
		hc:          hc,
		log:         log,
		sessions:    map[string]*sessionState{},
		controlCtx:  controlCtx,
		controlStop: controlStop,
	}, nil
}

// SetServer registers the surface sender that receives session updates and
// answers permission or question prompts (mirrors Manager.SetServer).
func (h *Handler) SetServer(sender acp.UpdateSender) {
	h.mu.Lock()
	h.sender = sender
	h.mu.Unlock()
}

// BaseURL reports the remote origin (for banners and diagnostics).
func (h *Handler) BaseURL() string { return h.opts.BaseURL }

// session returns (creating if needed) the local state for a session id.
func (h *Handler) session(id string) *sessionState {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, ok := h.sessions[id]
	if !ok {
		st = &sessionState{mode: "agent"}
		h.sessions[id] = st
	}
	return st
}

// beginTurn registers the cancel hook for one in-flight turn.
func (h *Handler) beginTurn(st *sessionState, cancel context.CancelFunc, sender acp.UpdateSender) (*remoteTurn, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if st.turn != nil {
		return nil, fmt.Errorf("remote foxxycode: the session is busy (another local request is running)")
	}
	turn := &remoteTurn{cancel: cancel, sender: sender}
	st.turn = turn
	return turn, nil
}

// endTurn drops the cancel hook and reports whether the turn was cancelled.
func (h *Handler) endTurn(st *sessionState, turn *remoteTurn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if st.turn == turn {
		st.turn = nil
	}
	return turn.cancelled
}

// rememberEffectiveModel records the model the server reports for a turn so
// later config options show the real selection.
func (h *Handler) rememberEffectiveModel(id, model string) {
	st := h.session(id)
	h.mu.Lock()
	if st.modelID == "" {
		st.modelID = model
	}
	h.mu.Unlock()
}

// currentSender returns the registered surface sender.
func (h *Handler) currentSender() acp.UpdateSender {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sender
}

// ---- acp.Handler ----

// HandleInitialize advertises the same capabilities as a local agent; the
// remote server owns tools, skills, and MCP.
func (h *Handler) HandleInitialize(_ context.Context, params acp.InitializeParams) (*acp.InitializeResult, error) {
	h.log.Info("initialize (remote)", "client", params.ClientInfo, "remote", h.opts.BaseURL)
	return &acp.InitializeResult{
		ProtocolVersion: acp.ProtocolVersion,
		AgentCapabilities: acp.AgentCapabilities{
			LoadSession:         true,
			SessionCapabilities: &acp.SessionCaps{},
			PromptCapabilities:  &acp.PromptCapabilities{EmbeddedContext: true},
		},
		AgentInfo: acp.ImplementationInfo{
			Name:    acp.AgentName,
			Title:   acp.AgentTitle + " (remote)",
			Version: version.Get(),
		},
		AuthMethods: []string{},
	}, nil
}

// HandleSessionNew mints a session id for the remote server. A preferred id
// (console --session-id / -c) that already exists remotely is reopened: its
// transcript replays once the surface signals readiness.
func (h *Handler) HandleSessionNew(ctx context.Context, params acp.SessionNewParams) (*acp.SessionNewResult, error) {
	if err := h.refreshModels(ctx); err != nil {
		return nil, err
	}
	h.mu.Lock()
	preferred := h.preferred
	h.preferred = ""
	origin := h.nextOrigin
	h.nextOrigin = ""
	h.mu.Unlock()

	id := preferred
	if id == "" {
		// The same shape every session carries; the server pins the bundle
		// under this exact id on the first prompt (EnsureHTTPSession).
		var err error
		if id, err = session.NewSessionID(); err != nil {
			return nil, fmt.Errorf("session/new: %w", err)
		}
	} else if err := session.ValidateFolderSessionID(id); err != nil {
		return nil, fmt.Errorf("session/new: %w", err)
	}

	st := h.session(id)
	fresh := preferred == ""
	if preferred != "" {
		msgs, err := h.sessionMessages(ctx, id)
		switch {
		case isNotFound(err):
			// no such session remotely: a fresh one starts under this id
			fresh = true
		case err != nil:
			return nil, fmt.Errorf("session/new: reopen %s: %w", id, err)
		case err == nil:
			h.adoptHistory(id, st, msgs, true)
		}
	}

	if fresh && origin != "" {
		// The server creates the bundle on the first prompt, and records the
		// origin only then: the header is harmless on any later one.
		h.mu.Lock()
		st.createOrigin = origin
		h.mu.Unlock()
	}

	h.log.Info("remote session created", "id", id, "remote", h.opts.BaseURL)
	// A reopened session may have a background subagent already waiting.
	h.offerDetachedPromptsFor(id)
	return &acp.SessionNewResult{
		SessionID:     id,
		Modes:         h.modeState(st),
		ConfigOptions: h.configOptions(st),
	}, nil
}

// HandleSessionLoad replays a remote session transcript to the sender.
func (h *Handler) HandleSessionLoad(ctx context.Context, params acp.SessionLoadParams) (*acp.SessionLoadResult, error) {
	if err := h.refreshModels(ctx); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(params.SessionID)
	msgs, err := h.sessionMessages(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("session/load: %w", err)
	}
	st := h.session(id)
	h.adoptHistory(id, st, msgs, false)
	h.replayMessages(id, msgs.Messages)
	// A background subagent of this session may have asked before the console
	// opened it; the server announced that prompt then, and it is shown now.
	h.offerDetachedPromptsFor(id)
	return &acp.SessionLoadResult{
		Modes:         h.modeState(st),
		ConfigOptions: h.configOptions(st),
	}, nil
}

// Opening a preferred id and explicitly loading a session adopt the same
// settings. Only the time of replay differs.
func (h *Handler) adoptHistory(id string, st *sessionState, msgs *messagesResponse, deferReplay bool) {
	h.mu.Lock()
	if deferReplay {
		st.pendingReplay = msgs.Messages
	}
	// The snapshot is the session's own settings, the permission mode among
	// them: what the console shows on entering the session. The top-level
	// selectedReasoning names what a running turn holds, so it stands in
	// only for a server that sends no snapshot.
	if msgs.Settings == nil {
		if msgs.SelectedModelID != "" {
			st.modelID = msgs.SelectedModelID
		}
		st.reasoning = msgs.SelectedReasoning
		if msgs.Mode != "" && st.pendingProfile == nil {
			st.mode = msgs.Mode
		}
	}
	st.historyRev, st.historyLoaded = msgs.MessagesRev, true
	if msgs.Settings != nil && st.adoptReadVersion(msgs.read, msgs.Settings.Version) {
		h.mirrorSettingsLocked(st, *msgs.Settings)
	}
	h.mu.Unlock()
	// The goal is the session's too: the footer shows it on entering.
	if msgs.Goal != nil {
		h.mirrorGoal(id, msgs.Goal.Goal, msgs.Goal.Version)
	}
}

// HandleSessionList lists the remote server's sessions (newest first). The
// local cwd filter does not apply: remote sessions live in the remote
// workspace.
func (h *Handler) HandleSessionList(ctx context.Context, params acp.SessionListParams) (*acp.SessionListResult, error) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	cwd := ""
	if params.CWD != nil {
		cwd = strings.TrimSpace(*params.CWD)
	}
	res, err := h.listSessions(ctx, cursor, cwd, false)
	if err != nil {
		return nil, err
	}
	out := &acp.SessionListResult{Sessions: []acp.SessionListInfo{}}
	for _, row := range res.Sessions {
		info := acp.SessionListInfo{SessionID: row.ID, CWD: row.CWD}
		if row.Title != "" {
			t := row.Title
			info.Title = &t
		}
		if row.UpdatedAt != "" {
			u := row.UpdatedAt
			info.UpdatedAt = &u
		}
		out.Sessions = append(out.Sessions, info)
	}
	if res.NextCursor != "" {
		c := res.NextCursor
		out.NextCursor = &c
	}
	return out, nil
}

// LatestSessionID is the session the server changed last, for --continue.
// The listing puts pinned sessions first whatever its order, so the answer is
// the newest stamp of the page rather than its first row; includePrint counts
// the runs of one-shot print mode, which only a print run continues.
func (h *Handler) LatestSessionID(ctx context.Context, includePrint bool) (string, error) {
	latest, err := h.latestRemoteSessionID(ctx, includePrint, false)
	if err != nil {
		return "", err
	}
	if latest == "" && includePrint {
		latest, err = h.latestRemoteSessionID(ctx, true, true)
		if err != nil {
			return "", err
		}
	}
	if latest == "" {
		return "", errors.New(`no previous session on the remote server (run one first, e.g. foxxycode --remote <server> -p "...")`)
	}
	return latest, nil
}

func (h *Handler) latestRemoteSessionID(ctx context.Context, includePrint, legacy bool) (string, error) {
	latest, latestAt := "", time.Time{}
	legacyCandidates := map[string]struct{}{}
	cursor := ""
	for {
		res, err := h.listSessionsQuery(ctx, cursor, "", includePrint, legacy)
		if err != nil {
			return "", fmt.Errorf("list remote sessions: %w", err)
		}
		sawUnpinned := false
		for _, row := range res.Sessions {
			if legacy && strings.TrimSpace(row.Origin) != "" {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, row.UpdatedAt)
			if err != nil {
				at = time.Time{}
			}
			if latest == "" || at.After(latestAt) {
				latest, latestAt = row.ID, at
			}
			if legacy {
				legacyCandidates[row.ID] = struct{}{}
			}
			sawUnpinned = sawUnpinned || !row.Pinned
		}
		if (!legacy && sawUnpinned) || res.NextCursor == "" {
			break
		}
		if len(res.Sessions) == 0 || res.NextCursor == cursor {
			return "", errors.New("remote session pagination did not advance")
		}
		cursor = res.NextCursor
	}
	if legacy && len(legacyCandidates) > 1 {
		return "", fmt.Errorf("cannot identify the previous legacy print run among %d unmarked sessions; use --session-id <id>", len(legacyCandidates))
	}
	return latest, nil
}

// HandleSessionPrompt runs a turn against the registered surface sender.
func (h *Handler) HandleSessionPrompt(ctx context.Context, params acp.SessionPromptParams) (*acp.SessionPromptResult, error) {
	return h.HandleSessionPromptWithSender(ctx, params, h.currentSender(), nil)
}

// HandleSessionSetMode switches the agent/plan profile used for the next
// prompt. The mode lives client-side: the HTTP surface selects it per turn.
func (h *Handler) HandleSessionSetMode(_ context.Context, params acp.SessionSetModeParams) error {
	if !h.knownProfile(params.ModeID) {
		return fmt.Errorf("unknown mode: %s", params.ModeID)
	}
	st := h.session(params.SessionID)
	h.mu.Lock()
	st.writeSeq++
	st.recordWrite(st.writeSeq, session.SettingsChange{Mode: &params.ModeID}, 0)
	st.mode = params.ModeID
	st.pendingProfile = &params.ModeID
	st.supersedePending(session.SettingsChange{Mode: &params.ModeID})
	h.mu.Unlock()
	if sender := h.currentSender(); sender != nil {
		_ = sender.SendSessionUpdate(params.SessionID, acp.ModeUpdate{
			SessionUpdate: acp.UpdateTypeCurrentModeUpdate,
			CurrentModeID: params.ModeID,
		})
		_ = sender.SendSessionUpdate(params.SessionID, acp.ConfigOptionUpdate{
			SessionUpdate: acp.UpdateTypeConfigOptionUpdate,
			ConfigOptions: h.configOptions(st),
		})
	}
	return nil
}

// HandleSessionSetConfigOption adjusts mode, model, reasoning or the
// permission mode; the last goes through the server's setter like its
// browser's.
func (h *Handler) HandleSessionSetConfigOption(ctx context.Context, params acp.SessionSetConfigOptionParams) (*acp.SessionSetConfigOptionResult, error) {
	st := h.session(params.SessionID)
	var ch session.SettingsChange
	var key string
	var seq uint64
	if params.ConfigID == "model" || params.ConfigID == "reasoning" {
		h.mu.Lock()
		st.writeSeq++
		seq = st.writeSeq
		h.mu.Unlock()
	}
	switch params.ConfigID {
	case "mode":
		if err := h.HandleSessionSetMode(ctx, acp.SessionSetModeParams{SessionID: params.SessionID, ModeID: params.Value}); err != nil {
			return nil, err
		}
		return &acp.SessionSetConfigOptionResult{ConfigOptions: h.configOptions(st)}, nil
	case "model":
		if err := h.ensureModels(ctx); err != nil {
			return nil, err
		}
		h.mu.Lock()
		known := false
		for _, m := range h.models {
			if m.ID == params.Value {
				known = true
				break
			}
		}
		h.mu.Unlock()
		if !known {
			return nil, fmt.Errorf("unknown model value: %q", params.Value)
		}
		ch.Model = &params.Value
		key = "selectedModelId"
	case "reasoning":
		if err := h.ensureModels(ctx); err != nil {
			return nil, err
		}
		value := strings.TrimSpace(params.Value)
		h.mu.Lock()
		modelID := st.modelID
		if modelID == "" {
			modelID = h.defModel
		}
		var levels []string
		for _, model := range h.models {
			if model.ID == modelID {
				levels = model.ReasoningLevels
				break
			}
		}
		// The server's snapshot names off where the provider can turn
		// thinking off; the model list does not.
		if st.choicesModel == modelID && len(st.reasoningChoices) > 0 {
			levels = st.reasoningChoices
		}
		h.mu.Unlock()
		if len(levels) == 0 {
			return nil, fmt.Errorf("reasoning is not available for model %q", modelID)
		}
		if value != "" {
			known := false
			for _, level := range levels {
				if level == value {
					known = true
					break
				}
			}
			if !known {
				return nil, fmt.Errorf("unknown reasoning value: %q", value)
			}
		}
		params.Value = value
		ch.Reasoning = &value
		key = "selectedReasoning"
	case "permission_mode":
		// The server's own setter decides, as it does for its browser.
		value := params.Value
		if _, err := h.ApplySessionSettings(ctx, params.SessionID, session.SettingsChange{PermissionMode: &value, Source: "remote"}); err != nil {
			return nil, err
		}
		return &acp.SessionSetConfigOptionResult{ConfigOptions: h.configOptions(st)}, nil
	case "toolset":
		value := params.Value
		if _, err := h.ApplySessionSettings(ctx, params.SessionID, session.SettingsChange{Toolset: &value, Source: "remote"}); err != nil {
			return nil, err
		}
		return &acp.SessionSetConfigOptionResult{ConfigOptions: h.configOptions(st)}, nil
	default:
		return nil, fmt.Errorf("unknown config option: %q", params.ConfigID)
	}

	snap, _, err := h.patchSettings(ctx, params.SessionID, map[string]any{key: params.Value}, nil)
	if err != nil && !isNotFound(err) {
		return nil, err
	}
	h.mu.Lock()
	superseded := st.recordWrite(seq, ch, snap.Version)
	if superseded[params.ConfigID] || (snap.Version != 0 && snap.Version < st.settingsVersion) {
		h.mu.Unlock()
		return &acp.SessionSetConfigOptionResult{ConfigOptions: h.configOptions(st)}, nil
	}
	st.supersedePending(ch)
	if snap.Version != 0 {
		st.keepNewerSettings(&snap, superseded)
		h.mirrorSettingsLocked(st, snap)
	} else {
		st.applyWithoutSnapshot(ch, isNotFound(err))
		if isNotFound(err) {
			if ch.Model != nil {
				st.pendingModel = params.Value
			} else {
				st.pendingReasoning = params.Value
			}
		}
	}
	h.mu.Unlock()
	options := h.configOptions(st)
	if sender := h.currentSender(); sender != nil {
		_ = sender.SendSessionUpdate(params.SessionID, acp.ConfigOptionUpdate{
			SessionUpdate: acp.UpdateTypeConfigOptionUpdate,
			ConfigOptions: options,
		})
	}
	return &acp.SessionSetConfigOptionResult{ConfigOptions: options}, nil
}

// HandleSessionCancel asks the server to stop, then signals only the matching
// local turn after acknowledgement. A failure leaves that turn running and
// reports an error to the surface so Stop remains retryable.
func (h *Handler) HandleSessionCancel(params acp.SessionCancelParams) {
	st := h.session(params.SessionID)
	h.mu.Lock()
	turn := st.turn
	sender := h.sender
	if turn != nil {
		sender = turn.sender
	}
	h.mu.Unlock()
	// The server-side cancel is posted off the caller's goroutine (a key
	// handler must not wait on the network), but tracked, so a surface that
	// is about to exit can wait for it with WaitCancels.
	h.cancelWG.Add(1)
	go func() {
		defer h.cancelWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.cancelSession(ctx, params.SessionID); err != nil {
			h.log.Warn("remote cancel", "session", params.SessionID, "error", err)
			sendCancelUpdate(sender, params.SessionID, CancelUpdate{Error: err.Error()})
			return
		}
		h.mu.Lock()
		matching := turn != nil && st.turn == turn && !turn.cancelled
		if matching {
			turn.cancelled = true
		}
		h.mu.Unlock()
		if matching {
			turn.cancel()
		}
		sendCancelUpdate(sender, params.SessionID, CancelUpdate{})
		h.RefreshSessionState(params.SessionID)
	}()
}

// WaitCancels blocks until every server-side cancel posted by
// HandleSessionCancel has completed, or until d elapses. The console calls
// it on its way out so a detached server turn is not left running just
// because the process exited before the request left the machine.
func (h *Handler) WaitCancels(d time.Duration) {
	done := make(chan struct{})
	go func() {
		h.cancelWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		h.log.Warn("remote cancel still in flight at exit", "timeout", d.String())
	}
}

// ---- session.Manager extras used by the console surface ----

// HandleSessionReady flushes the deferred reopen replay and publishes the
// remote slash command catalog.
func (h *Handler) HandleSessionReady(sessionID string) {
	st := h.session(sessionID)
	h.RefreshSessionState(sessionID)
	h.mu.Lock()
	replay := st.pendingReplay
	st.pendingReplay = nil
	h.mu.Unlock()
	if len(replay) > 0 {
		h.replayMessages(sessionID, replay)
	}
	// A goal the session carries is on screen from the start, as the local
	// manager sends it on ready.
	h.sendHeldGoal(sessionID)
	if sender := h.currentSender(); sender != nil {
		if commands := h.commandCatalog(context.Background(), sessionID); len(commands) > 0 {
			_ = sender.SendSessionUpdate(sessionID, acp.AvailableCommandsUpdate{
				SessionUpdate:     acp.UpdateTypeAvailableCommandsUpdate,
				AvailableCommands: commands,
			})
		}
	}
	// The footer is populated before the first prompt, like the local
	// console's session-ready refresh; the server's cache answers when warm,
	// and the load never waits for it.
	h.pullProviderUsageAsync(sessionID, false)
}

// SetNextSessionOrigin sets the origin the next HandleSessionNew asks the
// server to record on the session it creates (one-shot print mode marks its
// runs "print"). A session the server already stores is never relabelled: the
// mark is spent without being sent.
func (h *Handler) SetNextSessionOrigin(origin string) {
	h.mu.Lock()
	h.nextOrigin = strings.TrimSpace(origin)
	h.mu.Unlock()
}

// SetPreferredSessionID pins the id the next HandleSessionNew adopts.
func (h *Handler) SetPreferredSessionID(id string) {
	h.mu.Lock()
	h.preferred = strings.TrimSpace(id)
	h.mu.Unlock()
}

// ForgetLiveSession drops local per-session state.
func (h *Handler) ForgetLiveSession(id string) {
	h.mu.Lock()
	delete(h.sessions, id)
	h.mu.Unlock()
}

// SessionByID always returns nil: remote sessions have no local state bundle.
func (h *Handler) SessionByID(string) *session.State { return nil }

// FileStore always returns nil: persistence lives on the remote server.
func (h *Handler) FileStore() *session.FileStore { return nil }

// ---- option builders and replay ----

// profileModes lists the session profiles the remote advertised in GET /v1/models,
// falling back to the two every build has when the catalogue has not loaded yet.
func (h *Handler) profileModes() []acp.SessionMode {
	h.mu.Lock()
	ids := append([]string(nil), h.profiles...)
	h.mu.Unlock()
	if len(ids) == 0 {
		return []acp.SessionMode{
			{ID: "agent", Name: "Agent", Description: "Execute tasks with full tool access"},
			{ID: "plan", Name: "Plan", Description: "Plan and design without code execution"},
		}
	}
	out := make([]acp.SessionMode, 0, len(ids))
	for _, id := range ids {
		out = append(out, acp.SessionMode{ID: id, Name: profileDisplayName(id)})
	}
	return out
}

func (h *Handler) knownProfile(id string) bool {
	for _, m := range h.profileModes() {
		if m.ID == id {
			return true
		}
	}
	return false
}

// profileDisplayName title-cases a profile id for the picker; the HTTP catalogue
// carries ids only.
func profileDisplayName(id string) string {
	if id == "" {
		return id
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

func (h *Handler) modeState(st *sessionState) *acp.ModeState {
	h.mu.Lock()
	mode := st.mode
	h.mu.Unlock()
	if mode == "" {
		mode = "agent"
	}
	return &acp.ModeState{
		CurrentModeID:  mode,
		AvailableModes: h.profileModes(),
	}
}

// configOptions mirrors session.BuildACPConfigOptions with the remote model
// catalog. The permission option is there once a snapshot of the server's was
// adopted (a loaded session, a change), for a session the server has not
// pinned yet as the mode the server is configured with; before any snapshot
// the answer is the server's alone.
func (h *Handler) configOptions(st *sessionState) []acp.ConfigOption {
	h.mu.Lock()
	snap := h.localSettingsLocked("", st)
	choices, choicesModel := st.reasoningChoices, st.choicesModel
	models := h.models
	permission := snap.PermissionMode
	if permission == "" {
		permission = h.serverPermission
	}
	toolset, toolsetChoices := snap.Toolset, snap.ToolsetChoices
	h.mu.Unlock()
	out := h.modelConfigOptions(snap, models, choices, choicesModel)
	if len(toolsetChoices) > 0 {
		opts := make([]acp.ConfigOptionValue, 0, len(toolsetChoices))
		for _, c := range toolsetChoices {
			opts = append(opts, acp.ConfigOptionValue{Value: c, Name: c})
		}
		out = append(out, acp.ConfigOption{ID: "toolset", Name: "Toolset", Category: "_toolset",
			Type: "select", CurrentValue: toolset, Options: opts})
	}
	if permission != "" {
		out = append(out, session.PermissionModeOption(permission))
	}
	return out
}

// toolsetLocked is the toolset a session runs with and what it can pick: its
// last snapshot's, else, for a session the server has not created yet, the
// presets the server named and default, showing the pick held for it or the
// toolset of its model. No choices while the server names no preset. h.mu is
// held.
func (h *Handler) toolsetLocked(st *sessionState) (string, []string) {
	if st.hasSettings {
		return st.toolset, append([]string(nil), st.toolsetChoices...)
	}
	if len(h.serverToolsets) == 0 {
		return "", nil
	}
	choices := append(append([]string(nil), h.serverToolsets...), config.ToolsetDefault)
	value := st.toolset
	if value == "" {
		model := st.modelID
		if model == "" {
			model = h.defModel
		}
		for _, m := range h.models {
			if m.ID == model {
				value = m.Toolset
			}
		}
	}
	if value == "" {
		value = config.ToolsetDefault
	}
	return value, choices
}

// modelConfigOptions is the mode, the model and the reasoning option of a
// session over the remote model catalog.
func (h *Handler) modelConfigOptions(snap acp.SessionSettings, models []remoteModel, choices []string, choicesModel string) []acp.ConfigOption {
	mode, current, reasoning := snap.Mode, snap.Model, snap.Reasoning
	if mode == "" {
		mode = "agent"
	}
	out := []acp.ConfigOption{{
		ID:           "mode",
		Name:         "Session mode",
		Description:  "Agent runs tools; Plan focuses on design without execution.",
		Category:     "mode",
		Type:         "select",
		CurrentValue: mode,
		Options:      profileOptionValues(h.profileModes()),
	}}
	if len(models) == 0 {
		return out
	}
	values := make([]acp.ConfigOptionValue, 0, len(models))
	for _, m := range models {
		values = append(values, acp.ConfigOptionValue{Value: m.ID, Name: m.ID, Description: m.OwnedBy})
	}
	out = append(out, acp.ConfigOption{
		ID:           "model",
		Name:         "Model",
		Description:  "LLM used for this session (remote catalog).",
		Category:     "model",
		Type:         "select",
		CurrentValue: current,
		Options:      values,
	})
	for _, model := range models {
		levels := model.ReasoningLevels
		if choicesModel == model.ID && len(choices) > 0 {
			levels = choices
		}
		if model.ID != current || len(levels) == 0 {
			continue
		}
		currentReasoning := ""
		if hasReasoningLevel(levels, reasoning) {
			currentReasoning = reasoning
		} else if hasReasoningLevel(levels, model.ReasoningDefault) {
			currentReasoning = model.ReasoningDefault
		}
		reasoningValues := make([]acp.ConfigOptionValue, 0, len(levels))
		for _, level := range levels {
			reasoningValues = append(reasoningValues, acp.ConfigOptionValue{Value: level, Name: level})
		}
		out = append(out, acp.ConfigOption{
			ID:           "reasoning",
			Name:         "Reasoning",
			Description:  "Reasoning effort for this model.",
			Category:     "model",
			Type:         "select",
			CurrentValue: currentReasoning,
			Options:      reasoningValues,
		})
		break
	}
	return out
}

func hasReasoningLevel(levels []string, value string) bool {
	for _, level := range levels {
		if level == value {
			return true
		}
	}
	return false
}

// replayMessages mirrors Manager.replayConversation over REST message rows.
func (h *Handler) replayMessages(sessionID string, rows []messageRow) {
	sender := h.currentSender()
	if sender == nil {
		return
	}
	toolNames := map[string]string{}
	for _, row := range rows {
		switch row.Role {
		case "user":
			if row.BackgroundWake != nil {
				_ = sender.SendSessionUpdate(sessionID, session.BackgroundWakeUpdate(row.BackgroundWake))
				continue
			}
			// A goal turn's first message is the supervisor's: replayed as
			// the row it was live, never as its instruction text.
			if row.GoalTurn != nil {
				_ = sender.SendSessionUpdate(sessionID, session.GoalTurnUpdate(row.GoalTurn))
				continue
			}
			text := row.Content
			if row.CompactionSummary {
				// Replayed from the preamble on when the row was written inside
				// a turn: its request is already shown at its own place.
				text = session.SummaryReplayText(llm.Message{Content: text, CompactionPromptBytes: row.CompactionPromptBytes})
			}
			if text = strings.TrimSpace(text); text != "" {
				_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
					SessionUpdate: acp.UpdateTypeUserMessageChunk,
					Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: text},
				})
			}
		case "assistant":
			if text := strings.TrimSpace(row.Content); text != "" {
				_ = sender.SendSessionUpdate(sessionID, acp.MessageChunkUpdate{
					SessionUpdate: acp.UpdateTypeAgentMessageChunk,
					Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: text},
				})
			}
			for _, tc := range row.ToolCalls {
				toolNames[tc.ID] = tc.Function.Name
				_ = sender.SendSessionUpdate(sessionID, acp.ToolCallUpdate{
					SessionUpdate: acp.UpdateTypeToolCall,
					ToolCallID:    tc.ID,
					Title:         tc.Function.Name,
					Kind:          replayKind(tc.Function.Name),
					Status:        "pending",
				})
			}
		case "tool":
			if row.ToolCallID == "" {
				continue
			}
			display, meta := session.PreviewToolResultForSessionUpdate(toolNames[row.ToolCallID], row.Content)
			var content []acp.ToolCallResultItem
			if display != "" {
				content = []acp.ToolCallResultItem{
					{Type: "content", Content: acp.ContentBlock{Type: acp.ContentTypeText, Text: display}},
				}
			}
			_ = sender.SendSessionUpdate(sessionID, acp.ToolCallStatusUpdate{
				SessionUpdate: acp.UpdateTypeToolCallUpdate,
				ToolCallID:    row.ToolCallID,
				Status:        "completed",
				Content:       content,
				Meta:          meta,
			})
		}
	}
}

// replayKind maps a tool name to the ACP tool kind used by transcript boxes.
func replayKind(name string) string {
	switch name {
	case "read_file", "list_files", "grep":
		return "read"
	case "write_file", "edit_file", "apply_patch":
		return "write"
	case "run_command":
		return "run_command"
	default:
		return "other"
	}
}

// profileOptionValues renders the mode catalogue as config-option values.
func profileOptionValues(modes []acp.SessionMode) []acp.ConfigOptionValue {
	out := make([]acp.ConfigOptionValue, 0, len(modes))
	for _, m := range modes {
		out = append(out, acp.ConfigOptionValue{Value: m.ID, Name: m.Name, Description: m.Description})
	}
	return out
}
