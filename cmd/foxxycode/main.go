// Command foxxycode is the FoxxyCode Agent CLI (ACP server and skills).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hijera/foxxycode-agent/external/scheduler"
	"github.com/hijera/foxxycode-agent/internal/acp"
	"github.com/hijera/foxxycode-agent/internal/agent"
	"github.com/hijera/foxxycode-agent/internal/bgtask"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/dryrun"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/logger"
	"github.com/hijera/foxxycode-agent/internal/netx"
	"github.com/hijera/foxxycode-agent/internal/permission"
	"github.com/hijera/foxxycode-agent/internal/remote"
	"github.com/hijera/foxxycode-agent/internal/rules"
	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/skills"
	"github.com/hijera/foxxycode-agent/internal/tools"
	"github.com/hijera/foxxycode-agent/internal/update"
	"github.com/hijera/foxxycode-agent/internal/version"
)

// serverRef breaks the cyclic dependency between acp.Server and session.Manager.
type serverRef struct {
	p    **acp.Server
	cfg  *config.Config
	live func() *config.Config // optional; when set, overrides cfg for permission checks (HTTP hot reload)
}

func (r *serverRef) liveCfg() *config.Config {
	if r.live != nil {
		if c := r.live(); c != nil {
			return c
		}
	}
	return r.cfg
}

func (r *serverRef) SendSessionUpdate(sessionID string, update interface{}) error {
	s := *r.p
	if s == nil {
		return nil
	}
	return s.SendSessionUpdate(sessionID, update)
}

func (r *serverRef) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	// The same rule as every other surface (permission.AutoApproves): a
	// subagent's request carries the child's own effective mode, which
	// decides first, so a child narrowed to ask is prompted (or denied) even
	// under a globally bypassed parent; then the mode the session's gate
	// asked under - the session's own, or ask when a PreToolUse hook forced
	// the prompt - so a session switched to ask reaches the editor under a
	// bypass config, and one switched to bypass is not asked under an ask
	// config; the configuration decides only a request with neither stamp.
	cfgMode := ""
	if cfg := r.liveCfg(); cfg != nil {
		cfgMode = cfg.Tools.ResolvedPermMode()
	}
	if permission.AutoApproves(params, cfgMode) {
		return &acp.PermissionResult{Outcome: "allow", OptionID: "allow"}, nil
	}
	s := *r.p
	if s == nil {
		return &acp.PermissionResult{Outcome: "cancelled", OptionID: "reject"}, nil
	}
	return s.RequestPermission(ctx, params)
}

func (r *serverRef) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	s := *r.p
	if s == nil {
		return &acp.QuestionResult{}, nil
	}
	return s.RequestQuestion(ctx, params)
}

// wireToolCatalog tells the config check which tools this build can offer, so
// a toolsets[].tools or toolsets[].disallowed_tools entry that names nothing is
// reported by -t, --dry-run and the start-up log. config sits below
// internal/tools and cannot import it, so the binary hands the catalog down
// before any command reads a configuration.
func wireToolCatalog() { config.RegisterToolCatalog(tools.KnownToolNames) }

func main() {
	wireToolCatalog()
	// Before any request: net/http reads the proxy environment once, and on
	// Windows the system proxy (manual, PAC or WPAD) reaches Go only this way.
	netx.InstallSystemProxy()
	if handled, err := update.RunHelper(os.Args[1:], os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 {
		a := os.Args[1]
		if a == "-v" || a == "--version" {
			fmt.Println(version.Get())
			os.Exit(0)
		}
	}

	args := os.Args[1:]
	if len(args) == 0 {
		// Bare `foxxycode` on a terminal opens the interactive console (builds with
		// -tags cli). The desktop shell keeps the no-argument slot in its own build:
		// it links with -H=windowsgui and therefore has no tty for this probe.
		if cliInteractiveDefault() {
			if err := runCLI(nil); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		if err := defaultRun(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if args[0] == "-h" || args[0] == "--help" {
		printUsage(os.Stdout)
		os.Exit(0)
	}

	// Flag-looking arguments belong to the console surface: `foxxycode -c`,
	// `foxxycode -p "..."` mirror the claude/pi ergonomics. Lean builds answer
	// with the cli_stub rebuild hint.
	if strings.HasPrefix(args[0], "-") {
		if err := runCLI(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	var err error
	switch args[0] {
	case "acp":
		err = runACP(args[1:])
	case "cli":
		err = runCLI(args[1:])
	case "http":
		err = runHTTP(args[1:])
	case "desktop":
		err = runDesktop(args[1:])
	case "gateway":
		err = runGateway(args[1:])
	case "serve":
		err = runServe(args[1:])
	case "sessions":
		err = runSessions(args[1:])
	case "skills":
		err = runSkills(args[1:])
	case "plugin":
		err = runPlugin(args[1:])
	case "codex":
		err = runCodex(args[1:])
	case "providers":
		err = runProviders(args[1:])
	case "rules":
		err = runRules(args[1:])
	case "agents":
		err = runAgents(args[1:])
	case "hooks":
		err = runHooks(args[1:])
	case "mcp":
		err = runMCP(args[1:])
	case "docs":
		err = runDocs(args[1:], os.Stdout)
	case "update":
		err = runUpdate(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		printUsage(os.Stderr)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// printUsage writes the command list. It takes an io.Writer rather than the
// two files it is called with, so usage_test.go can read what an operator
// would see and hold the man page and the completions to it.
func printUsage(w io.Writer) {
	_, _ = fmt.Fprintf(w, `Usage:
  %[1]s (no arguments on a terminal: interactive console, build tag cli)
  %[1]s -c | --continue (console: continue the latest session here)
  %[1]s -p | --prompt "..." (console: one-shot prompt, print the answer;
        -p - reads the prompt from stdin, and so does a bare -p when stdin is not a terminal;
        data piped under a typed prompt is attached to it, --no-stdin leaves it out;
        the run is stored as a print run the pickers leave out, -c -p continues it,
        --ephemeral deletes it when the run ends)
  %[1]s -i | --prompt-file FILE (console: one-shot prompt read from FILE, - for stdin)
  %[1]s -h | --help
  %[1]s -v | --version
  %[1]s -t | --test-config [--config PATH] [--home DIR] (check config.yaml against
        the schema and the loader's rules, print each problem with its line and
        how to fix it, then exit; cli, acp, http and serve take the same flag)
  %[1]s --dry-run [--config PATH] [--home DIR] (check config.yaml and probe what it
        points at: paths, model servers and credentials, MCP commands, the
        Telegram token, and for http and serve the listen addresses; prints only
        the problems and a status line, add --test-config for the full report;
        exits without starting anything; cli, acp, http and serve take the same
        flag)
  %[1]s cli [flags] (interactive console TUI)
  %[1]s acp [flags] (Agent Client Protocol)
  %[1]s http [flags] (alias of serve with HTTP enabled by default)
  %[1]s desktop [flags] (Windows desktop app with embedded UI)
  %[1]s gateway [flags] (messenger gateway: Telegram etc.)
  %[1]s serve [flags] (run every subsystem enabled in config.yaml:
        the OpenAI-compatible HTTP API and web UI, the messenger gateway,
        the swarm relay, the cron scheduler)
  %[1]s serve -d | --daemon (the same, in the background under a dispatcher
        that starts it again if it dies)
  %[1]s serve install (Linux: run foxxycode serve as a systemd user service in
        ~/FoxxyCode - installs the unit when the package did not, enables and
        starts it)
  %[1]s serve uninstall (stop and disable that service and remove the unit
        that install wrote; ~/.foxxycode and ~/FoxxyCode are kept)
  %[1]s serve status | stop | restart [--home DIR]
  %[1]s serve set-password [--user NAME] [--config PATH] [--home DIR] (write the web
        UI sign-in account into config.yaml; the password is read from the
        terminal, or from stdin when it is a pipe)
  %[1]s sessions list [--cwd DIR] [--origin local|gateway|print] [--sessions-dir DIR]
  %[1]s sessions export <id> [--format md|html|json|jsonl|pdf|docx] [--out PATH] [--no-tools] [--no-thinking]
  %[1]s skills list
  %[1]s skills enable <name>
  %[1]s skills disable <name>
  %[1]s skills add <owner/repo | git-url | marketplace-url> [--project]
  %[1]s skills sync
  %[1]s skills remove <name>
  %[1]s plugin list
  %[1]s plugin marketplace add <src> | list [marketplace] | update [marketplace] | remove <marketplace | src>
  %[1]s plugin marketplace trust <marketplace | src> | untrust <marketplace | src>
  %[1]s plugin install <plugin>@<marketplace> | <owner/repo | git-url | marketplace-url>
  %[1]s plugin remove <name>
  %[1]s plugin enable <name> | disable <name>
  %[1]s providers list | login <name> [--type neuraldeep|codex|devin] [--browser] [--devin-cli] [--no-config] [--api-base URL] | logout <name> [--home DIR]
  %[1]s codex login | status | logout [--provider NAME] [--no-config] [--home DIR]  (deprecated: providers login codex)
  %[1]s rules list [--cwd DIR]
  %[1]s agents list [--cwd DIR]
  %[1]s agents trust <name> [--cwd DIR]
  %[1]s agents untrust <name> [--cwd DIR]
  %[1]s hooks list [--cwd DIR]
  %[1]s hooks trust <file> [--cwd DIR]
  %[1]s hooks untrust <file> [--cwd DIR]
  %[1]s serve [flags]                  # every enabled subsystem in one process
  %[1]s serve -d | --daemon [flags]    # the same, in the background under a dispatcher
  %[1]s serve install (Linux: install, enable and start the systemd user service in ~/FoxxyCode)
  %[1]s serve uninstall (stop, disable and remove the unit install wrote; keep user data)
  %[1]s serve status | stop | restart [--home DIR]
  %[1]s serve set-password [--user NAME] [--config PATH] [--home DIR]  # write the web UI sign-in account into config.yaml
  %[1]s mcp list [--cwd DIR]
  %[1]s mcp trust <name> [--cwd DIR] (approve a project-local MCP server)
  %[1]s mcp untrust <name> [--cwd DIR]
  %[1]s docs [list] [--lang en|ru] | search <words> [--limit N] [--lang en|ru] | show <page>[#section] [--lang en|ru] (the
        documentation built into this binary; F1 in the console, Docs in the
        web UI; without --lang it speaks the terminal's language: FOXXYCODE_LANG,
        then LC_ALL, LC_MESSAGES, LANG)
  %[1]s update [flags]
`, os.Args[0])
}

func runACP(args []string) error {
	fs := flag.NewFlagSet("acp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	cfgPath := fs.String("config", "", "path to config.yaml (FOXXYCODE_CONFIG, else <home>/config.yaml or legacy search paths)")
	logLevel := fs.String("log-level", "", "debug|info|warn|error (default from config)")
	logOutput := fs.String("log-output", "", "stdout|stderr|file|both (default from config)")
	logFile := fs.String("log-file", "", "log file path when output includes file (default from config)")
	logFormat := fs.String("log-format", "", "text|json (default from config)")
	homeDir := fs.String("home", "", "agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)")
	acpCWD := fs.String("cwd", "", "default session cwd when the client sends an empty cwd (FOXXYCODE_CWD, default process cwd)")
	sessionsRoot := fs.String("sessions-dir", "", "sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)")
	persistedSession := fs.String("session-id", "", "if snapshots exist under this id, session/new restores them once (CLI UX); otherwise a new bundle uses this folder name")
	remoteFlag := fs.String("remote", "", "serve ACP against a remote foxxycode http server (configured remote name, host:port, or http(s) URL)")
	remoteToken := fs.String("remote-token", "", "bearer token for --remote (default from FOXXYCODE_REMOTE_TOKEN)")
	schedulerEnabled := fs.Bool("scheduler-enabled", false, "set scheduler.enable=true in this process (build with -tags scheduler)")
	skillsAutoDiscovery := fs.Bool(config.SkillsAutoDiscoveryFlagName, true, "model-driven skill auto-discovery (load_skill tool); pass =false to disable and override config")
	planNoSelfRun := fs.Bool(config.PlanNoSelfRunFlagName, false, "forbid the model from leaving plan mode itself (hides plan_exit, refuses tools outside the plan allowlist); overrides tools.plan_no_self_run")
	debugFlag := fs.Bool(config.DebugFlagName, false, "enable diagnostics: forces debug log level (sets debug.enable=true)")
	projectTrust := fs.String(config.ProjectTrustFlagName, config.ProjectTrustAsk, config.ProjectTrustFlagUsage)
	testConfig := config.AddCheckFlag(fs)
	dryRun := dryrun.AddFlag(fs)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "Usage of acp:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cli := config.CLIPaths{
		Home:   strings.TrimSpace(*homeDir),
		CWD:    strings.TrimSpace(*acpCWD),
		Config: strings.TrimSpace(*cfgPath),
	}
	if *testConfig && !*dryRun {
		return runConfigTest(cli)
	}
	if *dryRun {
		return dryrun.RunConsole(configTestOutput, dryrun.SurfaceACP, cli, *testConfig, *remoteFlag, *remoteToken, func(c *config.Config) error {
			if *schedulerEnabled {
				c.Scheduler.Enabled = true
			}
			config.ApplySkillsAutoDiscoveryFlag(fs, c, skillsAutoDiscovery)
			return config.ApplyProjectTrustFlag(fs, c, projectTrust)
		})
	}
	paths, err := config.Resolve(cli)
	if err != nil {
		return err
	}
	if err := ensureFoxxyCodeHomeLayout(paths.Home); err != nil {
		return err
	}

	cfg, err := loadRunConfig(cli)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if *schedulerEnabled {
		cfg.Scheduler.Enabled = true
	}
	config.ApplySkillsAutoDiscoveryFlag(fs, cfg, skillsAutoDiscovery)
	config.ApplyPlanNoSelfRunFlag(fs, cfg, planNoSelfRun)
	config.ApplyDebugFlag(fs, cfg, debugFlag)
	if err := config.ApplyProjectTrustFlag(fs, cfg, projectTrust); err != nil {
		return err
	}
	if err := cfg.Scheduler.Validate(cfg); err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}

	cfg.Logger.ApplyOverrides(config.LoggerCLIOverrides{
		Level:  strings.TrimSpace(*logLevel),
		Output: strings.TrimSpace(*logOutput),
		File:   strings.TrimSpace(*logFile),
		Format: strings.TrimSpace(*logFormat),
	})
	log, levelVar, logCloser, err := logger.New(cfg.Logger)
	if err != nil {
		return fmt.Errorf("log: %w", err)
	}
	levelVar.Set(logger.EffectiveLevel(cfg.Debug.Enabled, cfg.Logger.Level))
	llm.SetDebugLogger(log)
	llm.ApplyDebugConfig(cfg.Debug)
	netx.LogSystemProxy(log)
	defer func() { _ = logCloser.Close() }()

	ropts, err := remote.Resolve(cfg, *remoteFlag, *remoteToken)
	if err != nil {
		return err
	}
	if ropts != nil {
		// Remote client mode: no local store, scheduler, or agent loop; every
		// session call proxies to the remote foxxycode http server.
		ropts.Log = log
		if ropts.Insecure && ropts.Token != "" {
			log.Warn("sending the bearer token over plain http", "remote", ropts.BaseURL, "hint", "prefer https or a trusted network")
		}
		h, err := remote.NewHandler(*ropts)
		if err != nil {
			return err
		}
		if pid := strings.TrimSpace(*persistedSession); pid != "" {
			if err := session.ValidateFolderSessionID(pid); err != nil {
				return fmt.Errorf("--session-id: %w", err)
			}
			h.SetPreferredSessionID(pid)
		}
		log.Info("starting ACP server (remote)", "version", version.Get(), "remote", h.BaseURL())
		srv := acp.NewServer(h, log)
		// The server wakes the agent on its own; a turn it woke in a session
		// this editor has open is followed here, and opens with a note an
		// editor that renders only the standard updates can read.
		h.SetServer(acpWakeNotice{srv})
		return srv.Run(context.Background(), os.Stdin)
	}

	log.Info("starting ACP server", "version", version.Get())
	llm.LogCodexAuthNotices(log, cfg)
	llm.LogDevinAuthNotices(log, cfg)
	cfg.LogUnsentModelSettings(log)
	cfg.LogUnknownToolsetTools(log)
	llm.LogNeuralDeepAuthNotices(log, cfg)

	store, err := openSessionStore(*sessionsRoot, cfg)
	if err != nil {
		return err
	}
	log.Info("session persistence enabled", "root", store.Root)

	var srv *acp.Server
	var mgr *session.Manager
	live := func() *config.Config {
		if mgr != nil {
			return mgr.Cfg()
		}
		return cfg
	}
	ref := &serverRef{p: &srv, cfg: cfg, live: live}
	runner := func(ctx context.Context, st *session.State, prompt []acp.ContentBlock, snd acp.UpdateSender) (string, error) {
		loop := agent.NewAgent(live(), st, snd, log)
		loop.SetWorkspaceSwitcher(func(ctx context.Context, dir string) error {
			return mgr.SetSessionWorkspaceDuringTurn(ctx, st, dir)
		})
		loop.SetConfigReloader(func(ctx context.Context) ([]string, error) {
			return mgr.ReloadConfigForSession(ctx, st)
		})
		loop.SetSubagentRuntime(mgr)
		return loop.Run(ctx, prompt)
	}
	mgr = session.NewManager(cfg, ref, runner, log, paths.CWD, store)
	// A met goal is confirmed against the workspace by the goal verifier.
	mgr.SetGoalVerifier(agent.NewGoalVerifier(mgr, log))
	if pid := strings.TrimSpace(*persistedSession); pid != "" {
		if err := session.ValidateFolderSessionID(pid); err != nil {
			return fmt.Errorf("--session-id: %w", err)
		}
		mgr.SetPreferredSessionID(pid)
	}
	// The servers of the global configuration start now and stay up for every
	// session the editor opens; they stop when the editor lets go of the agent.
	mgr.StartGlobalMCPServers()
	defer mgr.CloseMCP()
	srv = acp.NewServer(mgr, log)
	// A woken turn opens with a note an editor that renders only the standard
	// updates can read, live and when session/load replays it. Everything goes
	// through serverRef, so a permission request meets the bypass rule before
	// it reaches the editor.
	notice := wireLocalACP(mgr, ref)
	// A task the model started with notify_on_finish begins its own turn here
	// when it ends, the way it does in the console and under foxxycode serve.
	agent.NewBackgroundWaker(log, acpWakeRunner(mgr, notice)).Attach(bgtask.Default())

	ctx := context.Background()
	// The scheduler runs its jobs as children of their job sessions through
	// the manager, so it starts once the manager exists.
	if cfg.SchedulerEffectiveEnabled() {
		scheduler.Start(ctx, scheduler.Options{
			Cfg: live, Log: log, ProcessCWD: paths.CWD, Mgr: mgr, Pool: bgtask.Default(),
		})
	}
	return srv.Run(ctx, os.Stdin)
}

// ensureFoxxyCodeHomeLayout prepares the agent state directory. It is the shared
// startup hook for the acp, http, desktop, and gateway entry points.
func ensureFoxxyCodeHomeLayout(home string) error {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	for _, name := range []string{"sessions", "skills", "scheduler"} {
		p := filepath.Join(home, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", p, err)
		}
	}
	return bootstrapExampleConfig(home)
}

// bootstrapExampleConfig copies config.example.yaml into home when config.yaml is missing.
func bootstrapExampleConfig(home string) error {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	dest := filepath.Join(home, "config.yaml")
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat config: %w", err)
	}
	candidates := []string{}
	if v := strings.TrimSpace(os.Getenv("FOXXYCODE_EXAMPLE_CONFIG")); v != "" {
		candidates = append(candidates, v)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "config.example.yaml"))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "config.example.yaml"))
	}
	for _, src := range candidates {
		if strings.TrimSpace(src) == "" {
			continue
		}
		in, err := os.Open(src)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			_ = in.Close()
			return fmt.Errorf("mkdir home: %w", err)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = in.Close()
			return fmt.Errorf("create config: %w", err)
		}
		_, copyErr := io.Copy(out, in)
		closeIn := in.Close()
		closeOut := out.Close()
		if copyErr != nil {
			return fmt.Errorf("copy example config: %w", copyErr)
		}
		if closeIn != nil {
			return closeIn
		}
		if closeOut != nil {
			return closeOut
		}
		return nil
	}
	return nil
}

// loadRunConfig loads the config a surface is about to run under and hands the
// standard skill delivery to the home before anything reads skills. A delivery
// that cannot be written is not a reason to refuse to start: the copies inside
// the binary still answer, so the error is reported only where the operator is
// looking at skills (see runSkills and runPlugin). `-t` and `--dry-run` never
// reach here - they read the config through config.LoadReadOnly and write
// nothing.
func loadRunConfig(cli config.CLIPaths) (*config.Config, error) {
	cfg, err := config.LoadFromCLI(cli)
	if err != nil {
		return nil, err
	}
	_, _ = skills.SeedDelivery(cfg)
	return cfg, nil
}

// loadSkillsConfig is loadRunConfig for the skill-management commands, which do
// say when the delivery could not be handed over: that is the answer to why a
// skill the release carries is not in the listing.
func loadSkillsConfig() (*config.Config, error) {
	cfg, err := config.LoadFromCLI(config.CLIPaths{})
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if _, err := skills.SeedDelivery(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "warning: the bundled skills could not be written to %s: %v\n",
			cfg.Skills.ManagedDir(cfg.Paths.Home), err)
	}
	return cfg, nil
}

func openSessionStore(flagValue string, cfg *config.Config) (*session.FileStore, error) {
	raw := strings.TrimSpace(flagValue)
	if raw != "" {
		root, err := filepath.Abs(raw)
		if err != nil {
			return nil, fmt.Errorf("sessions-dir: %w", err)
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			return nil, fmt.Errorf("sessions-dir mkdir: %w", err)
		}
		return &session.FileStore{Root: root}, nil
	}

	root := cfg.ResolvedSessionsRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("sessions root mkdir: %w", err)
	}
	return &session.FileStore{Root: root}, nil
}

func runSessions(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: %s sessions list [--sessions-dir <path>] [--cwd <filter>] [--origin local|gateway|print] | sessions export <session-id> [flags]", os.Args[0])
	}
	switch strings.TrimSpace(args[0]) {
	case "export":
		if len(args) < 2 {
			return errors.New(sessionsExportUsage())
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		cfg, err := config.LoadFromCLI(config.CLIPaths{})
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		return sessionsExport(os.Stdout, nil, cfg, cwd, args[1:])
	case "list":
		fs := flag.NewFlagSet("sessions list", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		rootFlag := fs.String("sessions-dir", "", "sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)")
		cwdFilter := fs.String("cwd", "", "only list sessions saved with this cwd (absolute)")
		originFlag := fs.String("origin", "", "only list the sessions of one surface: local, gateway or print (one-shot runs); empty lists every one, print runs included")
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		origin, ok := session.ParseOriginFilter(*originFlag)
		if !ok {
			return fmt.Errorf("--origin must be local, gateway or print, not %q", *originFlag)
		}
		cfg, err := config.LoadFromCLI(config.CLIPaths{})
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		store, err := openSessionStore(*rootFlag, cfg)
		if err != nil {
			return err
		}
		if store == nil || store.Root == "" {
			return fmt.Errorf("session store not available")
		}
		return sessionsList(os.Stdout, store, *cwdFilter, origin)
	default:
		return fmt.Errorf("unknown sessions subcommand %q (try %s sessions list or sessions export)", args[0], os.Args[0])
	}
}

// sessionsList prints the stored sessions newest first, one tab-separated row
// each. Unlike the pickers it lists the runs of one-shot print mode: a script
// reads it to find the run it wants to continue with --session-id. Scheduler
// runs and child sessions stay out.
func sessionsList(w io.Writer, store *session.FileStore, cwd string, origin session.OriginFilter) error {
	rows, err := store.ListSnapshotsWith(session.ListOptions{
		CWD:              strings.TrimSpace(cwd),
		Origin:           origin,
		IncludePrintRuns: true,
	})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", "SESSION_ID", "UPDATED_AT", "CWD", "TITLE")
	for _, r := range rows {
		title := strings.ReplaceAll(r.Title, "\t", " ")
		title = strings.ReplaceAll(title, "\n", " ")
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.SessionID, r.UpdatedAt, r.CWD, title)
	}
	_, _ = fmt.Fprintf(w, "(total %d)\n", len(rows))
	return nil
}

func runSkills(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: %s skills list|enable|disable|add|sync|remove", os.Args[0])
	}
	cfg, err := loadSkillsConfig()
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		return skills.List(cfg)
	case "enable":
		if len(args) < 2 {
			return fmt.Errorf("usage: %s skills enable <name>", os.Args[0])
		}
		if err := skills.Enable(cfg, args[1]); err != nil {
			return err
		}
		fmt.Printf("Enabled skill %q\n", args[1])
		return nil
	case "disable":
		if len(args) < 2 {
			return fmt.Errorf("usage: %s skills disable <name>", os.Args[0])
		}
		if err := skills.Disable(cfg, args[1]); err != nil {
			return err
		}
		fmt.Printf("Disabled skill %q\n", args[1])
		return nil
	case "add":
		// --project writes the workspace's .foxxycode/marketplaces.json, approved
		// for it by the act of writing; without it the operator's own file.
		scope, rest := skills.ScopeGlobal, make([]string, 0, len(args))
		for _, a := range args[1:] {
			if a == "--project" {
				scope = skills.ScopeLocal
				continue
			}
			rest = append(rest, a)
		}
		if len(rest) < 1 {
			return fmt.Errorf("usage: %s skills add <owner/repo | git-url | marketplace-url> [--project]", os.Args[0])
		}
		cwd, _ := os.Getwd()
		added, err := skills.AddSource(cfg, cwd, rest[0], scope)
		if err != nil {
			return err
		}
		if added {
			fmt.Printf("Added skill source %q. Run `%s skills sync` to install.\n", rest[0], os.Args[0])
		} else {
			fmt.Printf("Source %q already configured.\n", rest[0])
		}
		return nil
	case "sync":
		cwd, _ := os.Getwd()
		res, err := skills.Sync(context.Background(), cfg, cwd)
		if err != nil {
			return err
		}
		printSyncResult(res)
		return nil
	case "remove":
		if len(args) < 2 {
			return fmt.Errorf("usage: %s skills remove <name>", os.Args[0])
		}
		if err := skills.RemoveRemote(cfg, args[1]); err != nil {
			return err
		}
		fmt.Printf("Removed remote skill %q\n", args[1])
		return nil
	default:
		return fmt.Errorf("unknown skills subcommand %q", args[0])
	}
}

// runPlugin implements `foxxycode plugin ...` — the Claude-Code-style plugin and
// marketplace surface, sharing skills.RunPluginCommandWith with the chat
// /plugin command so both stay in lockstep. Only the terminal approves a
// project marketplace (`plugin marketplace trust`).
func runPlugin(args []string) error {
	cfg, err := loadSkillsConfig()
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	out, err := skills.RunPluginCommandWith(context.Background(), cfg, cwd, args, skills.PluginOptions{AllowTrust: true})
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func printSyncResult(res *skills.SyncResult) {
	fmt.Printf("Synced: %d added, %d updated, %d failed.\n", len(res.Added), len(res.Updated), len(res.Failed))
	for _, d := range res.Held {
		if d.State == skills.StateDenied {
			fmt.Printf("  ? %s: declared by %s, switched off by skills.project_trust: deny\n", d.Key(), d.Path)
			continue
		}
		fmt.Printf("  ? %s: declared by %s, not approved for this workspace (`%s plugin marketplace trust %s`)\n", d.Key(), d.Path, os.Args[0], d.Key())
	}
	for _, n := range res.Added {
		fmt.Printf("  + %s\n", n)
	}
	for _, n := range res.Updated {
		fmt.Printf("  ~ %s\n", n)
	}
	for _, f := range res.Failed {
		fmt.Printf("  ! %s: %s\n", f.Source, f.Error)
	}
}

func runRules(args []string) error {
	cfg, err := config.LoadFromCLI(config.CLIPaths{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	cwd := "."
	if len(args) >= 1 && args[0] == "list" {
		if len(args) >= 3 && args[1] == "--cwd" {
			cwd = args[2]
		}
		return rules.ListCatalog(cwd, rules.DefaultFactory(cfg.Paths.Home), rules.ParseSystems(cfg.Rules.Systems))
	}
	return fmt.Errorf("usage: %s rules list [--cwd DIR]", os.Args[0])
}
