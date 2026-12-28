//go:build http

package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/external/scheduler"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/agent"
	"github.com/hijera/foxxycode-agent/internal/bgtask"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/logger"
	"github.com/hijera/foxxycode-agent/internal/netx"
	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/skills"
	"github.com/hijera/foxxycode-agent/internal/version"
)

// CommandDeps wires foxxycode main helpers into the embedded desktop server without an import cycle.
type CommandDeps struct {
	NewServerRef func(**acp.Server, *config.Config, func() *config.Config) acp.UpdateSender
	EnsureHome   func(string) error
	OpenStore    func(string, *config.Config) (*session.FileStore, error)
}

// StartParams configures the embedded desktop server.
type StartParams struct {
	CLI              config.CLIPaths
	SessionsRoot     string
	SessionID        string
	ListenAddr       string
	Host             string
	Port             string
	LoggerOverrides  config.LoggerCLIOverrides
	SchedulerEnabled bool
	// PlanNoSelfRun overrides tools.plan_no_self_run when non-nil (the
	// -plan-no-self-run flag was passed). Editor plugins set it so their panels
	// forbid the model from leaving plan mode by itself.
	PlanNoSelfRun *bool
	// Debug forces debug.enable=true when non-nil and true (the -debug flag was
	// passed). Enables verbose diagnostics for this process.
	Debug *bool
	// ProjectTrust overrides mcp.project_trust when non-empty (the
	// -mcp-project-trust flag was passed). CI jobs and container entrypoints
	// use it to opt a trusted checkout in without editing config.yaml.
	ProjectTrust string
	// AuthToken is the optional bearer token from --auth-token; empty falls back to
	// FOXXYCODE_HTTP_TOKEN and then httpserver.auth_token.
	AuthToken string
	// FolderPicker opens a native folder dialog (desktop mode); nil keeps
	// POST /foxxycode/project/pick-folder at 501.
	FolderPicker FolderPickerFunc
}

// StartedHTTP holds a running HTTP stack built by StartHTTP.
type StartedHTTP struct {
	Server     *Server
	Manager    *session.Manager
	Log        *slog.Logger
	LogCloser  func() error
	ListenAddr string
	Paths      config.Paths
	Config     *config.Config
	httpSrv    *http.Server
}

// StartHTTP resolves config, starts optional scheduler, and builds the HTTP server wrapper.
func StartHTTP(deps CommandDeps, params StartParams) (*StartedHTTP, error) {
	if deps.NewServerRef == nil || deps.EnsureHome == nil || deps.OpenStore == nil {
		return nil, fmt.Errorf("httpserver: incomplete CommandDeps")
	}

	paths, err := config.Resolve(params.CLI)
	if err != nil {
		return nil, err
	}
	if err := deps.EnsureHome(paths.Home); err != nil {
		return nil, err
	}

	cfg, err := config.LoadFromCLI(params.CLI)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	// Hand over the standard skill delivery before anything reads skills. Best
	// effort, like every other surface: a home that cannot be written still gets
	// the copies the binary carries (skills.Bundled).
	_, _ = skills.SeedDelivery(cfg)
	if err := applyStartOverrides(cfg, params); err != nil {
		return nil, err
	}

	log, logLevel, logCloser, err := logger.New(cfg.Logger)
	if err != nil {
		return nil, fmt.Errorf("log: %w", err)
	}
	logLevel.Set(logger.EffectiveLevel(cfg.Debug.Enabled, cfg.Logger.Level))
	llm.SetDebugLogger(log)
	llm.ApplyDebugConfig(cfg.Debug)
	netx.LogSystemProxy(log)
	cfg.LogUnknownToolsetTools(log)

	log.Info("starting HTTP server", "version", version.Get(), "config", paths.ConfigPath, "workspace", paths.CWD)
	llm.LogCodexAuthNotices(log, cfg)
	llm.LogNeuralDeepAuthNotices(log, cfg)

	store, err := deps.OpenStore(params.SessionsRoot, cfg)
	if err != nil {
		_ = logCloser.Close()
		return nil, err
	}
	log.Info("session persistence enabled", "root", store.Root)

	var srv *acp.Server
	var mgr *session.Manager
	var s *Server
	live := func() *config.Config {
		if mgr != nil {
			return mgr.Cfg()
		}
		return cfg
	}
	ref := deps.NewServerRef(&srv, cfg, live)
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, snd acp.UpdateSender) (string, error) {
		c := live()
		loop := agent.NewAgent(c, st, snd, log)
		loop.SetConfigReloader(func(ctx context.Context) ([]string, error) {
			warnings, err := mgr.ReloadConfigForSession(ctx, st)
			if err == nil && s != nil {
				// ReplaceConfig also drops the slash cache and announces the reload.
				s.ReplaceConfig(mgr.Cfg())
			}
			return warnings, err
		})
		// The manager owns child sessions; without this hook spawn_agent
		// answers that subagents are not available in this session.
		loop.SetSubagentRuntime(mgr)
		// A detached child outlives this turn, so its permission prompts need
		// somewhere to go once the turn's stream is gone: the server hangs
		// them on the background task row. The nil check keeps a typed-nil
		// from posing as an installed broker before New assigns s.
		if s != nil {
			loop.SetDetachedPermissionBroker(s.detachedPromptBroker())
		}
		return loop.Run(ctx, prompt)
	}
	mgr = session.NewManager(cfg, ref, runner, log, paths.CWD, store)
	// Standalone HTTP gets the same workspace verification as serve and ACP.
	mgr.SetGoalVerifier(agent.NewGoalVerifier(mgr, log))
	if pid := strings.TrimSpace(params.SessionID); pid != "" {
		if err := session.ValidateFolderSessionID(pid); err != nil {
			_ = logCloser.Close()
			return nil, fmt.Errorf("--session-id: %w", err)
		}
		mgr.SetPreferredSessionID(pid)
	}

	listenAddr := listenAddress(cfg, params)

	s = New(cfg, mgr, log, paths.CWD, logLevel)

	// Out-of-band bearer tokens (--auth-token, then FOXXYCODE_HTTP_TOKEN) enable auth without
	// storing the secret in config.yaml; they union with httpserver.auth_token.
	var extraTokens []string
	if t := strings.TrimSpace(params.AuthToken); t != "" {
		extraTokens = append(extraTokens, t)
	}
	if t := strings.TrimSpace(os.Getenv(TokenEnvVar)); t != "" {
		extraTokens = append(extraTokens, t)
	}
	s.SetExtraAuthTokens(extraTokens)
	// The web sign-in account can live in the environment as it can for
	// `foxxycode serve` (FOXXYCODE_HTTP_USER / FOXXYCODE_HTTP_PASSWORD, usually in
	// $FOXXYCODE_HOME/.env), and a form nobody can pass is refused here too.
	if err := s.SetExtraLogin(strings.TrimSpace(os.Getenv(LoginUserEnvVar)), os.Getenv(LoginPasswordEnvVar)); err != nil {
		_ = logCloser.Close()
		return nil, fmt.Errorf("httpserver: %s / %s: %w", LoginUserEnvVar, LoginPasswordEnvVar, err)
	}
	if pol := s.loginPolicyNow(); pol.broken {
		_ = logCloser.Close()
		return nil, errors.New("httpserver.login.enable is true but no account is configured: " +
			"set httpserver.login.user and password_hash (`foxxycode serve set-password`), " +
			"or " + LoginUserEnvVar + " / " + LoginPasswordEnvVar)
	}
	explicitCWD := strings.TrimSpace(params.CLI.CWD) != "" ||
		strings.TrimSpace(os.Getenv(config.EnvFOXXYCODECWD)) != ""
	s.attachLocalEditor(paths.Home, explicitCWD)
	loginOn := s.loginPolicyNow().enabled
	authOn := len(cfg.HTTPServer.EffectiveAuthTokens()) > 0 || len(extraTokens) > 0 || loginOn
	if effHost, _, err := net.SplitHostPort(listenAddr); err == nil {
		if !authOn && !cfg.HTTPServer.AllowInsecure && !isLoopbackHost(effHost) {
			log.Warn("HTTP API is reachable without authentication",
				"host", effHost,
				"hint", "sign-in for the browser: `foxxycode serve set-password`, or "+LoginUserEnvVar+" / "+LoginPasswordEnvVar+"; "+
					"a token for API clients: httpserver.auth_token / --auth-token / "+TokenEnvVar+"; "+
					"httpserver.allow_insecure: true silences this")
		}
	}
	warnOpenCORS(log, &cfg.HTTPServer, listenAddr, authOn)

	s.SetFolderPicker(params.FolderPicker)
	s.AttachBackgroundWaker()
	// Standalone HTTP has the same process-wide MCP lifetime as serve, ACP and
	// the console: globals start before the listener and stay until Shutdown.
	mgr.StartGlobalMCPServers()
	httpSrv := &http.Server{Addr: listenAddr, Handler: s.Handler()}
	if cfg.SchedulerEffectiveEnabled() {
		scheduler.Start(context.Background(), scheduler.Options{
			Cfg: live, Log: log, ProcessCWD: paths.CWD, Mgr: mgr,
		})
	}

	return &StartedHTTP{
		Server:     s,
		Manager:    mgr,
		Log:        log,
		LogCloser:  func() error { return logCloser.Close() },
		ListenAddr: listenAddr,
		Paths:      paths,
		Config:     cfg,
		httpSrv:    httpSrv,
	}, nil
}

// applyStartOverrides applies what the operator decided on the command line
// instead of in config.yaml. The start and --dry-run both go through it, so a
// dry run checks the configuration this process would actually run with.
func applyStartOverrides(cfg *config.Config, params StartParams) error {
	if params.SchedulerEnabled {
		cfg.Scheduler.Enabled = true
	}
	if params.PlanNoSelfRun != nil {
		v := *params.PlanNoSelfRun
		cfg.Tools.PlanNoSelfRun = &v
	}
	if params.Debug != nil && *params.Debug {
		cfg.Debug.Enabled = true
	}
	if strings.TrimSpace(params.ProjectTrust) != "" {
		next := config.MCP{ProjectTrust: params.ProjectTrust}
		if err := next.Validate(); err != nil {
			return fmt.Errorf("-%s: %w", config.ProjectTrustFlagName, err)
		}
		cfg.MCP = next
	}
	if err := cfg.Scheduler.Validate(cfg); err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	cfg.Logger.ApplyOverrides(params.LoggerOverrides)
	return nil
}

// listenAddress is the address the server binds: StartParams.ListenAddr when
// the caller fixed one, else -H/-P, where the two untouched flag defaults
// defer to httpserver.host and httpserver.port.
func listenAddress(cfg *config.Config, params StartParams) string {
	if addr := strings.TrimSpace(params.ListenAddr); addr != "" {
		return addr
	}
	hostStr := strings.TrimSpace(params.Host)
	portStr := strings.TrimSpace(params.Port)
	if hostStr == "0.0.0.0" && portStr == "12345" {
		return net.JoinHostPort(cfg.HTTPServer.DefaultListenHost(), cfg.HTTPServer.DefaultListenPortString())
	}
	return net.JoinHostPort(hostStr, portStr)
}

// ListenAndServe blocks until the HTTP server stops.
func (st *StartedHTTP) ListenAndServe() error {
	st.Log.Info("listening", "addr", st.ListenAddr)
	return describeListenError(st.httpSrv.ListenAndServe(), st.ListenAddr)
}

// Serve starts listening in a background goroutine. Returns when the listener is ready or ctx is done.
func (st *StartedHTTP) Serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", st.ListenAddr)
	if err != nil {
		return describeListenError(err, st.ListenAddr)
	}
	st.ListenAddr = ln.Addr().String()
	errCh := make(chan error, 1)
	go func() {
		errCh <- st.httpSrv.Serve(ln)
	}()
	deadline := time.Now().Add(15 * time.Second)
	for {
		select {
		case err := <-errCh:
			return err
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+st.ListenAddr+"/v1/models", nil)
		if err == nil {
			res, err := http.DefaultClient.Do(req)
			if err == nil {
				_ = res.Body.Close()
				if res.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("http server not ready on %s", st.ListenAddr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// describeListenError turns a failed bind into a message that names the cause. The OS text
// differs per platform - Windows says "Only one usage of each socket address ... is normally
// permitted", not "address already in use" - so the check goes through the errno (see
// listenErrorIsAddrInUse), and the wording tells the caller what to do about it. Anything
// else is passed through unchanged.
func describeListenError(err error, addr string) error {
	if err == nil {
		return nil
	}
	if listenErrorIsAddrInUse(err) {
		return fmt.Errorf("cannot listen on %s: the port is already in use by another process "+
			"(stop it, or start foxxycode on a different port): %w", addr, err)
	}
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("cannot listen on %s: permission denied for this address or port: %w", addr, err)
	}
	return err
}

// Shutdown gracefully stops the HTTP server and drains background work.
func (st *StartedHTTP) Shutdown(ctx context.Context) error {
	if st.httpSrv != nil {
		_ = st.httpSrv.Shutdown(ctx)
	}
	if st.Server != nil {
		st.Server.Drain()
		bgtask.Default().SubscribeKeyed(bgtask.WakeWatcherKey, nil)
	}
	if st.Manager != nil {
		st.Manager.CloseMCP()
	}
	if st.LogCloser != nil {
		return st.LogCloser()
	}
	return nil
}

// isLoopbackHost reports whether a bind host only accepts local connections.
func isLoopbackHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "", "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
