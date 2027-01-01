package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/mcp"
	"github.com/hijera/foxxycode-agent/internal/mention"
	"github.com/hijera/foxxycode-agent/internal/skills"
	"github.com/hijera/foxxycode-agent/internal/version"
)

// AgentRunner is a function that runs the ReAct loop for a prompt turn.
// It is provided at Manager construction time to avoid circular imports.
// sender is used for session updates and permission prompts (ACP server or HTTP bridge).
type AgentRunner func(ctx context.Context, state *State, prompt []acp.ContentBlock, sender acp.UpdateSender) (string, error)

// Manager handles all active sessions and implements acp.Handler.
type Manager struct {
	cfgAt atomic.Pointer[config.Config]
	// server is the surface the manager sends updates and permission prompts
	// to (ACP server or HTTP bridge). SetServer injects it after construction,
	// and it is read from request handlers and from the background MCP
	// connect alike, so it is guarded: an interface value read while another
	// goroutine writes it can tear.
	serverMu   sync.RWMutex
	server     acp.UpdateSender
	skillsLoad *skills.Loader
	// cfgObservers are told whenever the live configuration is replaced, from
	// whichever path replaced it (see config_observers.go).
	cfgObserverMu  sync.Mutex
	cfgObservers   map[int]func(*config.Config)
	cfgObserverSeq int
	// cfgReplaceMu preserves configuration publication order across writers.
	cfgReplaceMu sync.Mutex
	// configAdjust re-applies the decisions the process took outside
	// config.yaml (the command-line flags, the credentials in the
	// environment) to every configuration installed through
	// ReplaceConfigChecked, so a save cannot drop them.
	configAdjust func(*config.Config) error

	// deleting marks sessions whose bundles are being removed by
	// DeleteSessionTree, so a turn racing the delete is refused instead of
	// usage is the provider usage cache and schedule (provider_usage.go).
	usage providerUsageState
	// windows caches the context windows provider listings report
	// (context_window.go).
	windows contextWindowState
	runner  AgentRunner
	// goalJudge and goalVerifier check a goal turn's result
	// (supervisor.go); nil judge means the model-based default.
	goalJudge    GoalJudge
	goalVerifier GoalVerifier
	// goalChainStart runs the first turn of a session a goal chain opened,
	// nil where nothing can (goal_chain.go); goalChainRetry is the schedule
	// of its retries while that session's turn lock is held.
	goalChainStart GoalChainStarter
	goalChainRetry goalChainRetry
	log            *slog.Logger
	// defaultCWD is used when session/new passes an empty cwd (from CLI default or os.Getwd).
	defaultCWD string
	store      *FileStore

	// mentionSessions keeps the session listing "@session:" completion reads
	// (mention_search.go).
	mentionSessions mentionSessionCache

	// preferredNewSessionID, when non-empty before session/new is handled, selects the id for the next new session (--session-id).
	preferredNewSessionID string

	// loadFlights deduplicates concurrent loads of the same session id (manager_load_flight.go).
	loadFlights  sync.Map // sessionID -> *loadFlight
	initializing sync.Map // sessionID -> *sessionInitialization

	// nextSessionOrigin, when non-empty before session/new is handled, is the
	// origin the next session/new stamps on the session it creates (one-shot
	// print mode marks its runs "print"); a session/new that reopens a stored
	// bundle spends it without applying it.
	nextSessionOrigin string

	sessions        map[string]*State
	closingSessions map[string]chan struct{} // guarded by mu
	mu              sync.RWMutex

	// backgroundMCP moves the configured MCP dial of the sessions the manager
	// opens, new or restored, to a worker the state owns
	// (SetBackgroundMCPConnect); only the console sets it.
	backgroundMCP atomic.Bool
	// backgroundNewMCP does the same for new sessions only
	// (SetNewSessionsBackgroundMCP); foxxycode serve sets it.
	backgroundNewMCP atomic.Bool
	// deferNewBundle leaves a new session's bundle off the disk until its
	// first prompt (SetDeferNewSessionBundle); the console sets it.
	deferNewBundle atomic.Bool
	// mcpConnectTimeout overrides defaultMCPConnectTimeout; tests shorten it.
	mcpConnectTimeout time.Duration
	// mcpPool shares the configured MCP servers between the sessions of the
	// manager (mcp_pool.go): one connection per global server, one per
	// workspace for a project server, each session holding a lease.
	mcpPool *mcp.Pool
	// keepGlobalMCP says the global servers start with the manager and stay
	// up for its life (StartGlobalMCPServers).
	keepGlobalMCP atomic.Bool
	// mcpTrust is the mcp.project_trust the live sessions' configured servers
	// were last reconciled under. A configuration replacement compares the
	// new policy with it rather than with the previous object, which a
	// management surface may already have changed in place
	// (mcp.SetProjectTrust mirrors the policy into the live configuration).
	mcpTrust atomic.Value
	// mcpDecls is what <home>/mcp.json declared when the live sessions were
	// last reconciled with it (ReloadMCPDeclarations): server name -> the
	// digest of its declaration and its switch.
	mcpDeclMu sync.Mutex
	mcpDecls  map[string]string
	// mcpWatchStop ends the watcher of <home>/mcp.json that
	// StartGlobalMCPServers starts; nil until then.
	mcpWatchMu   sync.Mutex
	mcpWatchStop context.CancelFunc

	// stubTurnMu guards in-process turns when flock is unavailable or SessionDir is empty.
	stubTurnMu sync.Map // sessionID -> *sync.Mutex

	// activeTurns counts prompt turns in flight in THIS process, keyed by session id, so
	// turnActive can be reported correctly even where TurnLockHeld is a no-op (Windows).
	// See turn_active.go for why it is a count rather than a set.
	activeTurnMu sync.Mutex
	activeTurns  map[string]int
	// turnStarted is when each of those sessions went from no turn to one. A
	// client that joins a turn late counts its clock from here.
	turnStarted map[string]time.Time
	// turnWakes is the wake of each of those turns that finished background
	// tasks started, for a client that joins it after TurnPhaseWoken went out.
	turnWakes map[string]*llm.BackgroundWake

	// turnObservers receive the started/ended edges of activeTurns (see turn_events.go).
	turnObserverMu  sync.Mutex
	turnObservers   map[int]func(TurnEvent)
	turnObserverSeq int
	// queueObservers fan every message queue change out to the surfaces that
	// have clients of their own (manager_queue.go).
	queueObserverMu  sync.Mutex
	queueObservers   map[int]func(acp.MessageQueueUpdate)
	queueObserverSeq int
	// settingsObs fans every change of a session's settings out the same way
	// (settings.go).
	settingsObs settingsObservers
	// goalObs fans every goal change out to the surfaces (goal.go).
	goalObs goalObservers

	// deleting counts the DeleteSessionTree calls currently covering a
	// session, so a turn racing the delete is refused instead of recreating
	// the bundle through its persist hook; the mark holds until the last of
	// them finishes.
	deletingMu sync.Mutex
	deleting   map[string]int

	// kept holds the process-memory settings of the sessions no surface holds
	// live right now (settings_state.go): a surface that lets go of a session
	// - the console does on /new and /resume - must not take its permission
	// mode and its armed overrides with it, since those last as long as the
	// process (#362).
	keptMu sync.Mutex
	kept   map[string]processSettings

	// testHooks pause the manager at points a test needs to observe; every
	// field is nil outside tests (see export_test.go).
	testHooks struct {
		// afterSnapshotRead runs before the loaded state is built.
		afterSnapshotRead func()
		// afterSubagentPublish runs once a child state is in the live map and
		// before its bundle exists.
		afterSubagentPublish func(*State)
		// beforeSubagentPublish runs once a child state is built (for a
		// resumed child: its bundle read) and before it is published.
		beforeSubagentPublish func(*State)
		// beforeComposerTurnLock runs before the HTTP composer starts admission.
		beforeComposerTurnLock func(sessionID string)
		// beforeTurnAdmission runs at the start of beginTurn, after the
		// caller resolved its state and before anything is registered.
		beforeTurnAdmission func(sessionID string)
		// beforeTurnAdmissionRecheck runs after a turn installed its cancel
		// function and before it rechecks admission.
		beforeTurnAdmissionRecheck func(sessionID string)
		// afterTreeScan runs once DeleteSessionTree took its first snapshot
		// of the tree and before it marks anything.
		afterTreeScan func(rootID string)
		// beforeSessionCreationLock runs immediately before creation admission.
		beforeSessionCreationLock func(sessionID string)
		// beforeLinkedDeleteProbe runs with linked-delete admission held.
		beforeLinkedDeleteProbe func(sessionID string)
		// beforeInitialSessionSave runs after the layout and startup hooks exist.
		beforeInitialSessionSave func(sessionID string)
	}
}

// NewManager creates a session manager. defaultCWD is the fallback filesystem root when the
// ACP client omits cwd; may be empty if every session supplies a non-empty cwd.
// store may be nil to disable persistence.
func NewManager(cfg *config.Config, server acp.UpdateSender, runner AgentRunner, log *slog.Logger, defaultCWD string, store *FileStore) *Manager {
	skillsDirs := cfg.Skills.SearchDirs()
	m := &Manager{
		server:     server,
		runner:     runner,
		skillsLoad: skills.NewLoader(skillsDirs),
		log:        log,
		defaultCWD: defaultCWD,
		store:      store,
		sessions:   make(map[string]*State),
	}
	m.mcpPool = mcp.NewPool(m.log)
	m.mcpPool.SetDialTimeout(defaultMCPConnectTimeout)
	m.mcpPool.SetStopDelay(cfg.MCP.EffectiveIdleTimeout())
	m.mcpPool.SetWanted(m.mcpServerWanted)
	m.mcpTrust.Store(cfg.MCP.ResolvedProjectTrust())
	m.mcpDecls = globalMCPDeclarations(cfg, m.log)
	m.cfgAt.Store(cfg)
	return m
}

// Cfg returns the current configuration (same pointer as used by the session manager).
func (m *Manager) Cfg() *config.Config {
	return m.activeCfg()
}

// activeCfg returns the current process configuration (never nil after NewManager).
func (m *Manager) activeCfg() *config.Config {
	return m.cfgAt.Load()
}

// mcpReloadTimeout bounds the MCP handshakes triggered by a settings save so a
// hung server cannot block the request that replaced the configuration. The
// stdio subprocess itself outlives this context (see newStdioTransport).
const mcpReloadTimeout = 30 * time.Second

// ReplaceConfig swaps the live configuration, rebuilds the skills loader, and
// applies configured MCP server changes to sessions that are already active.
//
// Only the config-declared servers are compared: the dialer also merges
// <home>/mcp.json and <cwd>/.foxxycode/mcp.json, and reaching those from here
// would mean file I/O on the request that saved the settings.
// SetConfigAdjuster installs the function that re-applies the process's own
// decisions to a configuration before ReplaceConfigChecked publishes it. A nil
// adjuster publishes configurations as given.
func (m *Manager) SetConfigAdjuster(fn func(*config.Config) error) {
	m.cfgReplaceMu.Lock()
	defer m.cfgReplaceMu.Unlock()
	m.configAdjust = fn
}

// ReplaceConfigChecked is ReplaceConfig for a configuration that came from
// outside the process (a settings save, config_commit, a skill change). It
// applies the adjuster first, so the decisions the operator made on the command
// line survive the save, and returns the adjuster's error without publishing
// anything when the adjusted document is not valid.
func (m *Manager) ReplaceConfigChecked(next *config.Config) error {
	if next == nil {
		return nil
	}
	m.cfgReplaceMu.Lock()
	adjust := m.configAdjust
	m.cfgReplaceMu.Unlock()
	if adjust != nil {
		if err := adjust(next); err != nil {
			return err
		}
	}
	m.ReplaceConfig(next)
	return nil
}

func (m *Manager) ReplaceConfig(next *config.Config) {
	if next == nil {
		return
	}
	previous, previousTrust := m.storeConfig(next)
	if previous != nil && !mcpTrustChanged(next, previousTrust) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), mcpReloadTimeout)
	defer cancel()
	m.reloadConfiguredMCPServers(ctx)
}

// toolsetsMoved reports whether a new configuration changes what a session's
// settings snapshot says of its toolset: the presets by name, or the one a
// model names.
func toolsetsMoved(previous, next *config.Config) bool {
	if previous.Agent.Model != next.Agent.Model || len(previous.Toolsets) != len(next.Toolsets) {
		return true
	}
	// The selector lists even empty presets, but a model inheriting an
	// empty preset shows default until the preset restricts tools again.
	for i := range previous.Toolsets {
		before, after := &previous.Toolsets[i], &next.Toolsets[i]
		if before.Name != after.Name || before.Restricts() != after.Restricts() {
			return true
		}
	}
	// Order matters: normalizeModelID falls back to the first model
	// when the session's saved choice is no longer configured.
	if len(previous.Models) != len(next.Models) {
		return true
	}
	for i, before := range previous.Models {
		after := next.Models[i]
		if before.Model != after.Model || before.Toolset != after.Toolset {
			return true
		}
	}
	return false
}

// republishSessionSettings publishes the settings snapshot of every live
// session that is not a subagent's run again, with the ACP config options an
// editor shows, so a surface showing one - a browser tab, a console, an
// editor - offers the toolsets a configuration reload brought, or stops
// offering the ones it took away, without waiting for the next change of the
// session.
func (m *Manager) republishSessionSettings() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.sessions))
	states := make([]*State, 0, len(m.sessions))
	for id, st := range m.sessions {
		if st == nil || st.IsSubagentRun() {
			continue
		}
		ids = append(ids, id)
		states = append(states, st)
	}
	m.mu.RUnlock()
	for i, st := range states {
		m.PublishSessionSettings(ids[i], st, "", "config")
		m.sendConfigOptionUpdate(ids[i], st)
	}
}

// mcpTrustChanged reports whether a new configuration changes which
// configured MCP servers the live sessions may run. config.yaml declares no
// server (they live in <home>/mcp.json and the project's .foxxycode/mcp.json,
// see ReloadMCPDeclarations), so what it can change is the trust policy that
// decides whether project servers run at all: previousTrust is the policy
// the sessions were reconciled under. A policy moved to deny must take the
// project servers away from the sessions holding them, not only from new
// ones.
func mcpTrustChanged(next *config.Config, previousTrust string) bool {
	return previousTrust != next.MCP.ResolvedProjectTrust()
}

// ReloadMCPDeclarations brings the live sessions in line with
// <home>/mcp.json after it changed on disk: an editor, another process, a
// file dropped in by a deployment. Only the servers whose declaration or
// switch moved are reconciled, each as RefreshMCPServer does it, so a
// stateful neighbour keeps its process; a server that left the file is
// closed in every session that ran it. A per-tool switch needs nothing here,
// since every turn rebuilds its tool filter from the file. The management
// surfaces reconcile the server they changed themselves, and a reload that
// follows their write finds the session already in line.
func (m *Manager) ReloadMCPDeclarations(ctx context.Context) {
	next, err := readGlobalMCPDeclarations(m.activeCfg())
	if err != nil {
		// A file caught mid-write or saved with a typo says nothing about
		// which servers should stop: the running ones stay, and the snapshot
		// with them, until it reads again.
		m.log.Warn("global MCP servers file changed but does not read; the running servers stay",
			"path", config.GlobalMCPJSONPath(m.activeCfg().Paths.Home), "error", err)
		return
	}
	m.mcpDeclMu.Lock()
	previous := m.mcpDecls
	m.mcpDecls = next
	m.mcpDeclMu.Unlock()
	changed := changedMCPDeclarations(previous, next)
	if len(changed) == 0 {
		return
	}
	m.log.Info("global MCP servers changed on disk, reconciling the sessions",
		"path", config.GlobalMCPJSONPath(m.activeCfg().Paths.Home), "servers", changed)
	for _, name := range changed {
		m.RefreshMCPServer(ctx, name)
	}
}

// globalMCPDeclarations is what <home>/mcp.json declares, by server name:
// the digest of the declaration and its server switch. Per-tool switches
// are left out; they apply on the next turn without reconnecting anything.
// A file that does not read declares nothing here, as at session start.
func globalMCPDeclarations(cfg *config.Config, log *slog.Logger) map[string]string {
	out, err := readGlobalMCPDeclarations(cfg)
	if err != nil {
		if log != nil {
			log.Warn("failed to load mcp.json", "path", config.GlobalMCPJSONPath(cfg.Paths.Home), "error", err)
		}
		return map[string]string{}
	}
	return out
}

// readGlobalMCPDeclarations is globalMCPDeclarations with a file that does
// not read reported: a missing file declares no server, a broken one is an
// error, never "no servers".
func readGlobalMCPDeclarations(cfg *config.Config) (map[string]string, error) {
	out := map[string]string{}
	if cfg == nil {
		return out, nil
	}
	servers, err := config.LoadMCPJSONServers(config.GlobalMCPJSONPath(cfg.Paths.Home))
	if err != nil {
		return nil, err
	}
	for _, srv := range servers {
		out[srv.Name] = fmt.Sprintf("%s disabled=%t", mcp.Fingerprint(srv), srv.Disabled)
	}
	return out, nil
}

// changedMCPDeclarations lists, sorted, the names whose declaration differs
// between two snapshots, a name present in only one of them included.
func changedMCPDeclarations(previous, next map[string]string) []string {
	var out []string
	for name, decl := range next {
		if previous[name] != decl {
			out = append(out, name)
		}
	}
	for name := range previous {
		if _, ok := next[name]; !ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// mcpRefreshTimeout bounds RefreshMCPServer: the dials of the one server in
// every live session share it, as the sessions of a settings save share
// mcpReloadTimeout. A variable so a test can shorten it.
var mcpRefreshTimeout = mcpReloadTimeout

// RefreshMCPServer brings every live session in line with one configured
// server after its switch, its trust or its declaration changed. A session
// that should run the server and does not dials it, a session that runs it
// and should not closes it, a session that runs an older declaration of it
// starts it again, and every other server keeps its process: a stateful
// neighbour (a browser-automation server with its pages open) is not
// restarted by another server's switch. Each session decides for its own
// workspace, and the sessions are reconciled side by side under one deadline.
// A session with a turn in flight keeps the tool list that turn handed the
// model; the server is parked on it, closed when the turn releases its lock
// and dialed when its next turn starts, as is a server whose dial the
// deadline cut short.
func (m *Manager) RefreshMCPServer(ctx context.Context, name string) {
	m.refreshMCPServer(ctx, name, "", "")
}

// RefreshMCPServerInWorkspace reconciles a changed project declaration only
// with sessions in that workspace. Global declarations still reconcile every
// session because a project shadow may reveal a changed global server.
func (m *Manager) RefreshMCPServerInWorkspace(ctx context.Context, name, origin, cwd string) {
	m.refreshMCPServer(ctx, name, origin, cwd)
}

func (m *Manager) refreshMCPServer(ctx context.Context, name, origin, cwd string) {
	ctx, cancel := context.WithTimeout(ctx, mcpRefreshTimeout)
	defer cancel()
	// The change is on disk already (a switch, an edit of <home>/mcp.json):
	// the kept global servers follow it before the sessions do, so a
	// session that dials the server now joins the one the pool starts.
	m.syncGlobalMCPServers()
	m.mu.RLock()
	states := make([]*State, 0, len(m.sessions))
	for _, st := range m.sessions {
		if origin == mcp.OriginProject && CanonicalWorkspacePath(st.GetCWD()) != CanonicalWorkspacePath(cwd) {
			continue
		}
		states = append(states, st)
	}
	m.mu.RUnlock()
	var wg sync.WaitGroup
	for _, st := range states {
		st.markMCPServerPending(name)
		wg.Add(1)
		go func(st *State) {
			defer wg.Done()
			// The switch or the trust changed: the server gets a fresh dial,
			// whatever it did before. The record is cleared once a
			// background connect still running has settled, since that
			// connect may yet record the old declaration as not answering.
			if st.WaitMCPConnect(ctx) == nil {
				st.clearMCPNoAnswer(name)
			}
			m.reconcileParkedWhileIdle(ctx, st)
		}(st)
	}
	wg.Wait()
	// A server no session held any more, waiting out its idle timeout, is
	// asked about too: switched off or no longer approved, it stops now.
	m.mcpPool.Recheck()
}

// reconcileParkedWhileIdle reconciles what is parked on a session whose turn
// lock is free, and goes on while more is parked by the time it lets go: a
// second switch that found the lock held by this one parked its server and
// left, and in a session no turn runs in nobody else would pick it up. A
// session whose lock a turn holds is left to that turn (drainPendingMCPReload
// at its release, applyParkedMCPServers at the next one's start).
func (m *Manager) reconcileParkedWhileIdle(ctx context.Context, st *State) {
	for ctx.Err() == nil && st.hasPendingMCPServers() {
		// A background connect still running decides what the session runs:
		// reconciled before it settles, a switched-on server would be dialed
		// twice and a switched-off one installed by the dial after all.
		if err := st.WaitMCPConnect(ctx); err != nil {
			return
		}
		unlock, err := m.acquirePromptTurnLock(st.GetID(), st)
		if err != nil {
			return
		}
		func() {
			defer unlock()
			m.applyPendingMCPServers(ctx, st, true)
		}()
	}
}

// MCPServers lists the configured servers of a workspace for the /mcp
// controls of the console and the chat, through the same managed declarations
// and trust gate as the HTTP settings surface.
func (m *Manager) MCPServers(ctx context.Context, cwd string) ([]mcp.ServerStatus, error) {
	return mcp.ListStatus(ctx, m.activeCfg(), cwd, m.mcpPool, m.log)
}

// SetMCPEnabled flips a server's switch, or one tool's when tool is set, and
// brings live sessions in line. A tool switch reconnects nothing: every turn
// rebuilds its tool filter from the switches (MCPFilterFactory).
func (m *Manager) SetMCPEnabled(ctx context.Context, cwd, name, tool string, enabled bool) error {
	if err := mcp.SetStatus(m.activeCfg(), cwd, name, tool, enabled); err != nil {
		return err
	}
	if tool == "" {
		m.RefreshMCPServer(ctx, name)
	}
	return nil
}

// SetMCPTrust records or withdraws the workspace approval of a project
// server and brings live sessions in line: an approved server connects, one
// whose approval was withdrawn closes. fingerprint is the digest of the
// declaration the operator was shown; the approval is refused with
// mcp.ErrDeclarationChanged when the checkout rewrote the entry since.
func (m *Manager) SetMCPTrust(ctx context.Context, cwd, name, fingerprint string, trusted bool) error {
	gate := mcp.NewTrustGate(m.activeCfg())
	if !trusted {
		if _, err := gate.Revoke(cwd, name); err != nil {
			return err
		}
	} else {
		servers, err := mcp.ListManagedServers(m.activeCfg(), cwd)
		if err != nil {
			return err
		}
		found := false
		for _, srv := range servers {
			if srv.Config.Name == name {
				if err := gate.ApproveShown(cwd, srv, fingerprint); err != nil {
					return err
				}
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("MCP server %q not found", name)
		}
	}
	m.RefreshMCPServer(ctx, name)
	return nil
}

// storeConfig replaces the process configuration and the loader used by new
// sessions. It returns the previous configuration and the project trust
// policy the live sessions were reconciled under, so callers can decide
// whether active MCP clients need reconnecting.
func (m *Manager) storeConfig(next *config.Config) (*config.Config, string) {
	previous, previousTrust := m.swapConfig(next)
	// Both a process-wide replacement and a reload from one session
	// change the choices in every session. Notify outside cfgReplaceMu.
	if previous != nil && toolsetsMoved(previous, next) {
		m.republishSessionSettings()
	}
	return previous, previousTrust
}

func (m *Manager) swapConfig(next *config.Config) (*config.Config, string) {
	m.cfgReplaceMu.Lock()
	defer m.cfgReplaceMu.Unlock()
	previous := m.activeCfg()
	// The policy the live sessions were reconciled under is swapped in the
	// same order as the configurations themselves.
	previousTrust, _ := m.mcpTrust.Swap(next.MCP.ResolvedProjectTrust()).(string)
	m.skillsLoad = skills.NewLoader(next.Skills.SearchDirs())
	m.cfgAt.Store(next)
	// The global servers the pool keeps follow the configuration: a server
	// added or switched on starts, one removed, switched off or redeclared
	// is let go once no session holds it. A changed mcp.idle_timeout_seconds
	// applies to the servers that go unheld from now on.
	m.mcpPool.SetStopDelay(next.MCP.EffectiveIdleTimeout())
	m.syncGlobalMCPServers()
	m.mcpPool.Recheck()
	// The provider rows behind the usage cache may have changed with the
	// configuration: work in flight for the old rows is dropped, the
	// snapshots and their pacing stay, and the fingerprint tells a changed
	// credential apart on the next read.
	m.pauseProviderUsage()
	m.publishConfigReplaced(next)
	return previous, previousTrust
}

// ReloadConfigForSession reloads config.yaml and applies runtime-owned state to
// the current session. Configured MCP clients are replaced; ACP session MCP
// clients are preserved. Individual MCP start failures are returned as warnings.
//
// The project-trust gate is applied here exactly as it is on a fresh dial: a
// reload must never be a way to start a project-declared server the operator
// has not approved for this workspace.
func (m *Manager) ReloadConfigForSession(ctx context.Context, st *State) ([]string, error) {
	current := m.activeCfg()
	if current == nil {
		return nil, fmt.Errorf("active config is unavailable")
	}
	next, err := config.LoadWithPaths(current.Paths)
	if err != nil {
		return nil, err
	}
	m.cfgReplaceMu.Lock()
	adjust := m.configAdjust
	m.cfgReplaceMu.Unlock()
	if adjust != nil {
		if err := adjust(next); err != nil {
			return nil, err
		}
	}
	loader := skills.NewLoader(next.Skills.SearchDirs())
	var warnings []string
	var loadedSkills []*skills.Skill
	if st != nil {
		loadedSkills, err = loader.LoadAll(st.GetCWD(), next.Paths.Home, next.Skills.ManagedDir(next.Paths.Home))
		if err != nil {
			warnings = append(warnings, "load skills: "+err.Error())
			loadedSkills = st.GetSkills()
		}
	}

	var nextGlobal []*mcp.Client
	if st != nil {
		// A background connect still running for this session is superseded:
		// the servers it would install belong to the configuration being
		// replaced. A session whose servers wait for its first turn gets them
		// here, from the configuration being installed.
		m.supersedeBackgroundMCP(st)
		st.takeDeferredConfiguredMCP()
		st.resetMCPNoAnswer()
		results, held := m.dialConfigured(ctx, next, st.GetCWD())
		nextGlobal = connectedClients(results)
		warnings = append(warnings, dialWarnings(results, held)...)
		if ctx.Err() == nil {
			for _, r := range results {
				m.noteConfiguredDial(st, r.Target.Server.Config.Name, r.Err)
			}
		}
	}

	previous, previousTrust := m.storeConfig(next)
	if st != nil {
		st.ReplaceSkills(loadedSkills)
		st.ReplaceRulesCatalog(DiscoverRules(next, st.GetCWD()))
		m.installMCPFilter(st)
		if ctx.Err() == nil {
			st.replaceConfiguredMCPClients(nextGlobal)
		} else {
			for _, client := range nextGlobal {
				_ = client.Close()
			}
			st.markMCPReloadPending()
		}
		m.sendAvailableSlashCommands(st.GetID(), st)
	}
	if previous == nil || mcpTrustChanged(next, previousTrust) {
		reloadCtx, cancel := context.WithTimeout(context.Background(), mcpReloadTimeout)
		defer cancel()
		m.reloadConfiguredMCPServersExcept(reloadCtx, st)
	}
	return warnings, nil
}

func (m *Manager) loadSkills(cwd string, cfg *config.Config) ([]*skills.Skill, error) {
	return m.skillsLoad.LoadAll(cwd, cfg.Paths.Home, cfg.Skills.ManagedDir(cfg.Paths.Home))
}

// SetPreferredSessionID pins the identifier used for the next session/new invocation (typically from --session-id).
func (m *Manager) SetPreferredSessionID(id string) {
	m.preferredNewSessionID = strings.TrimSpace(id)
}

// SetNextSessionOrigin sets the origin the next session/new records when it
// creates a session: written before the first save of session.json, so no
// listing ever sees the bundle unmarked. A session/new that reopens a stored
// session spends it without applying it - continuing somebody's chat from a
// script does not relabel it.
func (m *Manager) SetNextSessionOrigin(origin string) {
	m.nextSessionOrigin = strings.TrimSpace(origin)
}

// SetServer injects the update sender (used when server and manager are constructed together).
func (m *Manager) SetServer(server acp.UpdateSender) {
	m.serverMu.Lock()
	defer m.serverMu.Unlock()
	m.server = server
}

// currentSender returns the registered surface sender (mirrors
// remote.Handler.currentSender).
func (m *Manager) currentSender() acp.UpdateSender {
	m.serverMu.RLock()
	defer m.serverMu.RUnlock()
	return m.server
}

func (m *Manager) makePersist(st *State) func() {
	if st != nil {
		st.setSessionDir(m.store, st.SessionDir)
	}
	return func() {
		if m.store == nil || st == nil || strings.TrimSpace(st.GetPersistedSessionDir()) == "" {
			return
		}
		if st.writerRetired() {
			return
		}
		if err := m.store.Save(st); err != nil {
			m.log.Warn("persist session", "id", st.ID, "error", err)
		}
	}
}

func (m *Manager) sessionResultModes(st *State) *acp.ModeState {
	return &acp.ModeState{
		CurrentModeID: string(st.Mode),
		AvailableModes: []acp.SessionMode{
			{ID: "agent", Name: "Agent", Description: "Execute tasks with full tool access"},
			{ID: "plan", Name: "Plan", Description: "Plan and design without code execution"},
			{ID: "docs", Name: "Docs", Description: "Generate and update project documentation"},
			{ID: "ask", Name: "Ask", Description: "Answer questions with read-only research tools"},
			{ID: "debug", Name: "Debug", Description: "Diagnose issues systematically before fixing them"},
		},
	}
}

// ---- acp.Handler implementation ----

func (m *Manager) HandleInitialize(_ context.Context, params acp.InitializeParams) (*acp.InitializeResult, error) {
	m.log.Info("initialize", "client", params.ClientInfo, "protocolVersion", params.ProtocolVersion, "agentVersion", version.Get())

	caps := acp.AgentCapabilities{
		LoadSession: m.store != nil,
		PromptCapabilities: &acp.PromptCapabilities{
			EmbeddedContext: true,
		},
		MCPCapabilities: &acp.MCPCapabilities{
			HTTP: true,
			SSE:  true,
		},
	}
	if m.store != nil {
		caps.SessionCapabilities = &acp.SessionCaps{}
	}

	return &acp.InitializeResult{
		ProtocolVersion:   acp.ProtocolVersion,
		AgentCapabilities: caps,
		AgentInfo: acp.ImplementationInfo{
			Name:    acp.AgentName,
			Title:   acp.AgentTitle,
			Version: version.Get(),
		},
		AuthMethods: []string{},
	}, nil
}

func (m *Manager) HandleSessionNew(ctx context.Context, params acp.SessionNewParams) (*acp.SessionNewResult, error) {
	preferredConsumed := ""
	if strings.TrimSpace(m.preferredNewSessionID) != "" {
		preferredConsumed = strings.TrimSpace(m.preferredNewSessionID)
		m.preferredNewSessionID = ""
	}
	origin := m.nextSessionOrigin
	m.nextSessionOrigin = ""
	return m.newSession(ctx, params, preferredConsumed, origin)
}

// newSession creates a session under preferredConsumed (a fresh id when it is
// empty), or reopens the stored bundle of that id, and records origin on a
// session it creates. EnsureHTTPSessionAs calls it with explicit values rather
// than through the one-shot fields, which concurrent requests would share.
func (m *Manager) newSession(ctx context.Context, params acp.SessionNewParams, preferredConsumed, origin string) (result *acp.SessionNewResult, retErr error) {
	var id string
	if preferredConsumed != "" {
		if err := ValidateFolderSessionID(preferredConsumed); err != nil {
			return nil, fmt.Errorf("session/new: %w", err)
		}
		id = preferredConsumed
	} else {
		var err error
		if id, err = NewSessionID(); err != nil {
			return nil, fmt.Errorf("session/new: %w", err)
		}
	}

	if m.getSession(id) != nil {
		return nil, fmt.Errorf("session/new: session id already active: %s", id)
	}

	// CLI --session-id with an existing snapshot is treated as reopening disk state.
	// The lookup walks the sessions root for a nested bundle without the rate
	// limit SessionPath applies: another backend on the same home may have
	// spawned this child a moment ago, and answering "not stored" here would
	// put a fresh, writable session over its bundle instead of reopening the
	// read-only transcript.
	reopenPersisted := func() (bool, *acp.SessionNewResult, error) {
		if m.store == nil || preferredConsumed == "" {
			return false, nil, nil
		}
		if m.store.SessionInitializationInProgress(id) {
			return false, nil, nil
		}
		if _, err := m.store.readSnapshotAt(m.store.sessionPath(id, true), id); err != nil {
			return false, nil, nil
		}
		// The replay is parked, not written: the client learns this id from
		// the response it has not received yet. Over HTTP the same branch is
		// reachable through manager_load_flight.go, where no ACP dispatch will
		// ever call HandleSessionReady - which is why loadOrCreateSession
		// drains it itself rather than leaving a whole transcript closed over.
		loadResult, err := m.loadSessionFromDisk(ctx, acp.SessionLoadParams{
			SessionID:  id,
			CWD:        params.CWD,
			MCPServers: params.MCPServers,
		}, true)
		if err != nil {
			return false, nil, fmt.Errorf("session/new: reopen persisted session %s: %w", id, err)
		}
		_ = loadResult
		st := m.getSession(id)
		return true, &acp.SessionNewResult{
			SessionID:     id,
			ConfigOptions: BuildACPConfigOptions(m.activeCfg(), st),
			Modes:         m.sessionResultModes(st),
		}, nil
	}
	deferBundle := m.store != nil && m.deferNewBundle.Load()
	if m.store == nil || deferBundle {
		if deferBundle && m.store.SessionInitializationInProgress(id) {
			unlock, err := m.store.lockSessionCreation(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("session/new: deferred creation lock: %w", err)
			}
			defer unlock()
		}
		if ok, result, err := reopenPersisted(); ok || err != nil {
			return result, err
		}
	}

	cwd, err := EffectiveSessionCWD(params.CWD, m.defaultCWD)
	if err != nil {
		return nil, fmt.Errorf("session/new: %w", err)
	}

	// A console's session is written with its first prompt (issue #357): one
	// started and closed without a prompt leaves nothing on disk. Until then
	// it runs as a session without a store, which every path already knows.
	var sessionDir string
	createdBundle := false
	initialSaveSucceeded := false
	var creationUnlock func()
	if m.store != nil && !deferBundle {
		_, statErr := os.Stat(m.store.SessionPath(id))
		createdBundle = os.IsNotExist(statErr) || m.store.SessionInitializationInProgress(id)
		if hook := m.testHooks.beforeSessionCreationLock; hook != nil {
			hook(id)
		}
		creationUnlock, err = m.store.lockSessionCreation(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("session/new: creation lock: %w", err)
		}
		defer func() {
			if creationUnlock != nil {
				creationUnlock()
			}
		}()
		// Another process may have finished the same explicit id while this call
		// waited for admission. Reopen its completed bundle instead of saving a
		// second fresh state over it.
		if ok, result, reopenErr := reopenPersisted(); ok || reopenErr != nil {
			creationUnlock()
			creationUnlock = nil
			return result, reopenErr
		}
		sessionDir = m.store.SessionPath(id)
		if createdBundle {
			defer func() {
				if !initialSaveSucceeded {
					_ = os.RemoveAll(sessionDir)
					m.store.ForgetChildDir(id)
				}
			}()
		}
		if err := m.store.markSessionInitializing(id); err != nil {
			return nil, fmt.Errorf("session/new: initialization marker: %w", err)
		}
		sessionDir, err = m.store.EnsureLayout(id)
		if err != nil {
			return nil, fmt.Errorf("session/new: layout: %w", err)
		}
	}

	state, err := m.buildFreshState(ctx, id, cwd, sessionDir, params.MCPServers)
	if err != nil {
		return nil, err
	}
	// Before anything can persist the bundle: the SessionStart hooks below
	// and the initial save both write session.json.
	state.SetOriginWithoutPersist(origin)
	if deferBundle {
		state.bundleDeferred.Store(true)
	}

	if m.store != nil && !deferBundle {
		init := &sessionInitialization{done: make(chan struct{}), st: state}
		m.initializing.Store(id, init)
		defer func() {
			init.err = retErr
			m.initializing.Delete(id)
			close(init.done)
		}()
		ctx = context.WithValue(ctx, sessionInitializationContextKey{}, id)
	}

	m.attachGoalNotifier(state)
	publish := func() {
		m.lockAfterSessionClose(id, &m.mu)
		prev := m.sessions[id]
		m.sessions[id] = state
		m.mu.Unlock()
		if prev != nil {
			prev.CloseAll()
		}
	}
	if m.store == nil || deferBundle {
		publish()
	}

	m.runSessionStartHooks(ctx, state, hookSourceStartup)

	if m.store != nil && !deferBundle {
		if hook := m.testHooks.beforeInitialSessionSave; hook != nil {
			hook(id)
		}
		if err := m.store.Save(state); err != nil {
			state.CloseAll()
			return nil, fmt.Errorf("session/new: initial save: %w", err)
		}
		if err := m.store.clearSessionInitializing(id); err != nil {
			state.CloseAll()
			return nil, fmt.Errorf("session/new: clear initialization marker: %w", err)
		}
		initialSaveSucceeded = true
		// Other callers see the session only once its real metadata and
		// transcript are durable. Startup hooks use the initialization context.
		publish()
	}

	m.log.Info("session created", "id", id, "cwd", cwd, "mode", state.Mode)

	return &acp.SessionNewResult{
		SessionID:     id,
		ConfigOptions: BuildACPConfigOptions(m.activeCfg(), state),
		Modes:         m.sessionResultModes(state),
	}, nil
}

// DefaultPermissionMode is the permission mode a new session starts in: the
// one the operator chose last on any surface (config.ReadDefaultPermissionMode,
// <home>/permission-mode.json), else the fallback of a Config built in code,
// else ask. A session copies it when it is created and keeps its own (#512).
func (m *Manager) DefaultPermissionMode() string {
	cfg := m.activeCfg()
	if cfg == nil {
		return config.PermModeAsk
	}
	if mode := config.ReadDefaultPermissionMode(cfg.Paths.Home); mode != "" {
		return mode
	}
	return cfg.Tools.ResolvedPermMode()
}

// rememberPermissionMode records a session switched to mode as the operator's
// latest choice, the default of the sessions created after it. Without an
// agent home (a manager over a Config built in code) nothing is written.
func (m *Manager) rememberPermissionMode(mode string) {
	cfg := m.activeCfg()
	if cfg == nil || strings.TrimSpace(cfg.Paths.Home) == "" {
		return
	}
	if err := config.WriteDefaultPermissionMode(cfg.Paths.Home, mode); err != nil {
		m.log.Warn("could not record the permission mode new sessions start in", "mode", mode, "error", err)
	}
}

func (m *Manager) buildFreshState(ctx context.Context, id, cwd, sessionDir string, mcpServers []acp.MCPServer) (*State, error) {
	active := m.activeCfg()
	loadedSkills, err := m.loadSkills(cwd, active)
	if err != nil {
		m.log.Warn("failed to load skills", "error", err)
	}

	state := &State{
		ID:   id,
		CWD:  cwd,
		Mode: ModeAgent,
		// The session starts in the mode chosen last and keeps it in its
		// own metadata until it is switched (#512).
		PermissionMode: m.DefaultPermissionMode(),
		Skills:         loadedSkills,
		SessionDir:     sessionDir,
		contextWindows: m,
	}
	state.ReplaceRulesCatalog(DiscoverRules(m.activeCfg(), cwd))

	state.SetPersistHook(m.makePersist(state))

	m.connectNewSessionMCPServers(ctx, state)
	m.connectSessionMCPServers(ctx, state, acpMCPServersToConfig(mcpServers))

	return state, nil
}

// acpMCPServersToConfig converts the servers an ACP client sent with its
// request into configuration entries, keeping the client's order.
func acpMCPServersToConfig(servers []acp.MCPServer) []config.MCPServerConfig {
	if len(servers) == 0 {
		return nil
	}
	out := make([]config.MCPServerConfig, 0, len(servers))
	for _, srv := range servers {
		out = append(out, acpMCPServerToConfig(srv))
	}
	return out
}

// loadSessionFromDisk restores a persisted bundle. deferPublish parks the
// replayed transcript (and the plan and context usage that go with it) on the
// state instead of writing it immediately: session/new reopening a bundle must
// not emit updates for a session id the client only learns from the response it
// has not received yet. HandleSessionReady publishes them afterwards.
func (m *Manager) loadSessionFromDisk(ctx context.Context, params acp.SessionLoadParams, deferPublish bool) (*acp.SessionLoadResult, error) {
	if m.store == nil {
		return nil, fmt.Errorf("session/load: persistence is disabled")
	}
	if err := ValidateFolderSessionID(params.SessionID); err != nil {
		return nil, fmt.Errorf("session/load: %w", err)
	}

	// A live session is already loaded. Rebuilding a second State for it puts
	// two writers on one bundle: the replacement's snapshot was read before
	// the running turn's messages landed, so its saves overwrite the history
	// the live state is still producing.
	if live := m.getSession(params.SessionID); live != nil {
		if err := m.replayConversation(params.SessionID, live.GetMessages(), live.GetPersistedSessionDir()); err != nil {
			m.log.Warn("replay conversation", "error", err)
		}
		return &acp.SessionLoadResult{
			Modes:         m.sessionResultModes(live),
			ConfigOptions: BuildACPConfigOptions(m.activeCfg(), live),
		}, nil
	}

	// Timed: a cold panel used to spend minutes here without any way to see it from the log.
	startedAt := time.Now()

	// Stat before the read (disk_refresh.go): a write racing it then reads as
	// a change at the next turn instead of being stamped as already seen.
	diskDir := m.store.SessionPath(params.SessionID)
	diskFile := statMessages(diskDir)
	metaFile, statErr := statDiskFile(filepath.Join(diskDir, sessionMetaFile))
	// A missing bundle has no writer to retire. Never retain a deletion flag
	// for a lookup miss. Other stat errors still go through the retrying read.
	if os.IsNotExist(statErr) {
		return nil, fmt.Errorf("session not found on disk: %s", params.SessionID)
	}
	// Pin the lifetime before reading. A deletion followed by reuse of the
	// same path must not give an old snapshot a fresh writer in makePersist.
	deleted := m.store.bundleDeletion(diskDir)
	if m.isDeleting(params.SessionID) {
		return nil, fmt.Errorf("%w: %s", ErrSessionDeleting, params.SessionID)
	}
	snap, err := m.store.readSnapshotAt(diskDir, params.SessionID)
	if err != nil {
		return nil, err
	}

	if hook := m.testHooks.afterSnapshotRead; hook != nil {
		hook()
	}

	fallback := snap.Meta.CWD
	if strings.TrimSpace(fallback) == "" {
		fallback = m.defaultCWD
	}

	cwd, err := EffectiveSessionCWD(params.CWD, fallback)
	if err != nil {
		return nil, fmt.Errorf("session/load cwd: %w", err)
	}
	persistedCWD := ""
	if strings.TrimSpace(params.CWD) == "" {
		if recovered, ok := RecoverManagedWorktreeCWD(cwd); ok {
			persistedCWD, cwd = cwd, recovered
		}
	}

	st := &State{
		ID:             params.SessionID,
		CWD:            cwd,
		SessionDir:     snap.Dir,
		bundleDeleted:  deleted,
		contextWindows: m,
	}
	if persistedCWD != "" {
		st.RestoreRecoveredCWD(cwd, persistedCWD)
	}

	mode := Mode(snap.Meta.Mode)
	if !IsValidMode(string(mode)) {
		mode = ModeAgent
	}
	st.RestoreMetaWithoutPersist(mode, snap.Meta.SelectedModelID, snap.Meta.SelectedReasoning, snap.Meta.SelectedToolset, snap.Meta.AgentMemory)
	if snap.Meta.Goal != nil {
		st.RestoreGoalWithoutPersist(*snap.Meta.Goal)
	}
	jobSession := false
	if snap.Meta.IsSubagentRun() {
		// A restored child is a read-only transcript; the meta keeps the guard
		// and the parent link, the role and tool set are not needed any more.
		st.SetSubagentMeta(SubagentMeta{
			Name:            snap.Meta.SubagentName,
			ParentSessionID: snap.Meta.ParentSessionID,
			TaskID:          snap.Meta.SubagentTaskID,
			Depth:           snap.Meta.SubagentDepth,
			Scheduler:       schedulerRunMetaFromSnapshot(snap.Meta),
		})
	} else if snap.Meta.SchedulerRun {
		// The session of a scheduler job: the guard and the job name are all
		// it carries, and nothing below (skills, hooks, MCP) is for it, since
		// no turn ever runs on it.
		st.SetSchedulerJobWithoutPersist(snap.Meta.SchedulerJobID)
		st.SetSchedulerJobWorkspaceWithoutPersist(snap.Meta.SchedulerJobWorkspace)
		jobSession = true
	} else if kept, ok := m.keptProcessSettings(params.SessionID); ok {
		// A surface let go of this session earlier in this process: its
		// permission mode and its armed overrides come back with it.
		st.restoreProcessSettings(kept)
	} else {
		// A session opened in a new process: its permission mode is in its
		// metadata (#512); one saved before sessions kept it takes the
		// default now and keeps it from its next save. What was armed for
		// its next turns was not written and starts over.
		mode := snap.Meta.SessionPermissionMode
		if !config.IsPermissionMode(strings.ToLower(strings.TrimSpace(mode))) {
			mode = m.DefaultPermissionMode()
		}
		st.RestorePermissionModeWithoutPersist(mode)
	}
	restorePersistedFields(st, snap)
	st.RestoreActivityFromSnapshot(snap.Meta.ActivitySeq, snap.Meta.ReadActivitySeq, snap.Meta.LastErrorSeq)
	st.stampCurrentDisk(diskFile, metaFile)
	restoreContextBreakdown(st)

	st.SetPersistHook(m.makePersist(st))
	if !jobSession {
		active := m.activeCfg()
		loadedSkills, err := m.loadSkills(cwd, active)
		if err != nil {
			m.log.Warn("failed to load skills on session load", "error", err)
		}
		st.ReplaceSkills(loadedSkills)
		st.ReplaceRulesCatalog(DiscoverRules(m.activeCfg(), cwd))

		m.runSessionStartHooks(ctx, st, hookSourceResume)

		// A stored conversation is loaded to be read as often as to be
		// continued - its transcript, its activity, its stats - so its
		// configured MCP servers are not started here but before its first
		// turn (beginTurn). Starting them on every load left one process per
		// session anybody had looked at, for the life of the server. The
		// console, which only loads a session to continue it, starts them in
		// the background instead (deferConfiguredMCPServers).
		m.deferConfiguredMCPServers(st)
		m.connectSessionMCPServers(ctx, st, acpMCPServersToConfig(params.MCPServers))
	}

	if winner, ok := m.registerSession(params.SessionID, st); !ok {
		// A deletion or another load won the race. Cleanup must not persist
		// this copy over a newer owner of the bundle.
		st.supersede()
		st.CloseAll()
		if winner == nil {
			return nil, fmt.Errorf("%w: %s", ErrSessionGone, params.SessionID)
		}
		return &acp.SessionLoadResult{
			Modes:         m.sessionResultModes(winner),
			ConfigOptions: BuildACPConfigOptions(m.activeCfg(), winner),
		}, nil
	}

	publish := func() {
		m.sendContextUsageUpdate(params.SessionID, st)

		if err := m.replayConversation(params.SessionID, snap.Messages, snap.Dir); err != nil {
			m.log.Warn("replay conversation", "error", err)
		}

		if sender := m.currentSender(); len(st.GetPlan()) > 0 && sender != nil {
			_ = sender.SendSessionUpdate(params.SessionID, acp.PlanUpdate{
				SessionUpdate: acp.UpdateTypePlan,
				Entries:       st.GetPlan(),
			})
		}
	}
	if deferPublish {
		st.setPendingReadyNotify(publish)
	} else {
		publish()
	}

	m.log.Info("session loaded",
		"id", params.SessionID,
		"cwd", cwd,
		"messages", len(snap.Messages),
		"ms", time.Since(startedAt).Milliseconds(),
	)

	return &acp.SessionLoadResult{
		Modes:         m.sessionResultModes(st),
		ConfigOptions: BuildACPConfigOptions(m.activeCfg(), st),
	}, nil
}

// HandleSessionLoad is the unconditional reload entry (ACP session/load): it drops whatever
// state the id currently has and replays the bundle from disk. Anything that merely needs the
// session to be available - every per-session HTTP route - must go through
// LoadPersistedSession / EnsureHTTPSession instead, so a fan-out of readers cannot turn into
// a fan-out of reloads that close each other's state.
//
// The client named the session itself here, so the replayed history is written
// before the response, as ACP requires - nothing is deferred.
func (m *Manager) HandleSessionLoad(ctx context.Context, params acp.SessionLoadParams) (*acp.SessionLoadResult, error) {
	if m.store != nil && m.store.SessionInitializationInProgress(params.SessionID) {
		unlock, err := m.store.lockSessionCreation(ctx, params.SessionID)
		if err != nil {
			return nil, fmt.Errorf("session/load creation lock: %w", err)
		}
		defer unlock()
	}
	return m.loadSessionFromDisk(ctx, params, false)
}

// EnsureHTTPSession returns an in-memory session for an already-valid folder id:
// reuse active session, load from disk if a snapshot exists, or create an empty persisted bundle using the pinned id.
// Concurrent callers for the same id share one load (see manager_load_flight.go).
func (m *Manager) EnsureHTTPSession(ctx context.Context, sessionID string, defaultCWD string) (*State, error) {
	return m.ensureSessionSingleFlight(ctx, sessionID, defaultCWD, true, "")
}

// EnsureHTTPSessionAs is EnsureHTTPSession for a caller that says where a
// session it creates comes from: origin is recorded only when the bundle is
// created here, never on a session that is live or stored already.
func (m *Manager) EnsureHTTPSessionAs(ctx context.Context, sessionID, defaultCWD, origin string) (*State, error) {
	return m.ensureSessionSingleFlight(ctx, sessionID, defaultCWD, true, strings.TrimSpace(origin))
}

// ForgetLiveSession removes the live state and closes its browser and MCP clients.
// The next load of this id waits for cleanup and recovers its process-only settings
// unless the session is being deleted. Other sessions can continue during cleanup.
func (m *Manager) ForgetLiveSession(sessionID string) {
	m.mu.Lock()
	st := m.sessions[sessionID]
	m.keepProcessSettings(sessionID, st)
	if st == nil {
		done := m.closingSessions[sessionID]
		m.mu.Unlock()
		if done != nil {
			<-done
		}
		return
	}
	// A detached title request can outlive the turn. Retire this writer
	// before draining saves and removing the bundle. Merely closing a
	// session without deleting it still permits the title to arrive.
	if m.isDeleting(sessionID) {
		st.supersede()
	}
	done := make(chan struct{})
	if m.closingSessions == nil {
		m.closingSessions = make(map[string]chan struct{})
	}
	m.closingSessions[sessionID] = done
	delete(m.sessions, sessionID)
	m.mu.Unlock()

	st.CloseAll()
	if m.store != nil {
		m.store.ForgetPersistedMessages(st.GetPersistedSessionDir())
	}

	m.mu.Lock()
	delete(m.closingSessions, sessionID)
	close(done)
	m.mu.Unlock()
}

// keepProcessSettings sets aside the process-memory settings of an ordinary
// session a surface lets go of (st nil: not live, what was set aside stays). A
// child's settings were fixed at spawn and a job session runs nothing, so
// neither is kept; nor is anything for a session being deleted, whose id never
// comes back.
func (m *Manager) keepProcessSettings(sessionID string, st *State) {
	deleting := m.isDeleting(sessionID)
	if st == nil && !deleting {
		return
	}
	var p processSettings
	if st != nil && !deleting && st.Subagent() == nil && !st.IsSchedulerJob() {
		p = st.readProcessSettings()
	}
	m.keptMu.Lock()
	defer m.keptMu.Unlock()
	if p.empty() {
		delete(m.kept, sessionID)
		return
	}
	if m.kept == nil {
		m.kept = make(map[string]processSettings)
	}
	m.kept[sessionID] = p
}

// keptProcessSettings is what keepProcessSettings set aside for sessionID.
func (m *Manager) keptProcessSettings(sessionID string) (processSettings, bool) {
	m.keptMu.Lock()
	defer m.keptMu.Unlock()
	p, ok := m.kept[sessionID]
	return p, ok
}

// dropKeptProcessSettings forgets what was set aside for sessionID: the live
// state holds it again, or the session is gone.
func (m *Manager) dropKeptProcessSettings(sessionID string) {
	m.keptMu.Lock()
	defer m.keptMu.Unlock()
	delete(m.kept, sessionID)
}

// keepIfLetGo sets aside the process-memory settings of st when a surface let
// go of it while a change to it was being written: the change would otherwise
// live on a state no load returns to. A state loaded again meanwhile holds
// what was set aside before the change; that interleaving is left as it is.
func (m *Manager) keepIfLetGo(sessionID string, st *State) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, live := m.sessions[sessionID]; live {
		return
	}
	m.keepProcessSettings(sessionID, st)
}

// FileStore returns the persistence backend or nil when the manager runs without disk (tests only).
func (m *Manager) FileStore() *FileStore {
	return m.store
}

func (m *Manager) HandleSessionList(_ context.Context, params acp.SessionListParams) (*acp.SessionListResult, error) {
	if m.store == nil || m.store.Root == "" {
		return &acp.SessionListResult{Sessions: []acp.SessionListInfo{}}, nil
	}
	cwdFilter := ""
	if params.CWD != nil {
		cwdFilter = strings.TrimSpace(*params.CWD)
	}
	rows, err := m.store.ListSnapshots(cwdFilter, false)
	if err != nil {
		return nil, fmt.Errorf("session/list: %w", err)
	}

	out := make([]acp.SessionListInfo, 0, len(rows))
	for _, r := range rows {
		ent := acp.SessionListInfo{
			SessionID: r.SessionID,
			CWD:       r.CWD,
		}
		if strings.TrimSpace(r.Title) != "" {
			t := r.Title
			ent.Title = &t
		}
		if strings.TrimSpace(r.UpdatedAt) != "" {
			u := r.UpdatedAt
			ent.UpdatedAt = &u
		}
		out = append(out, ent)
	}

	return &acp.SessionListResult{Sessions: out}, nil
}

func (m *Manager) HandleSessionPrompt(ctx context.Context, params acp.SessionPromptParams) (*acp.SessionPromptResult, error) {
	return m.HandleSessionPromptWithSender(ctx, params, m.currentSender(), nil)
}

// TurnRestriction is what a surface takes away from one turn.
type TurnRestriction struct {
	// AllowedTools, when not nil, are the only tools the turn may call; any
	// other call - an MCP tool included - is refused with Note.
	AllowedTools []string
	// AskAlways makes every call that needs approval ask the surface, as in
	// the ask mode, even when the session runs under bypass or accept_edits,
	// and leaves the session's "always allow" grants aside.
	AskAlways bool
	// ConfineToWorkspace keeps the paths the turn reads - by a tool or by an
	// "@" mention - inside the session's working directory and out of the
	// agent's home, and resolves no "@" web page.
	ConfineToWorkspace bool
	// Note is what a refused tool call tells the model.
	Note string
}

// Allows reports whether r lets the turn call the tool named name.
func (r *TurnRestriction) Allows(name string) bool {
	if r == nil || r.AllowedTools == nil {
		return true
	}
	for _, a := range r.AllowedTools {
		if a == name {
			return true
		}
	}
	return false
}

// ErrModelRefusesFiles is returned when the model selected at turn
// admission no longer accepts attachments required by the client.
var ErrModelRefusesFiles = errors.New("the active model does not accept attachments")

// FileModelError identifies the model that refused the files, even after
// a temporary choice has expired and the session default is visible again.
type FileModelError struct{ Model string }

func (e *FileModelError) Error() string { return ErrModelRefusesFiles.Error() }
func (e *FileModelError) Unwrap() error { return ErrModelRefusesFiles }

// PromptRunOpts configures HandleSessionPromptWithSender for HTTP paths that acquire the
// turn lock themselves - streaming ones before committing SSE headers, non-streaming ones
// before opening a relay for watchers.
type PromptRunOpts struct {
	// RequirePictures guarantees the current prompt fits the model's
	// picture budget and rejects a switch to a text-only model.
	RequirePictures bool
	// PreparedPictures is set when delivery was checked before opening a stream.
	PreparedPictures *PreparedPictures
	// Upload holds originals staged by HTTP under the composer's turn lock.
	Upload *AssetUpload
	// HTTP profile selections and inline commands commit together against
	// the revision observed before staging the files.
	PictureSettings SettingsChange
	// SettingsRevision guards inline commands, including text-only prompts.
	SettingsRevision *uint64

	// SkipUsagePublish turns off the provider usage refresh a finished turn
	// normally triggers (provider_usage.go). Surfaces that cannot show the
	// numbers set it: foxxycode -p, the messenger gateway, the background wake.
	SkipUsagePublish bool

	// SurfaceSystemPrompt is what the surface running this turn wants the model
	// to know about answering through it: a complete system prompt block,
	// heading included, appended after the template. A messenger gateway
	// describes the syntax its chat renders and the shape an answer should
	// take there; the next integration describes its own.
	//
	// It belongs to the turn, not to the session. Nothing of it is persisted,
	// so the transcript reads the same whoever was answering, and a turn from
	// another surface on the same session carries a different prefix - which
	// costs that turn its cached prefix, deliberately.
	SurfaceSystemPrompt string
	// Restriction narrows what this turn may do: a surface that knows who
	// wrote the message - a messenger bot and a user who is not its admin -
	// says which tools are refused and that everything needing approval is
	// asked about, whatever the session's permission mode. Turn-scoped, like
	// SurfaceSystemPrompt, and never persisted.
	Restriction *TurnRestriction
	// Lang is the language of the surface running this turn: the web UI's
	// locale, the terminal's, a messenger user's. The documentation the
	// turn's @foxxycode: mentions attach and the agent's documentation tools read
	// follows it (docs.KnownLang reads any spelling of a locale). Empty, or a
	// language the documentation is not written in, leaves the choice to the
	// language of the prompt; turn-scoped like SurfaceSystemPrompt.
	Lang string

	// IDESnapshotID binds one pre-send editor snapshot to this prompt. It is
	// turn-scoped and never persisted; background turns carry no ID and cannot
	// consume another submission's unsaved buffers.
	IDESnapshotID string

	// BackgroundWake says the prompt was not typed by anybody: finished
	// background tasks that finished with notification enabled started this
	// turn, and the prompt is the instruction that reports them. The turn's
	// first message is persisted with the marker, the agent tells the clients
	// before it (acp.BackgroundWakeUpdate), and the turn observers hear a
	// TurnPhaseWoken event once the turn holds the session.
	BackgroundWake *llm.BackgroundWake

	// SettingsTaken says the caller already took the settings commands off
	// the start of the prompt (TakeSettingsCommands) - the HTTP server does,
	// before it takes the turn lock - and TurnSettings are the turn-scoped
	// changes it found, applied once this turn is admitted.
	SettingsTaken bool
	TurnSettings  []SettingsChange

	// subagentTurn marks the one prompt a child session may run: its own task
	// turn, started by the subagent runtime. Every other prompt against a child
	// is refused with ErrSubagentReadOnly (see RunSubagentTurn).
	subagentTurn bool
	// goalKickoff marks the first turn of a session a goal chain opened
	// (goal_chain.go). The supervisor takes it once (takeGoalKickoff), since
	// the same options run the messages queued during that turn.
	goalKickoff *chainKickoff
	// SkipTurnLock when true means the caller already holds the composer turn lock (e.g. foxxycode http SSE).
	SkipTurnLock bool
	// DetachFromRequest when true runs the turn on a context.WithoutCancel copy of ctx, so a
	// client that drops the HTTP connection mid-turn does not kill it. A streaming composer
	// POST sets this because its readers may come and go; a non-streaming caller keeps
	// request-scoped cancellation, since hanging up is the only way it can stop a turn.
	DetachFromRequest bool
}

// chainKickoff is the first turn of a chained session: the marker its first
// message is stored with, and the goal it was built for.
type chainKickoff struct {
	marker *llm.GoalTurn
	goalID string
}

// takeGoalKickoff returns the chain's kickoff, once.
func (o *PromptRunOpts) takeGoalKickoff() *chainKickoff {
	if o == nil {
		return nil
	}
	k := o.goalKickoff
	o.goalKickoff = nil
	return k
}

// awaitMCPReady holds the turn until the session's configured MCP servers have connected,
// telling the client what it is waiting for.
//
// The fast path costs one mutex read: a session whose servers are already up (every turn after
// the first) sends nothing and returns immediately. Only a genuinely pending connect produces
// the "connecting" / "ready" pair, so the panel can say so instead of looking hung.
func (m *Manager) awaitMCPReady(ctx context.Context, sessionID string, state *State, sender acp.UpdateSender) {
	if state.MCPReady() {
		return
	}
	if sender != nil {
		_ = sender.SendSessionUpdate(sessionID, acp.MCPPhaseUpdate{
			SessionUpdate: acp.UpdateTypeMCPPhase,
			Phase:         acp.MCPPhaseConnecting,
		})
	}
	started := time.Now()
	err := state.WaitMCPReady(ctx)
	if sender != nil {
		_ = sender.SendSessionUpdate(sessionID, acp.MCPPhaseUpdate{
			SessionUpdate: acp.UpdateTypeMCPPhase,
			Phase:         acp.MCPPhaseReady,
		})
	}
	if err != nil {
		m.log.Warn("starting turn before MCP servers finished connecting",
			"session", sessionID, "waited_ms", time.Since(started).Milliseconds(), "error", err)
		return
	}
	m.log.Info("waited for MCP servers before starting turn",
		"session", sessionID, "waited_ms", time.Since(started).Milliseconds())
}

// turnAdmission carries what beginTurn needs to know about the caller.
type turnAdmission struct {
	// skipLock says the caller already holds the composer turn lock.
	skipLock bool
	// publishUsage says the turn's release refreshes the provider usage of the
	// session's model, provided the turn reached its runner (MarkTurnRan).
	publishUsage bool
	// sender is where this turn publishes its session updates. It is held on
	// the state for the life of the turn so a message queue change made from
	// outside the turn's goroutine reaches the clients watching it.
	sender acp.UpdateSender
	// noQueue admits work that is not a prompt (BeginSessionWork): the message
	// queue stays shut, so a follow-up written meanwhile is refused as busy
	// instead of being accepted by a turn that never reads it.
	noQueue bool
	// rewindUndo is set on the outer prompt so it can receive a targeted undo.
	rewindUndo bool
}

// admissionFor derives the admission of a prompt from its options: a
// subagent turn and an opted-out caller publish no usage.
func admissionFor(opts *PromptRunOpts) turnAdmission {
	adm := turnAdmission{publishUsage: true}
	if opts != nil {
		adm.skipLock = opts.SkipTurnLock
		adm.publishUsage = !opts.SkipUsagePublish && !opts.subagentTurn
	}
	return adm
}

// AcquireComposerTurnLock acquires the exclusive per-session turn lock used by agent turns.
func (m *Manager) AcquireComposerTurnLock(sessionID string, st *State) (unlock func(), err error) {
	return m.acquireTurnLockWithReloadDrain(context.Background(), sessionID, st, turnAdmissionMaxWait)
}

// WriteCrossProcessCancelRequest writes the on-disk cancel signal for a persisted session bundle.
func (m *Manager) WriteCrossProcessCancelRequest(sessionID string) error {
	fs := m.FileStore()
	if fs == nil || !fs.HasPersistedSnapshot(sessionID) {
		return nil
	}
	return WriteCancelRequest(fs.SessionPath(sessionID))
}

// beginTurn is the one admission path for anything that runs a turn on a
// session: it registers the turn, takes the turn lock unless the caller holds
// it, installs the turn's cancel on the state and decides admission against a
// concurrent deletion. It returns the context the turn runs on and the release
// that undoes all of it (cancel, unlock, unregister), in that order.
//
// Admission against deletion is decided twice. DeleteSessionTree marks the
// session and then cancels the installed turn; this turn installs its cancel
// and then rechecks the mark. Whichever order the two interleave in, either
// the delete sees this turn's cancel or this recheck sees the mark, so no turn
// runs on past the removal of its bundle.
func (m *Manager) beginTurn(ctx context.Context, sessionID string, state *State, adm turnAdmission) (context.Context, func(), error) {
	if hook := m.testHooks.beforeTurnAdmission; hook != nil {
		hook(sessionID)
	}
	if err := m.admissible(sessionID, state); err != nil {
		return nil, nil, err
	}
	// Before the lock, not after: a turn queued behind another one is already
	// active as far as a client watching the session is concerned.
	clearActive := m.markTurnActive(sessionID)
	// The turn's clock starts where the registry says the session became busy,
	// so the progress the loop reports and the turn_started event agree.
	turnStartedAt, _ := m.TurnStartedAt(sessionID)
	state.BeginTurnProgress(turnStartedAt)
	unlock := func() {}
	if !adm.skipLock {
		var err error
		unlock, err = m.acquireTurnLockWithReloadDrain(ctx, sessionID, state, turnAdmissionMaxWait)
		if err != nil {
			clearActive()
			if !m.SessionTurnActiveInProcess(sessionID) {
				state.EndTurnProgress(turnStartedAt)
			}
			return nil, nil, err
		}
	}
	// The ran marker lives on this admission's context, so a concurrent
	// admission that loses the lock cannot reset it. Cancellation is live
	// before the preparing update gives a surface a reason to use it.
	markedCtx, ran := withTurnRanMarker(ctx)
	turnCtx, cancel := context.WithCancel(markedCtx)
	state.SetCancel(cancel)
	sessionDir := strings.TrimSpace(state.GetPersistedSessionDir())
	if sessionDir != "" {
		_ = ClearCancelRequest(sessionDir)
		go m.runCrossProcessCancelPoll(turnCtx, state, sessionDir)
	}
	// From here the session is running a turn, so a follow-up written while it
	// works has somewhere to go (turn_queue.go), and the clients watching this
	// turn are told when it changes. The notifier is installed before the queue
	// opens, so every change of this turn's queue announces itself from one
	// place - whoever made it, including the turn's own drain. Work that is not
	// a prompt has no step to read a follow-up into and leaves the queue shut.
	if !adm.noQueue {
		state.SetTurnSender(adm.sender)
		state.SetQueueNotifier(func() { m.PublishMessageQueue(sessionID, state) })
		state.OpenMessageQueue()
		// The turn is taken: the surface hears so now, before the MCP servers
		// and the context window below, which can take seconds, and the loop's
		// own progress takes over from the same clock (issue #357).
		announceTurnPreparing(sessionID, adm.sender, turnStartedAt)
	}
	finishUndoWatch := func() {}
	if adm.rewindUndo {
		finishUndoWatch = watchRewindUndoCancel(turnCtx, state, cancel)
	}
	if !adm.noQueue {
		// A follow-up is typed by the operator, like the prompt it follows:
		// its references resolve with the operator's scope, bound to the turn.
		state.SetQueuedMentionResolver(func(blocks []acp.ContentBlock) []acp.ContentBlock {
			return m.ResolvePromptMentions(turnCtx, state, blocks, m.mentionScope(state, false, state.GetMode() == string(ModeAsk)))
		})
	}
	var finishOnce sync.Once
	finish := func() {
		finishOnce.Do(func() {
			cancel()
			finishUndoWatch()
			// Closed before anything else: the turn is over, so a follow-up
			// arriving now belongs to the next prompt, not to this one. A
			// cancelled or failed turn drops what it never got to read, which
			// is what Stop means, and says so rather than losing it quietly.
			// The close announces the empty queue through the notifier, which
			// is why both it and the sender are let go only afterwards.
			if !adm.noQueue {
				if left := state.CloseMessageQueue(); len(left) > 0 {
					m.log.Warn("message queue dropped with the turn",
						"session_id", sessionID, "messages", len(left))
				}
				state.SetQueueNotifier(nil)
				state.SetQueuedMentionResolver(nil)
				state.SetTurnSender(nil)
			}
			// The usage refresh is reserved before the turn is released: a
			// client that pulls the numbers on turn_ended joins that fetch
			// instead of reading the pre-turn snapshot.
			if adm.publishUsage && ran.Load() {
				m.publishProviderUsageAsync(sessionID, state)
			}
			unlock()
			clearActive()
			// Only the outer release ends the turn; an inner one (RunPlan)
			// leaves the session busy and the progress standing.
			if !m.SessionTurnActiveInProcess(sessionID) {
				state.EndTurnProgress(turnStartedAt)
			}
		})
	}
	// The MCP servers this turn needs are brought in now, under the turn lock
	// and before the model is handed its tools. Work that is not a prompt (a
	// compaction) calls no tool and starts nothing.
	if !adm.noQueue {
		m.bringInTurnMCPServers(turnCtx, state)
	}
	if hook := m.testHooks.beforeTurnAdmissionRecheck; hook != nil {
		hook(sessionID)
	}
	if err := m.admissible(sessionID, state); err != nil {
		finish()
		return nil, nil, err
	}
	// The window this turn's compaction trigger and usage_update measure
	// against: a model without max_context_tokens reads its provider's model
	// listing, fetched here the first time (bounded) so the first turn of a
	// session already measures what GET /v1/models reports to the web UI.
	if cfg := m.activeCfg(); cfg != nil {
		m.AwaitContextWindows(turnCtx, cfg, []string{state.EffectiveModelID(cfg)}, ContextWindowWait)
	}
	return turnCtx, finish, nil
}

// SetDeferNewSessionBundle leaves the bundle of every new session this manager
// opens from now on off the disk until its first prompt: settings, a mode, a
// hook's context stay in memory and are written with that prompt, and a
// session closed without one leaves no folder behind (issue #357). Only the
// console turns it on: its prompt takes the turn lock after the bundle is
// written, while the HTTP surface takes the lock before it reads the prompt.
func (m *Manager) SetDeferNewSessionBundle(on bool) {
	m.deferNewBundle.Store(on)
}

// writeDeferredBundle lays out and saves the bundle of a session whose bundle
// waited for its first prompt; it does nothing for any other session.
func (m *Manager) writeDeferredBundle(ctx context.Context, state *State) error {
	if m.store == nil || !state.bundleDeferred.Load() {
		return nil
	}
	id := state.GetID()
	unlock, err := m.store.lockSessionCreation(ctx, id)
	if err != nil {
		return fmt.Errorf("session creation lock: %w", err)
	}
	defer unlock()
	if !state.bundleDeferred.Load() {
		return nil
	}
	if m.store.HasPersistedSnapshot(id) && !m.store.SessionInitializationInProgress(id) {
		state.bundleDeferred.Store(false)
		return nil
	}
	dir := m.store.SessionPath(id)
	completed := false
	defer func() {
		if !completed {
			_ = os.RemoveAll(dir)
			m.store.ForgetChildDir(id)
		}
	}()
	if err := m.store.markSessionInitializing(id); err != nil {
		return fmt.Errorf("session initialization marker: %w", err)
	}
	dir, err = m.store.EnsureLayout(id)
	if err != nil {
		return fmt.Errorf("session layout: %w", err)
	}
	state.setSessionDir(m.store, dir)
	if err := m.store.Save(state); err != nil {
		state.setSessionDir(m.store, "")
		return fmt.Errorf("session save: %w", err)
	}
	if err := m.store.clearSessionInitializing(id); err != nil {
		state.setSessionDir(m.store, "")
		return fmt.Errorf("session clear initialization marker: %w", err)
	}
	completed = true
	// Only a written bundle ends the wait: a failed save is tried again by
	// the next prompt.
	state.bundleDeferred.Store(false)
	return nil
}

// announceTurnPreparing sends the first turn_progress of a turn admitted at
// startedAt: the preparing phase, no tokens yet.
func announceTurnPreparing(sessionID string, sender acp.UpdateSender, startedAt time.Time) {
	if sender == nil || startedAt.IsZero() {
		return
	}
	elapsed := time.Since(startedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	_ = sender.SendSessionUpdate(sessionID, acp.TurnProgressUpdate{
		SessionUpdate: acp.UpdateTypeTurnProgress,
		StartedAt:     startedAt.UTC().Format(time.RFC3339Nano),
		ElapsedMs:     elapsed.Milliseconds(),
		Phase:         acp.TurnPhasePreparing,
	})
}

// admissible decides, under the live-map lock, whether a turn may run on
// state: the state must still be the session's live entry (a caller that
// resolved it before a delete or a forget completed holds a stale one whose
// persist hook would recreate the bundle) and no deletion may be covering
// the session.
func (m *Manager) admissible(sessionID string, state *State) error {
	m.mu.RLock()
	live := m.sessions[sessionID] == state
	deleting := m.isDeleting(sessionID)
	m.mu.RUnlock()
	if !live {
		return fmt.Errorf("%w: %s", ErrSessionGone, sessionID)
	}
	if deleting {
		return fmt.Errorf("%w: %s", ErrSessionDeleting, sessionID)
	}
	return nil
}

func claimQueuedAttachment(out []acp.ContentBlock, claimed map[string]int, key string, block acp.ContentBlock) []acp.ContentBlock {
	if i, ok := claimed[key]; ok {
		if out[i].Resource != nil && out[i].Resource.InlineFailed && block.Resource != nil && !block.Resource.InlineFailed {
			out[i] = block
		}
		return out
	}
	claimed[key] = len(out)
	return append(out, block)
}

// BeginTurn admits a turn that a caller drives itself instead of going through
// BeginTurn admits a turn that a caller drives itself instead of going through
// HandleSessionPromptWithSender (the HTTP permission resume runs the ReAct
// loop directly). It applies the same rules: child sessions are read-only, a
// session being deleted refuses, the turn is registered, locked (unless
// opts.SkipTurnLock) and cancellable through State.Cancel. The caller runs on
// the returned context and calls finish when the turn is over.
func (m *Manager) BeginTurn(ctx context.Context, sessionID string, opts *PromptRunOpts) (context.Context, func(), error) {
	state := m.getSession(sessionID)
	if state == nil {
		return nil, nil, fmt.Errorf("session not found: %s", sessionID)
	}
	if err := readOnlyRefusal(state, sessionID); err != nil {
		return nil, nil, err
	}
	turnCtx, finish, err := m.beginTurn(ctx, sessionID, state, admissionFor(opts))
	if err != nil {
		return nil, nil, err
	}
	// The resume continues the turn that stopped on the prompt: it runs with
	// the settings that turn held and consumes nothing.
	state.ResumeTurnSettings()
	return turnCtx, func() {
		state.EndTurnSettings()
		finish()
	}, nil
}

// BeginSessionWork admits work that holds a session the way a turn does
// without being a prompt - a compaction asked for over REST. It takes the turn
// lock, installs the cancel a deletion uses and marks the session active, so
// every client watching the turn edges (GET /foxxycode/events) is told the work
// started and ended and reloads what it changed: an idle browser tab reads the
// smaller context stats instead of keeping the old ones. It opens no message
// queue; a follow-up written meanwhile is refused as busy, like a second turn.
// The caller runs on the returned context and calls finish when done.
func (m *Manager) BeginSessionWork(ctx context.Context, sessionID string) (context.Context, func(), error) {
	state := m.getSession(sessionID)
	if state == nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrSessionGone, sessionID)
	}
	if err := readOnlyRefusal(state, sessionID); err != nil {
		return nil, nil, err
	}
	return m.beginTurn(ctx, sessionID, state, turnAdmission{publishUsage: true, noQueue: true})
}

// Check required files before applying commands or writing assets. HTTP has
// already done this before applying metadata. The model is checked again
// under the turn lock in case another client has changed it in the meantime.
func (m *Manager) preparePromptPictures(state *State, params acp.SessionPromptParams, opts *PromptRunOpts, operatorTurn bool) (*PreparedPictures, error) {
	if opts == nil || len(params.ImageParts) == 0 {
		return nil, nil
	}
	if opts.PreparedPictures != nil || !opts.RequirePictures {
		return opts.PreparedPictures, nil
	}
	for _, file := range params.ImageParts {
		if err := ValidateInlineFile(file.DataURL); err != nil {
			return nil, err
		}
	}
	if operatorTurn {
		cfg := m.activeCfg()
		var text string
		if !opts.SettingsTaken {
			for _, block := range params.Prompt {
				if block.Type == acp.ContentTypeText {
					text = block.Text
					break
				}
			}
		}
		model := PromptModelID(state.SessionModelID(cfg), state.TurnOverrides(), text)
		if opts.SettingsTaken {
			for _, ch := range opts.TurnSettings {
				if ch.Model != nil {
					model = *ch.Model
				}
			}
		}
		if !cfg.ModelMultimodal(model) {
			return nil, &FileModelError{Model: model}
		}
	}
	return PreparePictures(inlineImageParts(params.ImageParts))
}

// HandleSessionPromptWithSender runs a prompt turn using sender for agent updates (e.g. SSE over HTTP).
func (m *Manager) HandleSessionPromptWithSender(ctx context.Context, params acp.SessionPromptParams, sender acp.UpdateSender, opts *PromptRunOpts) (*acp.SessionPromptResult, error) {
	started := time.Now()
	m.log.DebugContext(ctx, "session.prompt.start", "session", params.SessionID)
	defer func() {
		m.log.DebugContext(ctx, "session.prompt.end", "session", params.SessionID, "elapsed_ms", time.Since(started).Milliseconds())
	}()
	if sender == nil {
		sender = m.currentSender()
	}
	state := m.getSession(params.SessionID)
	if state == nil {
		return nil, fmt.Errorf("session not found: %s", params.SessionID)
	}
	if opts == nil || !opts.subagentTurn {
		if err := readOnlyRefusal(state, params.SessionID); err != nil {
			return nil, err
		}
	}
	// Stage timings for the turn. A panel that sits on "waiting for the model" cannot tell a
	// slow model from a turn stuck before the model was ever called; these numbers can.
	turnStart := time.Now()
	var lockWait, mcpWait time.Duration

	// The first turn of a session a goal chain opened (goal_chain.go): its
	// prompt is the supervisor's kickoff, which nobody typed.
	chainKickoff := opts != nil && opts.goalKickoff != nil
	// A turn an operator started: not a child's task, not a wake's report,
	// not a chain's kickoff. Only such a turn reads settings commands and
	// consumes the settings armed for the next turns (settings.go).
	operatorTurn := opts == nil || (!opts.subagentTurn && opts.BackgroundWake == nil && !chainKickoff)
	prepared, err := m.preparePromptPictures(state, params, opts, operatorTurn)
	if err != nil {
		return nil, err
	}
	var turnSettings []SettingsChange
	var revision *uint64
	if opts != nil && opts.SettingsRevision != nil {
		expected := *opts.SettingsRevision
		revision = &expected
	}
	takeCommands := operatorTurn && (opts == nil || !opts.SettingsTaken)
	if operatorTurn && opts != nil && opts.SettingsTaken {
		turnSettings = opts.TurnSettings
	}
	restricted := opts != nil && opts.Restriction != nil
	// Only text-only submissions can be handled without a turn. A
	// prompt with files takes its commands after the originals are safe.
	if takeCommands && len(params.ImageParts) == 0 {
		taken, err := m.takeSettingsCommands(params.SessionID, params.Prompt, "command", restricted, revision)
		if err != nil {
			return nil, err
		}
		if taken.Handled {
			AnnounceSettingsNotice(sender, params.SessionID, taken.Notice)
			return &acp.SessionPromptResult{StopReason: acp.StopReasonEndTurn, SettingsNotice: taken.Notice}, nil
		}
		params.Prompt, turnSettings = taken.Prompt, taken.TurnChanges
	}

	// The first prompt that is more than settings commands writes a deferred
	// bundle, before the turn takes its lock in the bundle's folder.
	if err := m.writeDeferredBundle(ctx, state); err != nil {
		return nil, err
	}

	turnBase := ctx
	if opts != nil && opts.DetachFromRequest {
		turnBase = context.WithoutCancel(ctx)
	}
	lockStart := time.Now()
	adm := admissionFor(opts)
	adm.sender = sender
	adm.rewindUndo = true
	turnCtx, finish, err := m.beginTurn(turnBase, params.SessionID, state, adm)
	lockWait = time.Since(lockStart)
	if err != nil {
		return nil, err
	}
	defer finish()

	var parts []llm.ImagePart
	var upload *AssetUpload
	if len(params.ImageParts) != 0 {
		if opts != nil && opts.SkipTurnLock {
			upload = opts.Upload
		}
		if upload == nil {
			upload, err = StageAssets(inlineImageParts(params.ImageParts), state.GetPersistedSessionDir())
			if err != nil {
				m.log.Warn("save uploaded files to assets", "error", err)
				return nil, ErrAttachmentSave
			}
			defer upload.Discard()
		}
		parts = upload.parts
		prepared.Apply(parts)
		if takeCommands {
			taken, change, err := splitPromptSettings(params.Prompt, "command", restricted, true)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrInvalidPictureSettings, err)
			}
			params.Prompt, turnSettings = taken.Prompt, taken.TurnChanges
			if !change.Empty() {
				turnSettings = append([]SettingsChange{change}, turnSettings...)
			}
		}
	}

	if operatorTurn {
		var active bool
		if len(parts) != 0 {
			if opts != nil && !opts.PictureSettings.Empty() {
				turnSettings = append([]SettingsChange{opts.PictureSettings}, turnSettings...)
			}
			active, err = m.admitPictureSettings(params.SessionID, state, turnSettings, opts, upload)
			if err != nil {
				return nil, err
			}
		} else {
			for _, ch := range turnSettings {
				if _, _, err := m.commitSessionSettings(params.SessionID, ch, revision); err != nil {
					return nil, err
				}
			}
			active = m.beginOperatorTurnSettings(params.SessionID, state)
		}
		if active {
			defer m.endTurnSettings(params.SessionID, state)
		} else {
			defer state.EndTurnSettings()
		}
	}

	// What the surface wants the model to know lasts exactly this turn: set
	// under the turn lock, cleared before it is released, never persisted.
	if opts != nil && strings.TrimSpace(opts.SurfaceSystemPrompt) != "" {
		state.SetSurfaceSystemPrompt(opts.SurfaceSystemPrompt)
		defer state.SetSurfaceSystemPrompt("")
	}
	if opts != nil && strings.TrimSpace(opts.IDESnapshotID) != "" {
		state.SetIDESnapshotID(opts.IDESnapshotID)
		defer state.SetIDESnapshotID("")
	}
	if opts != nil && opts.Restriction != nil {
		state.SetTurnRestriction(opts.Restriction)
		defer state.SetTurnRestriction(nil)
	}
	// The language of the turn: the surface's when it names a language the
	// documentation is written in, else the language the person wrote the
	// prompt in (its mentions aside), so every surface - ACP editors, API
	// clients, a subagent's task - gets the documentation it asks in.
	surfaceLang := ""
	if opts != nil {
		surfaceLang = opts.Lang
	}
	state.SetTurnLang(turnDocumentationLang(surfaceLang, params.Prompt))
	defer state.SetTurnLang("")
	// A turn no person started says so, the same way: held for this turn
	// only, taken by the agent for the first message, and announced to the
	// observers once the turn holds the session.
	if opts != nil && opts.BackgroundWake != nil {
		state.SetTurnWake(opts.BackgroundWake)
		defer state.SetTurnWake(nil)
		defer m.holdTurnWake(params.SessionID, opts.BackgroundWake)()
		m.publishWokenTurn(params.SessionID, opts.BackgroundWake)
	}

	sessionDir := strings.TrimSpace(state.GetPersistedSessionDir())

	// The only place that waits for the configured MCP servers. Sitting here rather than in the
	// HTTP handlers covers every surface at once — both HTTP turn routes, ACP session/prompt,
	// run-plan and the scheduler — and it runs after the SSE headers are flushed, so the panel
	// shows a live status instead of an ambiguous pending request. There is no deadline of our
	// own: mcp.Connect bounds each handshake, and turnCtx carries the user's Stop.
	mcpStart := time.Now()
	m.awaitMCPReady(turnCtx, params.SessionID, state, sender)
	mcpWait = time.Since(mcpStart)

	// One line per turn, always. Turns are rare enough that this cannot flood a log, and it is
	// the only place that can say whether a "stuck" turn was waiting on the session lock, on
	// MCP servers, or on the model itself.
	m.log.Info("turn starting",
		"session", params.SessionID,
		"lock_wait_ms", lockWait.Milliseconds(),
		"mcp_wait_ms", mcpWait.Milliseconds(),
		"before_model_ms", time.Since(turnStart).Milliseconds(),
	)
	defer func() {
		m.log.Info("turn finished",
			"session", params.SessionID,
			"total_ms", time.Since(turnStart).Milliseconds(),
		)
	}()

	// A child's own task turn carries text the parent model wrote, never a
	// plan the operator saved: the run-plan delegation and the @plans mention
	// hydration read the (empty) child bundle and would refuse or fail the
	// child's only legitimate turn, so the prompt goes to the runner verbatim.
	subagentTurn := opts != nil && opts.subagentTurn
	// Ask mode is read-only: a plan mention below stays material to read
	// (HydrateSessionPlanMentions inlines the document) instead of turning
	// into a run request, in an ask session and in an ask turn alike.
	askMode := state.EffectiveMode() == string(ModeAsk)
	sessionMode := state.GetMode()
	if upload != nil && upload.settings != nil {
		askMode = upload.settings.mode == string(ModeAsk)
		sessionMode = upload.settings.sessionMode
	}
	planMentionRuns := !askMode && sessionMode != string(ModeAsk)
	var goalCmd GoalCommand
	if operatorTurn {
		goalCmd = goalCommandOf(params.Prompt)
	}

	if len(parts) > 0 && opts != nil && opts.RequirePictures {
		cfg := m.activeCfg()
		model := state.EffectiveModelID(cfg)
		if upload.settings != nil {
			model = upload.settings.model
		}
		if !cfg.ModelMultimodal(model) {
			return nil, &FileModelError{Model: model}
		}
	}

	// A restricted turn (a messenger user who is not the bot's admin) does not
	// run a plan: running one switches the session's mode, which is the
	// admins' to change. Its text goes to the model as an ordinary prompt.
	if slug := RunPlanSlugFromPromptMeta(params.Meta); slug != "" && !subagentTurn && !restricted {
		return m.runPlanAdmitted(turnCtx, params.SessionID, slug, state, sender, upload)
	}

	cwdAbs, err := filepath.Abs(state.GetCWD())
	if err != nil {
		return nil, fmt.Errorf("session cwd: %w", err)
	}
	hydrated, err := hydrateClientResources(cwdAbs, params.Prompt)
	if err != nil {
		return nil, err
	}
	if sd := strings.TrimSpace(state.GetPersistedSessionDir()); sd != "" && !subagentTurn && !chainKickoff && planMentionRuns && !restricted && goalCmd.Kind == GoalCommandNone {
		if mentionSlug := ExtractRunPlanSlugFromPromptText(contentBlocksToPlainText(hydrated)); mentionSlug != "" {
			return m.runPlanAdmitted(turnCtx, params.SessionID, mentionSlug, state, sender, upload)
		}
	}
	// The "@" references of the prompt are resolved once, here, into
	// attachments of this message (mentions.go). A woken turn's prompt is
	// FoxxyCode's own report of finished tasks, and a chain's kickoff the
	// supervisor's text: neither is text anybody typed.
	if opts == nil || (opts.BackgroundWake == nil && !chainKickoff) {
		hydrated = m.ResolvePromptMentions(turnCtx, state, hydrated, m.mentionScope(state, subagentTurn, askMode))
	}

	var ranRunner bool
	outcome := ActivityOutcomeSuccess
	outcomeRecorded := false
	defer func() {
		if ranRunner && !outcomeRecorded {
			if turnCtx.Err() != nil && outcome == ActivityOutcomeSuccess {
				outcome = ActivityOutcomeCanceled
			}
			state.RecordActivityOutcome(outcome)
		}
	}()

	if err := m.commitUpload(state, upload, false); err != nil {
		return nil, err
	}
	ranRunner = true
	m.log.DebugContext(ctx, "session.prompt.prepared", "session", params.SessionID, "elapsed_ms", time.Since(started).Milliseconds())
	MarkTurnRan(turnCtx)
	// Publish only to the runner for this prompt, after preparation and
	// early command returns. runSupervisedTurn clears unused files.
	state.SetPendingImageParts(parts)
	run, err := m.runSupervisedTurn(turnCtx, state, hydrated, sender, opts, goalCmd, "")
	if err != nil {
		state.TakeTurnStopNotice()
		state.takeGoalCommandNotice()
		if errors.Is(err, context.Canceled) {
			outcome = ActivityOutcomeCanceled
		} else {
			outcome = ActivityOutcomeFailure
		}
		state.RecordActivityOutcome(outcome)
		outcomeRecorded = true
		if !errors.Is(err, context.Canceled) {
			state.AppendUILogError(CountUserTurns(state.GetMessages()), err.Error())
		}
		return nil, err
	}

	// A /goal command answers like a settings command: its notice is the
	// reply of a surface that shows no session update (the HTTP JSON answer).
	// Take it per run - the first turn here, then every drained batch - so a
	// later batch cannot answer with an earlier command's notice and an
	// erroring batch cannot leave one for the next prompt.
	goalNotice := state.takeGoalCommandNotice()
	interruption := run.interruption

	// The ReAct loop reads the queue between its own steps, which is where a
	// follow-up is meant to land. What it cannot catch is the last moment of
	// the turn: a message written while the answer was already being returned.
	// Rather than hand that one to a turn hours later, the same admitted turn
	// answers it - no second lock, no second admission, and the drain that
	// finds nothing closes the queue in the same step, so there is no window
	// where a message is accepted by a turn that is already over.
	//
	// An ordinary answer or an output cap can continue either queue mode:
	// unread steering is answered before any deferred prompt. Other endings
	// (Stop, the step cap, a refusal or an error) leave deferred work waiting.
	// The exception is a goal turn the supervisor cut while its check was
	// superseded: the reported GoalInterruption carries the queue decision,
	// and when it allows the queue, the deferred prompts run after it - the
	// reason it was cut rides in the interruption, not in the stop reason.
	// The run count is
	// bounded for the same reason the ReAct loop is: each continuation is a
	// fresh Agent.Run with its own budget, so without a cap one admission
	// could hold the session's turn lock indefinitely. Ordinary follow-ups are
	// bounded by maxQueuedFollowUpRuns for exactly that reason; a deferred
	// after_turn message is answered one at a time, so draining a full queue of
	// them is covered by its own bound (maxQueuedAfterTurnRuns) rather than by
	// raising the shared one.
	var followUps, afterTurns int
	// queuedAnswered says a drained run recorded its answer, which makes it -
	// not the cut turn before it - the last turn to answer.
	var queuedAnswered bool
	// fork(queue-output-limit): deliver unread steering before deferred prompts after an output cap.
	for run.allowsQueue() && turnCtx.Err() == nil {
		queued, more := state.takeQueuedMessagesOrClose(true)
		if !more {
			break
		}
		// The drain hands back either a batch of steer messages, answered
		// together in one run, or a single after_turn message, which gets a run
		// of its own. Each kind is charged to its own bound; a delivery over
		// its bound is put back before the queue closes, so the close - which
		// drops unread steer and retains after_turn - decides what becomes of
		// it, exactly as the bounds' comments promise.
		afterTurn := len(queued) > 0 && queued[0].Mode == QueueModeAfterTurn
		over := false
		if afterTurn {
			over = afterTurns >= maxQueuedAfterTurnRuns
			afterTurns++
		} else {
			over = followUps >= maxQueuedFollowUpRuns
			followUps++
		}
		if over {
			state.returnQueuedMessages(queued, len(queued))
			left := state.CloseMessageQueue()
			switch {
			case len(left) > 0:
				m.log.Warn("message queue follow-ups capped; unread steer messages dropped",
					"session_id", params.SessionID,
					"steer_runs", followUps, "after_turn_runs", afterTurns, "dropped", len(left))
			case len(state.QueuedMessages()) > 0:
				m.log.Warn("message queue follow-ups capped; after_turn messages wait for the next turn",
					"session_id", params.SessionID,
					"steer_runs", followUps, "after_turn_runs", afterTurns)
			}
			break
		}
		cfg := m.activeCfg()
		queuedUpload, droppedNote, saveErr := stageQueuedFiles(cfg, state.EffectiveModelID(cfg), sessionDir, queued...)
		if droppedNote != "" {
			m.log.Warn("queued images dropped for a model that takes none", "session_id", params.SessionID, "messages", len(queued))
		}
		if saveErr != nil {
			m.log.Warn("save queued files to assets", "error", saveErr)
			state.DeferUnreadMessages(queued)
			outcome = ActivityOutcomeFailure
			state.AppendUILogError(CountUserTurns(state.GetMessages()), ErrQueuedAttachmentSave.Error())
			return nil, ErrQueuedAttachmentSave
		}
		if queuedUpload != nil {
			state.SetPendingImageParts(queuedUpload.parts)
		}
		rev := state.MessagesRev()
		state.markNextPromptQueued(len(queued))
		// The capped answer and its notice are already in the transcript. A
		// queued answer has its own ending and must not return the old notice.
		state.TakeTurnStopNotice()
		prompt := QueuedPromptBlocks(queued)
		// A deferred prompt carries a language of its own, and it lasts that
		// run only: the turn's own language comes back for whatever the queue
		// delivers next, since a steer batch answers the turn it was written
		// for. The swap is the run's tool language; the mentions below resolve
		// each message under its own.
		previousLang := ""
		if afterTurn {
			previousLang = state.GetTurnLang()
			state.SetTurnLang(turnDocumentationLang(queued[0].Lang, prompt))
		}
		var queuedGoalCmd GoalCommand
		if len(queued) == 1 {
			queuedGoalCmd = goalCommandOf(prompt)
			queuedGoalCmd.queueMessageID = queued[0].ID
		}
		// Each message's references resolve under the language that message
		// carries, not under the answering run's, so a steer follow-up
		// attaches the same documentation however it was picked up. The batch
		// stays one prompt - the texts joined above, then each distinct
		// attachment in first-message order (mentions.go).
		var queuedAttachments []acp.ContentBlock
		claimed := map[string]int{}
		for _, q := range queued {
			one := []acp.ContentBlock{{Type: acp.ContentTypeText, Text: q.Text}}
			lang := turnDocumentationLang(q.Lang, one)
			for _, block := range state.ResolveQueuedMentionsInLang(q.Lang, one)[1:] {
				if block.Resource == nil {
					continue
				}
				key := block.Resource.URI
				if block.Resource.Mention != nil {
					key = block.Resource.Mention.Kind + "|" + key
					if block.Resource.Mention.Kind == mention.KindDoc {
						key += "|" + lang
					}
				}
				queuedAttachments = claimQueuedAttachment(queuedAttachments, claimed, key, block)
			}
		}
		prompt = append(prompt, queuedAttachments...)
		if droppedNote != "" {
			prompt = append(prompt, acp.ContentBlock{Type: acp.ContentTypeText, Text: droppedNote})
		}
		run, err = m.runSupervisedTurn(withPromptEcho(turnCtx, params.SessionID), state, prompt, sender, opts, queuedGoalCmd, run.deferredGoalID)
		if afterTurn {
			state.SetTurnLang(previousLang)
		}
		if run.interruption != nil {
			interruption = run.interruption
		}
		reserved := state.ClearNextPromptQueued()
		// The run ended before its prompt entered the conversation - a Stop that
		// landed first, a hook that refused the text - and the check is the
		// conversation rather than the context: a refusal returns without
		// cancelling anything, and its message is as unread as one a Stop took.
		unread := !run.handledGoal && state.MessagesRev() == rev
		if !unread {
			queuedUpload.commit()
			state.CommitQueuedMessages(reserved)
			queuedAnswered = true
		} else {
			state.SetPendingImageParts(nil)
			queuedUpload.Discard()
			// Nothing read the batch. An after_turn message waits again, as Stop
			// promises, and the images it was to carry are not left for the next
			// prompt. Unread steer messages were written for a turn that is now
			// over and go the way Stop drops them - said so, not silently.
			kept := keepAfterTurn(queued)
			state.returnQueuedMessages(kept, reserved)
			if dropped := len(queued) - len(kept); dropped > 0 {
				m.log.Warn("message queue follow-up ended before it was read; unread steer messages dropped",
					"session_id", params.SessionID, "dropped", dropped)
			}
		}
		if err != nil {
			state.TakeTurnStopNotice()
			state.takeGoalCommandNotice()
			if errors.Is(err, context.Canceled) {
				outcome = ActivityOutcomeCanceled
			} else {
				outcome = ActivityOutcomeFailure
			}
			state.RecordActivityOutcome(outcome)
			outcomeRecorded = true
			if !errors.Is(err, context.Canceled) {
				state.AppendUILogError(CountUserTurns(state.GetMessages()), err.Error())
			}
			return nil, err
		}
		if notice := state.takeGoalCommandNotice(); notice != "" {
			goalNotice = notice
		}
		if unread {
			// A run that recorded nothing answered nothing. Continuing would take
			// the very messages just put back and hand them to the same refusal.
			break
		}
	}

	res := &acp.SessionPromptResult{StopReason: acp.StopReason(run.stopReason), GoalInterruption: interruption}
	if goalNotice != "" {
		res.SettingsNotice = goalNotice
	}
	if turnCtx.Err() != nil && outcome == ActivityOutcomeSuccess {
		outcome = ActivityOutcomeCanceled
	}
	state.RecordActivityOutcome(outcome)
	outcomeRecorded = true
	// A turn that stopped before its answer - its step limit, the model's
	// output limit - says why (upstream 1.2.9, issue #255). The agent already
	// streamed the notice into the answer and stored it in the transcript
	// (fork(stop-notice-transcript)), so it is handed to the caller only, not
	// written to the UI log a second time.
	res.StopNotice = state.TakeTurnStopNotice()
	if res.StopNotice == "" && interruption != nil && (run.interruption != nil || !queuedAnswered) {
		// The interrupted turn is the last one to answer: say why in words, on
		// the channel a max_turns or max_tokens turn already uses (the gateways
		// relay it). That is so when the last run was itself interrupted, and
		// when a drained follow-up recorded no answer at all - a Stop that
		// landed first, a hook that refused the text. A follow-up that did
		// answer ends with its own notice, so an earlier interruption reaches
		// the operator through GoalInterruption, the transcript notice and the
		// HTTP/ACP metadata instead of being repeated on top of it.
		res.StopNotice = interruption.Reason
	}
	return res, nil
}

// maxQueuedFollowUpRuns bounds how many times one admitted turn is continued by
// batches of ordinary (steer) follow-ups that arrived in its final moments.
//
// Each continuation is a full Agent.Run with its own agent.max_turns budget, so
// an operator (or a script) writing one follow-up per boundary could otherwise
// hold the session's turn lock for as long as they keep typing. Past the cap
// the queue is closed and unread steer messages are dropped with a warning;
// after_turn messages remain waiting for the next ordinary turn.
const maxQueuedFollowUpRuns = 8

// maxQueuedAfterTurnRuns bounds how many after_turn deliveries one admitted
// turn answers. A deferred prompt is answered one at a time, so covering a full
// queue of them - MaxQueuedMessages - takes that many runs: this separate,
// larger bound is what makes that queue drainable without raising the shared
// follow-up bound above, which is the one that keeps a stream of ordinary
// follow-ups from holding the turn lock for a full queue of runs each. Past the
// cap the queue is closed the same way, and what is left waits for the next
// ordinary turn.
const maxQueuedAfterTurnRuns = MaxQueuedMessages

func (m *Manager) HandleSessionSetMode(ctx context.Context, params acp.SessionSetModeParams) error {
	mode := params.ModeID
	_, err := m.ApplySessionSettings(ctx, params.SessionID, SettingsChange{Mode: &mode, Source: "acp"})
	return err
}

// HandleSessionSetConfigOption implements session/set_config_option (ACP
// Session Config Options). Every option is a session setting and goes through
// ApplySessionSettings, whichever surface calls it.
func (m *Manager) HandleSessionSetConfigOption(ctx context.Context, params acp.SessionSetConfigOptionParams) (*acp.SessionSetConfigOptionResult, error) {
	return m.SetConfigOptionFrom(ctx, params, "acp")
}

// SetConfigOptionFrom is HandleSessionSetConfigOption with the source named,
// for a surface that reaches the manager in process (the console, the
// Telegram bot).
func (m *Manager) SetConfigOptionFrom(ctx context.Context, params acp.SessionSetConfigOptionParams, source string) (*acp.SessionSetConfigOptionResult, error) {
	value := params.Value
	ch := SettingsChange{Source: source}
	switch params.ConfigID {
	case "mode":
		ch.Mode = &value
	case "model":
		ch.Model = &value
	case "reasoning":
		ch.Reasoning = &value
	case "toolset":
		ch.Toolset = &value
	case "permission_mode":
		ch.PermissionMode = &value
	default:
		return nil, fmt.Errorf("unknown config option: %q", params.ConfigID)
	}
	if _, err := m.ApplySessionSettings(ctx, params.SessionID, ch); err != nil {
		return nil, err
	}
	state := m.getSession(params.SessionID)
	return &acp.SessionSetConfigOptionResult{ConfigOptions: BuildACPConfigOptions(m.activeCfg(), state)}, nil
}

// ACP config options have no version. Only one caller per session may
// build and send them at a time. Changes during a send request a fresh
// snapshot, even if the sender itself triggered the change.
func (m *Manager) sendConfigOptionUpdate(sessionID string, state *State) {
	q := &state.optionUpdates
	q.mu.Lock()
	if q.sending {
		q.pending = true
		q.mu.Unlock()
		return
	}
	q.sending = true
	for {
		q.mu.Unlock()
		m.sendCurrentConfigOptions(sessionID, state)
		q.mu.Lock()
		if !q.pending {
			q.sending = false
			q.mu.Unlock()
			return
		}
		q.pending = false
	}
}

func (m *Manager) ownsSettingsState(sessionID string, state *State) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sessions[sessionID] == state
}

func (m *Manager) sendCurrentConfigOptions(sessionID string, state *State) {
	sender := m.currentSender()
	if sender == nil {
		return
	}
	opts := BuildACPConfigOptions(m.activeCfg(), state)
	if !m.ownsSettingsState(sessionID, state) {
		return
	}
	if err := sender.SendSessionUpdate(sessionID, acp.ConfigOptionUpdate{
		SessionUpdate: acp.UpdateTypeConfigOptionUpdate,
		ConfigOptions: opts,
	}); err != nil {
		m.log.Warn("failed to send config option update", "error", err)
	}
}

func (m *Manager) HandleSessionCancel(params acp.SessionCancelParams) {
	_ = m.WriteCrossProcessCancelRequest(params.SessionID)
	state := m.getSession(params.SessionID)
	if state != nil {
		state.SetUserCancelledTurn()
		state.Cancel()
	}
	m.log.Info("session cancelled", "id", params.SessionID)
}

// lockAfterSessionClose acquires the given read or write lock on m.mu. While
// resources such as the browser profile are being released, only callers for
// the same id wait.
func (m *Manager) lockAfterSessionClose(id string, lock sync.Locker) {
	lock.Lock()
	for done := m.closingSessions[id]; done != nil; done = m.closingSessions[id] {
		lock.Unlock()
		<-done
		lock.Lock()
	}
}

// getSession returns the in-memory state for id, or nil after any cleanup.
func (m *Manager) getSession(id string) *State {
	m.lockAfterSessionClose(id, m.mu.RLocker())
	defer m.mu.RUnlock()
	return m.sessions[id]
}

// registerSession installs state for id and reports whether it won the slot.
// A concurrent create or load that already owns the id wins instead, so the
// caller can discard the state it built: two State objects for one session id
// would both write to the same bundle, and the one holding an older snapshot
// rewrites history the other is still producing. A deletion that raced
// the read leaves no winner and the caller must discard the snapshot.
func (m *Manager) registerSession(id string, st *State) (winner *State, registered bool) {
	m.lockAfterSessionClose(id, &m.mu)
	defer m.mu.Unlock()
	// ForgetLiveSession takes this same lock before revoking the directory.
	if m.isDeleting(id) || st.writerRetired() {
		return nil, false
	}
	if existing, ok := m.sessions[id]; ok {
		return existing, false
	}
	m.sessions[id] = st
	m.attachGoalNotifier(st)
	// What a surface let go of is the live state's again (loadSessionFromDisk
	// restored it). Taken under the lock ForgetLiveSession sets it aside under,
	// so a let-go right after this registration keeps what it reads.
	m.dropKeptProcessSettings(id)
	return st, true
}

// SessionByID returns in-memory session state or nil.
func (m *Manager) SessionByID(id string) *State {
	return m.getSession(id)
}

// ToolCallResult returns the persisted full output of one tool call in this
// session ("", false when the session or the artifact is unavailable).
func (m *Manager) ToolCallResult(sessionID, toolCallID string) (string, bool) {
	st := m.getSession(sessionID)
	if st == nil {
		return "", false
	}
	dir := strings.TrimSpace(st.GetPersistedSessionDir())
	if dir == "" {
		return "", false
	}
	full, err := ReadToolCallResult(dir, toolCallID)
	if err != nil || full == "" {
		return "", false
	}
	return full, true
}

// HandleSessionReady publishes notifications that require the ACP client to
// have registered the session after receiving session/new or session/load.
func (m *Manager) HandleSessionReady(sessionID string) {
	st := m.getSession(sessionID)
	if st != nil {
		if publish := st.takePendingReadyNotify(); publish != nil {
			publish()
		}
	}
	m.sendAvailableSlashCommands(sessionID, st)
	// A goal the session carries is on screen from the start: a client that
	// opens or loads it learns where the supervisor stands.
	if st != nil && st.GetGoal().Set() && m.server != nil {
		_ = m.server.SendSessionUpdate(sessionID, m.goalUpdate(st, ""))
	}
	// The footer is populated before the first prompt: an automatic read,
	// served from the cache when it is warm.
	m.publishProviderUsageOnReady(sessionID, st)
}

func (m *Manager) sendAvailableSlashCommands(sessionID string, st *State) {
	sender := m.currentSender()
	if sender == nil || st == nil {
		return
	}
	sums := skills.ListSkills(st.GetSkills())
	builtins := BuiltinCommandRows(m.activeCfg(), st, ActionCommandRows(m.activeCfg()))
	cmds := make([]acp.AvailableCommand, 0, len(sums)+len(builtins))
	for _, b := range builtins {
		cmd := acp.AvailableCommand{Name: b.Name, Description: b.Description}
		if b.Hint != "" {
			cmd.Input = &acp.AvailableCommandInput{Hint: b.Hint}
		}
		cmds = append(cmds, cmd)
	}
	// A built-in wins over a skill of the same name (the prompt path takes
	// the built-in first), so the skill is not listed twice.
	taken := make(map[string]bool, len(builtins))
	for _, b := range builtins {
		taken[b.Name] = true
		for _, a := range b.Aliases {
			taken[a] = true
		}
	}
	for _, s := range sums {
		if taken[s.Name] {
			continue
		}
		cmds = append(cmds, acp.AvailableCommand{Name: s.Name, Description: s.Description})
	}
	_ = sender.SendSessionUpdate(sessionID, acp.AvailableCommandsUpdate{
		SessionUpdate:     acp.UpdateTypeAvailableCommandsUpdate,
		AvailableCommands: cmds,
	})
}

// EffectiveMCPServers merges config.yaml servers with the global
// <home>/mcp.json and the project-local <cwd>/.foxxycode/mcp.json (later files
// override earlier ones by name). A broken mcp.json is logged and skipped so
// the session still starts.
//
// It answers "which servers are declared", not "which may run": the trust gate
// decides the latter. The per-turn tool filter is built from this list, so a
// gated server's tools stay filtered exactly like a disabled one's.
func EffectiveMCPServers(cfg *config.Config, cwd string, log *slog.Logger) []config.MCPServerConfig {
	managed := mcp.ListManagedServersTolerant(cfg, cwd, log)
	out := make([]config.MCPServerConfig, 0, len(managed))
	for _, srv := range managed {
		out = append(out, srv.Config)
	}
	return out
}

// connectConfiguredMCPServers connects every enabled configured server
// (config.yaml merged with the two mcp.json levels) that the workspace trust
// gate admits, and installs the per-turn tool filter factory so disable
// toggles reach live sessions.
// connectConfiguredMCPServers installs the tool filter and starts connecting the servers
// declared for the session's cwd.
//
// The connect runs in the background. It used to run inline, on the goroutine that was loading
// or creating the session — over HTTP that is a request a panel is waiting on, so one slow
// server (a cold npx downloading its package) stalled the panel for as long as it took. Only a
// turn actually needs the tools, and it waits through State.WaitMCPReady.
//
// The gate is what keeps a project-local .foxxycode/mcp.json from turning session
// creation into arbitrary process execution: entries the checkout brought
// with it stay cold until the operator approves that exact declaration.
func (m *Manager) connectConfiguredMCPServers(_ context.Context, state *State) {
	m.installMCPFilter(state)
	m.startBackgroundMCPConnect(state)
}

// deferConfiguredMCPServers prepares a session restored from disk: the per-turn
// tool filter is installed and the configured servers are left for
// connectDeferredMCPServers to start before the session's first turn. A
// manager that connects in the background (the console, which restores a
// session only to continue it) starts them now instead, the way it does for
// a new session, and the first turn waits for that dial.
func (m *Manager) deferConfiguredMCPServers(state *State) {
	m.installMCPFilter(state)
	if m.backgroundMCP.Load() {
		m.startBackgroundMCPConnect(state)
		return
	}
	state.deferConfiguredMCP()
}

// mcpStartTimeout bounds the dials that bring a session its configured MCP
// servers: a new session's, a restored session's before its first turn, and
// those a switch parked on it before its next turn. The processes outlive it.
// A variable so a test can shorten it.
var mcpStartTimeout = mcpReloadTimeout

// startConfiguredMCPServers dials every enabled configured server the trust
// gate admits for the session's workspace and attaches the clients, under one
// deadline. A server that never answers its handshake no longer holds the
// session's creation forever: it fails on the per-server bound and gets one
// more try at the session's next turn (noteConfiguredDial), and what the
// deadline cut short from outside is parked, so the next turn tries it again
// instead of the session running without it for good.
func (m *Manager) startConfiguredMCPServers(ctx context.Context, state *State) {
	m.startConfiguredMCPServersWithPublisher(ctx, state, state.GetCWD(), func(clients []*mcp.Client) bool {
		state.replaceConfiguredMCPClients(clients)
		return true
	})
}

func (m *Manager) startConfiguredMCPServersWithPublisher(ctx context.Context, state *State, cwd string, publish func([]*mcp.Client) bool) {
	dialCtx, cancel := context.WithTimeout(ctx, mcpStartTimeout)
	defer cancel()
	results, _ := m.dialConfigured(dialCtx, m.activeCfg(), cwd)
	if !publish(connectedClients(results)) {
		return
	}
	for _, r := range results {
		name := r.Target.Server.Config.Name
		if r.CutShort {
			state.markMCPServerPending(name)
			continue
		}
		m.noteConfiguredDial(state, name, r.Err)
	}
}

// connectDeferredMCPServers starts the configured MCP servers of a session
// restored from disk, once, before its first turn and under the turn lock, so
// the dial is a fresh trust evaluation of the configuration of that moment.
func (m *Manager) connectDeferredMCPServers(ctx context.Context, state *State) {
	if !state.takeDeferredConfiguredMCP() {
		return
	}
	m.startConfiguredMCPServers(ctx, state)
}

// bringInTurnMCPServers brings in the MCP servers a turn is about to be
// handed, under its turn lock and on the turn's own context, so Stop ends
// any of it like any other step of the turn; the turn then goes on to the
// runner with its cancelled context, which reports it as stopped, and what
// was cut short stays parked for the next turn. First it waits for a
// background connect still running: the console connects a session's
// configured servers after its first frame, and the tool list is fixed when
// the turn starts, so a prompt sent before the servers answered waits for
// them, bounded by the per-server timeout. Then it dials the servers a switch
// parked on the session, the ones that did not answer in time at their last
// dial, and, for a session restored from disk, all of its configured servers.
func (m *Manager) bringInTurnMCPServers(ctx context.Context, state *State) {
	if state.WaitMCPConnect(ctx) != nil {
		return
	}
	m.applyParkedMCPReload(ctx, state)
	m.parkEndedMCPServers(state)
	m.applyParkedMCPServers(ctx, state)
	m.connectDeferredMCPServers(ctx, state)
}

// applyParkedMCPReload applies a full reload of the configured servers still
// parked on the session when its turn starts - one a workspace switch or a
// settings save could not finish within its deadline - before the turn is
// handed its tools. Left for the turn's end, it would hand the turn the
// servers of the workspace or the configuration the session has left: the
// project servers of the previous folder while it runs in the new one.
func (m *Manager) applyParkedMCPReload(ctx context.Context, state *State) {
	if !state.takeMCPReloadPending() {
		return
	}
	dialCtx, cancel := context.WithTimeout(ctx, mcpStartTimeout)
	defer cancel()
	if !m.applyConfiguredMCPReload(dialCtx, state) {
		// The reload did not finish this time either: what the session holds
		// that is not in effect for its workspace and configuration now goes
		// before the turn gets its tools.
		m.dropStaleConfiguredMCPClients(state)
	}
}

// dropStaleConfiguredMCPClients gives back the session's configured servers
// that the session's workspace and the configuration no longer give it: one
// removed, switched off or no longer approved, and one held for another
// workspace or an older declaration (its lease was taken under another pool
// key).
func (m *Manager) dropStaleConfiguredMCPClients(st *State) {
	cwd := st.GetCWD()
	cfg := m.activeCfg()
	gate := mcp.NewTrustGate(cfg)
	current := make(map[string]mcp.ManagedServer)
	for _, srv := range mcp.ListManagedServersTolerant(cfg, cwd, m.log) {
		current[srv.Config.Name] = srv
	}
	for _, client := range st.configuredMCPClientsSnapshot() {
		srv, ok := current[client.Name()]
		if ok && !srv.Config.Disabled && client.PoolKey() == mcp.PoolKey(srv, cwd) &&
			gate.Evaluate(cwd, srv) == mcp.TrustStateAllowed {
			continue
		}
		st.closeConfiguredMCPClient(client.Name())
		m.log.Warn("MCP server dropped from the turn: not in effect for the session's workspace and configuration",
			"server", client.Name(), "session", st.GetID())
	}
}

// applyParkedMCPServers dials the servers a switch parked on the session - a
// session that was running a turn, or a dial the deadline cut short - before
// the turn it runs under, so the turn is handed the tools of the switches as
// they are now. The servers that did not answer in time at their last dial
// get their one more try here too (noteConfiguredDial).
func (m *Manager) applyParkedMCPServers(ctx context.Context, state *State) {
	state.moveMCPRetriesToPending()
	if !state.hasPendingMCPServers() {
		return
	}
	dialCtx, cancel := context.WithTimeout(ctx, mcpStartTimeout)
	defer cancel()
	m.applyPendingMCPServers(dialCtx, state, true)
}

// installMCPFilter installs the per-turn tool filter factory, so disable
// toggles reach the session. The factory reads the cwd lazily: a later
// workspace switch must not leave the filter evaluating the old workspace's
// merged list.
func (m *Manager) installMCPFilter(state *State) {
	state.setMCPFilterFactory(func() func(server, tool string) bool {
		return config.BuildMCPToolFilter(EffectiveMCPServers(m.activeCfg(), state.GetCWD(), m.log))
	})
}

func (m *Manager) reloadConfiguredMCPServers(ctx context.Context) {
	m.reloadConfiguredMCPServersExcept(ctx, nil)
}

// reloadConfiguredMCPServersExcept applies a settings reload to every active
// session except skip. config_commit uses skip for the session it refreshes at
// the safe boundary between its current and next model calls.
func (m *Manager) reloadConfiguredMCPServersExcept(ctx context.Context, skip *State) {
	m.mu.RLock()
	states := make([]*State, 0, len(m.sessions))
	for _, state := range m.sessions {
		if state == skip {
			continue
		}
		states = append(states, state)
	}
	m.mu.RUnlock()

	for _, state := range states {
		state.markMCPReloadPending()
		unlock, err := m.acquirePromptTurnLock(state.GetID(), state)
		if err != nil {
			// A turn holds the lock; its release drains the parked reload.
			continue
		}
		applied := true
		if state.takeMCPReloadPending() {
			applied = m.applyConfiguredMCPReload(ctx, state)
		}
		unlock()
		// A save that arrived while this one was dialing parked its reload
		// behind our lock. Draining here applies the newest configuration to an
		// idle session instead of leaving it on the superseded one until its
		// next turn.
		if applied {
			m.drainPendingMCPReload(state.GetID(), state)
		}
	}
}

// applyConfiguredMCPReload dials the configured servers for the session and
// installs them, replacing whatever the previous reload left. A dial the
// context cut short is discarded instead: an empty or partial result then says
// nothing about the operator's configuration, and installing it would strip a
// healthy session of its MCP tools. Sessions share one deadline per settings
// save, so this is what a server hanging in the session dialed first costs the
// rest. It reports whether the swap happened; a discarded dial leaves the
// reload parked for a later turn to retry.
//
// The servers parked on the session are taken before the dial, not after it:
// the reload covers what was parked by the moment it read the configuration,
// and a switch that lands while it dials parks its server anew, for the drain
// that follows the reload to reconcile. Taken after the dial, that newer
// switch would be dropped with the rest and the reload's older view of the
// server - started, while the operator had just switched it off or withdrawn
// its approval - would stand. A discarded dial leaves the full reload parked,
// which covers the servers taken here.
func (m *Manager) applyConfiguredMCPReload(ctx context.Context, st *State) bool {
	m.supersedeBackgroundMCP(st)
	if err := st.WaitMCPReady(ctx); err != nil {
		st.markMCPReloadPending()
		return false
	}
	st.takeMCPServersPending()
	if st.configuredMCPDeferred() {
		// Nothing was started for this session yet: its first turn dials the
		// configuration of that moment, so a reload has nothing to swap.
		return true
	}
	// A background connect still running for the session is superseded:
	// what it would install belongs to the configuration being replaced.
	m.supersedeBackgroundMCP(st)
	st.resetMCPNoAnswer()
	results, _ := m.dialConfigured(ctx, m.activeCfg(), st.GetCWD())
	clients := connectedClients(results)
	if err := ctx.Err(); err != nil {
		for _, client := range clients {
			_ = client.Close()
		}
		st.markMCPReloadPending()
		m.log.Warn("configured MCP reload ran out of time; keeping the current servers",
			"session", st.GetID(), "error", err)
		return false
	}
	for _, r := range results {
		m.noteConfiguredDial(st, r.Target.Server.Config.Name, r.Err)
	}
	st.replaceConfiguredMCPClients(clients)
	return true
}

// drainPendingMCPReload applies a reload parked by reloadConfiguredMCPServers,
// if one is waiting and the session turn lock is free. It runs right after a
// turn releases the lock, so the configured clients are swapped between turns
// rather than under an in-flight MCP tool call. If a newer turn has already
// taken the lock, this returns and that turn's release drains the flag instead.
func (m *Manager) drainPendingMCPReload(sessionID string, st *State) {
	if st == nil || !st.hasPendingMCPReload() {
		return
	}
	unlock, err := m.acquirePromptTurnLock(sessionID, st)
	if err != nil {
		return
	}
	defer unlock()
	if st.takeMCPReloadPending() {
		// A full reload re-dials every configured server, the servers parked
		// so far included.
		ctx, cancel := context.WithTimeout(context.Background(), mcpReloadTimeout)
		defer cancel()
		if !m.applyConfiguredMCPReload(ctx, st) {
			return
		}
	}
	// Single servers parked during the turn, or during the reload above:
	// what should no longer run is closed now, and a dial waits for the
	// session's next turn (applyParkedMCPServers), so a server that does not
	// answer cannot hold the end of this one.
	m.applyPendingMCPServers(context.Background(), st, false)
}

// applyPendingMCPServers reconciles the servers parked on the session, under
// the turn lock the caller holds, side by side so a server that never answers
// does not starve the others. With dial false it only closes what should no
// longer run and keeps the rest parked for the session's next turn.
func (m *Manager) applyPendingMCPServers(ctx context.Context, st *State, dial bool) {
	if st.backgroundMCPRunning() {
		// The configured servers are still connecting in the background, so
		// what the session runs is not known yet: the parked servers stay
		// parked for whoever waits for that dial - the next turn's start, or
		// RefreshMCPServer.
		return
	}
	names := st.takeMCPServersPending()
	if len(names) == 0 || st.configuredMCPDeferred() {
		// A session whose servers wait for its first turn starts none of them
		// for a switch either: that turn dials the configuration of its moment.
		return
	}
	cfg := m.activeCfg()
	gate := mcp.NewTrustGate(cfg)
	managed := mcp.ListManagedServersTolerant(cfg, st.GetCWD(), m.log)
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			m.reconcileConfiguredMCPServer(ctx, st, gate, managed, name, dial)
		}(name)
	}
	wg.Wait()
}

// reconcileConfiguredMCPServer brings one configured server of a session in
// line: it runs exactly when it is enabled and the trust gate admits it for
// the session's workspace, from the declaration on disk. A client started
// from an older declaration (its command was edited since) is closed and the
// server started again. The dial goes through TrustGate.Connect like every
// other configured dial; with dial false a server that has to be started is
// parked for the next turn instead.
func (m *Manager) reconcileConfiguredMCPServer(ctx context.Context, st *State, gate *mcp.TrustGate, managed []mcp.ManagedServer, name string, dial bool) {
	cwd := st.GetCWD()
	var want *mcp.ManagedServer
	for i := range managed {
		if managed[i].Config.Name == name {
			want = &managed[i]
			break
		}
	}
	enabled := want != nil && !want.Config.Disabled
	wanted := enabled && gate.Evaluate(cwd, *want) == mcp.TrustStateAllowed
	declared, running := st.configuredMCPClientDeclared(name)
	stale := running && wanted && declared != "" && declared != mcp.Fingerprint(want.Config)
	if running && (!wanted || stale) {
		st.closeConfiguredMCPClient(name)
		m.log.Info("closed MCP server", "name", name, "session", st.GetID(), "declaration_changed", stale)
		running = false
	}
	if !wanted {
		// What the background connect recorded for the server is kept true:
		// held by the gate, or not run at all any more.
		if enabled {
			st.updateBackgroundMCPEntry(MCPServerConnect{Name: name, State: MCPConnectStateHeld,
				Hint: "approve it with: foxxycode mcp trust " + name})
		} else {
			st.updateBackgroundMCPEntry(MCPServerConnect{Name: name, State: MCPConnectStateCancelled})
		}
		return
	}
	if running {
		return
	}
	if !dial {
		st.markMCPServerPending(name)
		return
	}
	client, err := m.dialOne(ctx, m.configuredTarget(gate, *want, cwd))
	if ctx.Err() != nil {
		if client != nil {
			_ = client.Close()
		}
		st.markMCPServerPending(name)
		m.log.Warn("MCP server did not start before its deadline; the session's next turn tries it again",
			"server", name, "session", st.GetID())
		return
	}
	if err != nil {
		m.log.Warn("failed to connect MCP server", "server", name, "session", st.GetID(), "error", err)
		entry := MCPServerConnect{Name: name, State: MCPConnectStateFailed, Error: err.Error()}
		if m.noteConfiguredDial(st, name, err) {
			entry.Hint = mcpRetryHint
		}
		st.updateBackgroundMCPEntry(entry)
		return
	}
	m.noteConfiguredDial(st, name, nil)
	st.addConfiguredMCPClient(client)
	st.updateBackgroundMCPEntry(MCPServerConnect{Name: name, State: MCPConnectStateConnected, Tools: len(client.Tools())})
	m.log.Info("connected MCP server", "name", name, "session", st.GetID(),
		"transport", mcp.EffectiveTransport(want.Config), "tools", len(client.Tools()))
}

// acquireTurnLockWithReloadDrain wraps the raw turn lock so its release also
// applies any configured-MCP reload parked while the turn was running.
//
// All three turn entry points use it - AcquireComposerTurnLock,
// AcquireComposerTurnLockWaiting, and HandleSessionPromptWithSender - so no
// path can finish a turn without draining. The waiting variant matters most:
// it is what the streaming HTTP composer takes before handing the turn on with
// SkipTurnLock, so without it the main SPA path would never drain at all. The
// session.json check also runs here so that path cannot admit a bundle a
// conditional delete removed while this process waited for the lock.
//
// SetSessionWorkspace deliberately takes the raw lock instead: it has just
// redialled for the new working directory itself, and draining on top would
// repeat that work.
func (m *Manager) acquireTurnLockWithReloadDrain(ctx context.Context, sessionID string, st *State, maxWait time.Duration) (func(), error) {
	unlock, err := m.acquirePromptTurnLockWithAdmissionWait(ctx, sessionID, st, maxWait)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrSessionGone, sessionID)
		}
		return nil, err
	}
	if dir := strings.TrimSpace(st.GetPersistedSessionDir()); dir != "" {
		_, statErr := os.Stat(filepath.Join(dir, sessionMetaFile))
		if statErr != nil {
			unlock()
			if os.IsNotExist(statErr) {
				return nil, fmt.Errorf("%w: %s", ErrSessionGone, sessionID)
			}
			return nil, fmt.Errorf("check session bundle %s: %w", sessionID, statErr)
		}
	}
	// fork(session-disk-refresh): under the lock another process holding the
	// same bundle is not in a turn, so what it wrote is complete.
	m.refreshFromDiskIfChanged(st)
	if err := m.synchronizeActivityAfterTurnLock(st); err != nil {
		unlock()
		return nil, err
	}
	return func() {
		// A turn that followed an edited one ends the undo of that edit; its
		// kept tail leaves the bundle while the lock is still ours.
		retireStaleRewindUndo(st)
		unlock()
		m.drainPendingMCPReload(sessionID, st)
	}, nil
}

// synchronizeActivityAfterTurnLock refreshes the activity generation while
// this process owns the per-session turn lock. A State can outlive a turn in
// another process, so its in-memory counter may be behind the generation that
// process persisted. Refreshing before the runner records its outcome makes
// the next outcome allocation monotonic across processes. The refresh is an
// optimization: a corrupt or half-written session.json from an older build
// does not fail the turn here - the in-memory counter stays a safe floor because
// outcome recording is monotonic, and the next successful persist re-syncs. A
// bundle deleted before admission was already refused by the lock wrapper.
func (m *Manager) synchronizeActivityAfterTurnLock(st *State) error {
	if m.store == nil || st == nil || strings.TrimSpace(st.GetPersistedSessionDir()) == "" {
		return nil
	}
	activitySeq, readActivitySeq, lastErrorSeq, err := m.store.ReadDiskActivity(st.GetID())
	if err != nil {
		if m.log != nil {
			m.log.Warn("refresh session activity", "session", st.GetID(), "error", err)
		}
		return nil
	}
	st.RestoreActivityFromSnapshot(activitySeq, readActivitySeq, lastErrorSeq)
	return nil
}

// acpMCPServerToConfig converts an ACP client-supplied MCP server definition
// to the config shape used by the connector (all transports, incl. headers).
//
// InsecureSkipVerify is deliberately not carried: the ACP wire format has no
// such field, so a client cannot ask for it and these servers always verify
// their TLS certificates.
func acpMCPServerToConfig(srv acp.MCPServer) config.MCPServerConfig {
	out := config.MCPServerConfig{
		Type:    srv.Type,
		Name:    srv.Name,
		Command: srv.Command,
		Args:    srv.Args,
		URL:     srv.URL,
	}
	for _, e := range srv.Env {
		out.Env = append(out.Env, config.EnvVarConfig{Name: e.Name, Value: e.Value})
	}
	for _, h := range srv.Headers {
		out.Headers = append(out.Headers, config.HTTPHeaderConfig{Name: h.Name, Value: h.Value})
	}
	return out
}

func (m *Manager) connectMCPClient(ctx context.Context, cwd string, srv config.MCPServerConfig) (*mcp.Client, error) {
	client, err := m.mcpPool.Acquire(ctx, mcp.ManagedServer{Config: srv, Origin: mcp.OriginClient}, cwd)
	if err != nil {
		return nil, err
	}
	m.log.Info("connected MCP server",
		"name", srv.Name,
		"transport", mcp.EffectiveTransport(srv),
		"tools", len(client.Tools()),
	)
	return client, nil
}

// randRead is indirected so tests can exercise the entropy-failure path;
// production always uses crypto/rand.
var randRead = rand.Read

// NewSessionID returns a fresh session id: sess_ followed by 24 hex
// characters. Every session carries this shape, whoever started it - a
// console run, a browser tab, a chat on a messenger gateway, or a subagent
// run another session spawned - so nothing downstream can read a session's
// origin off its id. What a session is, is in its bundle.
//
// Entropy failure is returned as an error rather than panicked on: one
// unlucky session/new must not take down the process serving every other
// session.
func NewSessionID() (string, error) {
	b := make([]byte, 12)
	if _, err := randRead(b); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return "sess_" + hex.EncodeToString(b), nil
}
