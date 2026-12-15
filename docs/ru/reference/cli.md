# Справочник по CLI

Все команды, подкоманды и флаги бинарника `foxxycode` в том виде, в каком их описывает сам бинарник. Общую справку печатает `foxxycode --help`; следующие за ней разделы содержат наборы флагов тех команд, у которых они есть, в том виде, в каком их печатает `foxxycode <command> --help`. `make docs` заново генерирует эту страницу из бинарника, собранного с полным набором тегов, а `make docs-check` падает, если она перестала совпадать, поэтому здесь описано ровно то, что отвечает релизный бинарник. Man-страница и автодополнения оболочки в `packaging/` описывают тот же набор команд, и их поддерживают в актуальном виде вручную (см. [Как писать документацию](../contributing/documentation.md)).

Команды, которые печатают только однострочную подсказку по использованию (`skills`, `mcp`, `rules`, `agents`, `hooks`), покрыты общей справкой; руководства по ним - [Скилы](../features/skills.md), [MCP-серверы](../features/mcp.md), [Правила](../features/rules.md), [Субагенты](../features/subagents.md) и [Хуки](../features/hooks.md). Флаги `providers` ниже относятся к `providers login`; руководство по ним - [Конфигурация](../getting-started/configuration.md), а `sessions` описана на странице [Сессии](../features/sessions.md). Собственные команды и клавиши консоли описаны на страницах [Консоль](../surfaces/console.md), [Слэш-команды](slash-commands.md) и [Клавиатура](keyboard.md).

## Экраны справки

<!-- docsgen:cli:start -->
Help screens of a binary built with `-tags=http,ui,scheduler,memory,cli,browser,gateway,swarm,metrics`, the set the release binaries carry.

### foxxycode

```text
Usage:
  foxxycode (no arguments on a terminal: interactive console, build tag cli)
  foxxycode -c | --continue (console: continue the latest session here)
  foxxycode -p | --prompt "..." (console: one-shot prompt, print the answer;
        -p - reads the prompt from stdin, and so does a bare -p when stdin is not a terminal;
        data piped under a typed prompt is attached to it, --no-stdin leaves it out;
        the run is stored as a print run the pickers leave out, -c -p continues it,
        --ephemeral deletes it when the run ends)
  foxxycode -i | --prompt-file FILE (console: one-shot prompt read from FILE, - for stdin)
  foxxycode -h | --help
  foxxycode -v | --version
  foxxycode -t | --test-config [--config PATH] [--home DIR] (check config.yaml against
        the schema and the loader's rules, print each problem with its line and
        how to fix it, then exit; cli, acp, http and serve take the same flag)
  foxxycode --dry-run [--config PATH] [--home DIR] (check config.yaml and probe what it
        points at: paths, model servers and credentials, MCP commands, the
        Telegram token, and for http and serve the listen addresses; prints only
        the problems and a status line, add --test-config for the full report;
        exits without starting anything; cli, acp, http and serve take the same
        flag)
  foxxycode cli [flags] (interactive console TUI)
  foxxycode acp [flags] (Agent Client Protocol)
  foxxycode http [flags] (alias of serve with HTTP enabled by default)
  foxxycode desktop [flags] (Windows desktop app with embedded UI)
  foxxycode gateway [flags] (messenger gateway: Telegram etc.)
  foxxycode serve [flags] (run every subsystem enabled in config.yaml:
        the OpenAI-compatible HTTP API and web UI, the messenger gateway,
        the swarm relay, the cron scheduler)
  foxxycode serve -d | --daemon (the same, in the background under a dispatcher
        that starts it again if it dies)
  foxxycode serve install (Linux: run foxxycode serve as a systemd user service in
        ~/FoxxyCode - installs the unit when the package did not, enables and
        starts it)
  foxxycode serve uninstall (stop and disable that service and remove the unit
        that install wrote; ~/.foxxycode and ~/FoxxyCode are kept)
  foxxycode serve status | stop | restart [--home DIR]
  foxxycode serve set-password [--user NAME] [--config PATH] [--home DIR] (write the web
        UI sign-in account into config.yaml; the password is read from the
        terminal, or from stdin when it is a pipe)
  foxxycode sessions list [--cwd DIR] [--origin local|gateway|print] [--sessions-dir DIR]
  foxxycode sessions export <id> [--format md|html|json|jsonl|pdf|docx] [--out PATH] [--no-tools] [--no-thinking]
  foxxycode skills list
  foxxycode skills enable <name>
  foxxycode skills disable <name>
  foxxycode skills add <owner/repo | git-url | marketplace-url> [--project]
  foxxycode skills sync
  foxxycode skills remove <name>
  foxxycode plugin list
  foxxycode plugin marketplace add <src> | list [marketplace] | update [marketplace] | remove <marketplace | src>
  foxxycode plugin marketplace trust <marketplace | src> | untrust <marketplace | src>
  foxxycode plugin install <plugin>@<marketplace> | <owner/repo | git-url | marketplace-url>
  foxxycode plugin remove <name>
  foxxycode plugin enable <name> | disable <name>
  foxxycode providers list | login <name> [--type neuraldeep|codex|devin] [--browser] [--devin-cli] [--no-config] [--api-base URL] | logout <name> [--home DIR]
  foxxycode codex login | status | logout [--provider NAME] [--no-config] [--home DIR]  (deprecated: providers login codex)
  foxxycode rules list [--cwd DIR]
  foxxycode agents list [--cwd DIR]
  foxxycode agents trust <name> [--cwd DIR]
  foxxycode agents untrust <name> [--cwd DIR]
  foxxycode hooks list [--cwd DIR]
  foxxycode hooks trust <file> [--cwd DIR]
  foxxycode hooks untrust <file> [--cwd DIR]
  foxxycode serve [flags]                  # every enabled subsystem in one process
  foxxycode serve -d | --daemon [flags]    # the same, in the background under a dispatcher
  foxxycode serve install (Linux: install, enable and start the systemd user service in ~/FoxxyCode)
  foxxycode serve uninstall (stop, disable and remove the unit install wrote; keep user data)
  foxxycode serve status | stop | restart [--home DIR]
  foxxycode serve set-password [--user NAME] [--config PATH] [--home DIR]  # write the web UI sign-in account into config.yaml
  foxxycode mcp list [--cwd DIR]
  foxxycode mcp trust <name> [--cwd DIR] (approve a project-local MCP server)
  foxxycode mcp untrust <name> [--cwd DIR]
  foxxycode docs [list] [--lang en|ru] | search <words> [--limit N] [--lang en|ru] | show <page>[#section] [--lang en|ru] (the
        documentation built into this binary; F1 in the console, Docs in the
        web UI; without --lang it speaks the terminal's language: FOXXYCODE_LANG,
        then LC_ALL, LC_MESSAGES, LANG)
  foxxycode update [flags]
```

### foxxycode cli

```text
Usage of cli (interactive console, also the default for bare foxxycode on a terminal):
  -c	shorthand for --continue
  -config string
        path to config.yaml (FOXXYCODE_CONFIG, else <home>/config.yaml)
  -continue
        continue the most recent session in this folder (with a one-shot prompt, continue the latest print run; legacy fallback requires exactly one unmarked session, else use --session-id)
  -cwd string
        session working directory (FOXXYCODE_CWD, default process cwd)
  -dry-run
        check config.yaml and probe what it points at - paths, model servers and their credentials, listen addresses, MCP commands, the Telegram and Pachca tokens - then exit without starting anything; prints only problems and a status line (add --test-config for the full report); exit status 1 when a probe fails
  -ephemeral
        one-shot runs only: delete the run's session when the run ends, however it ends (it is stored while it runs; a crash can leave it behind, hidden like every one-shot run)
  -home string
        agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)
  -i file
        shorthand for --prompt-file
  -log-file string
        log file path (default <home>/logs/cli.log)
  -log-level string
        log level: a bare level (debug|info|warn|error), or a comma-separated spec with per-component overrides such as info,gateway.telegram=debug (default from config)
  -mcp-project-trust string
        trust policy for project-local .foxxycode/mcp.json: ask (approve each declaration), allow (start them automatically), deny (never load them); overrides mcp.project_trust (default "ask")
  -mode string
        start in this mode: agent|plan
  -model string
        select a configured model id (provider/model)
  -no-stdin
        never read stdin in a one-shot run: nothing piped is attached (for loops such as while read ...; done < list, ssh, CI runners that feed the job script on stdin)
  -p prompt
        shorthand for --prompt
  -permission-mode string
        permission mode: ask|accept_edits|bypass
  -plain
        deterministic rendering for tests: no terminal queries or protocol negotiation
  -prompt prompt
        run one prompt non-interactively, print the answer, and exit; - (or -p with no value when stdin is not a terminal) reads the prompt from stdin, and data piped under a typed prompt is attached to it
  -prompt-file file
        run one prompt read from this file (- for stdin), like -p but without passing it through the command line; data piped on stdin is attached to it
  -remote string
        connect to a remote foxxycode serve server (configured remote name, host:port, or http(s) URL)
  -remote-token string
        bearer token for --remote (default from FOXXYCODE_REMOTE_TOKEN)
  -resume
        open the session picker before starting
  -scheduler
        run the cron scheduler in this process; overrides scheduler.enable (build with -tags scheduler)
  -session-id string
        reopen or create the session under this id
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
  -skills-auto-discovery
        model-driven skill auto-discovery (load_skill tool); pass =false to disable and override config (default true)
  -t	alias of --test-config
  -test-config
        check config.yaml against the schema and the loader's rules, print every problem with its line and how to fix it, then exit without starting anything
  -theme string
        color theme: dark|light|auto (default "auto")
```

### foxxycode acp

```text
Usage of acp:
  -config string
        path to config.yaml (FOXXYCODE_CONFIG, else <home>/config.yaml or legacy search paths)
  -cwd string
        default session cwd when the client sends an empty cwd (FOXXYCODE_CWD, default process cwd)
  -debug
        enable diagnostics: forces debug log level (sets debug.enable=true)
  -dry-run
        check config.yaml and probe what it points at - paths, model servers and their credentials, listen addresses, MCP commands, the Telegram and Pachca tokens - then exit without starting anything; prints only problems and a status line (add --test-config for the full report); exit status 1 when a probe fails
  -home string
        agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)
  -log-file string
        log file path when output includes file (default from config)
  -log-format string
        text|json (default from config)
  -log-level string
        debug|info|warn|error (default from config)
  -log-output string
        stdout|stderr|file|both (default from config)
  -mcp-project-trust string
        trust policy for project-local .foxxycode/mcp.json: ask (approve each declaration), allow (start them automatically), deny (never load them); overrides mcp.project_trust (default "ask")
  -plan-no-self-run
        forbid the model from leaving plan mode itself (hides plan_exit, refuses tools outside the plan allowlist); overrides tools.plan_no_self_run
  -remote string
        serve ACP against a remote foxxycode http server (configured remote name, host:port, or http(s) URL)
  -remote-token string
        bearer token for --remote (default from FOXXYCODE_REMOTE_TOKEN)
  -scheduler-enabled
        set scheduler.enable=true in this process (build with -tags scheduler)
  -session-id string
        if snapshots exist under this id, session/new restores them once (CLI UX); otherwise a new bundle uses this folder name
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
  -skills-auto-discovery
        model-driven skill auto-discovery (load_skill tool); pass =false to disable and override config (default true)
  -t	alias of --test-config
  -test-config
        check config.yaml against the schema and the loader's rules, print every problem with its line and how to fix it, then exit without starting anything
```

### foxxycode http

```text
Usage of http (like serve, with the HTTP API enabled by default):
  -H string
        bind address for the HTTP API (default httpserver.host, else 0.0.0.0)
  -P string
        listen port for the HTTP API (default httpserver.port, else 12345)
  -auth-token string
        bearer token required on /v1/* and /foxxycode/* (else FOXXYCODE_HTTP_TOKEN, else httpserver.auth_token). Empty = no auth
  -config string
        path to config.yaml (FOXXYCODE_CONFIG, else <home>/config.yaml or legacy search paths)
  -cwd string
        default session cwd when a client omits it (FOXXYCODE_CWD, default process cwd)
  -d	alias of --daemon
  -daemon foxxycode serve status|stop|restart
        run in the background under a dispatcher that restarts the process if it dies (see foxxycode serve status|stop|restart)
  -debug
        enable diagnostics (sets debug.enable=true)
  -dry-run
        check config.yaml and probe what it points at - paths, model servers and their credentials, listen addresses, MCP commands, the Telegram and Pachca tokens - then exit without starting anything; prints only problems and a status line (add --test-config for the full report); exit status 1 when a probe fails
  -gateway
        run the Telegram bot; overrides gateways.telegram.enable (the Pachca bot follows gateways.pachca.enable)
  -home string
        agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)
  -host string
        alias of -H
  -http
        run the HTTP API in this process; overrides httpserver.enable (default true)
  -log-file string
        log file path when output includes file (default from config)
  -log-format string
        text|json (default from config)
  -log-level string
        log level: a bare level (debug|info|warn|error), or a comma-separated spec with per-component overrides such as info,gateway.telegram=debug (default from config)
  -log-output string
        stdout|stderr|file|both (default from config)
  -mcp-project-trust string
        trust policy for project-local .foxxycode/mcp.json: ask (approve each declaration), allow (start them automatically), deny (never load them); overrides mcp.project_trust (default "ask")
  -plan-no-self-run
        forbid the model from leaving plan mode itself; overrides tools.plan_no_self_run
  -port string
        alias of -P
  -scheduler
        run the cron scheduler; overrides scheduler.enable
  -scheduler-enabled
        enable the cron scheduler (legacy alias for --scheduler)
  -session-id string
        optional session id for new sessions (folder name)
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
  -skills-auto-discovery
        model-driven skill auto-discovery (load_skill tool); pass =false to disable and override config (default true)
  -swarm
        run the swarm relay; overrides swarm.enable
  -swarm-allow-insecure
        permit binding the relay off loopback without a client token
  -swarm-auth-token string
        bearer token clients must present to the relay (else FOXXYCODE_SWARM_TOKEN, else swarm.auth_token)
  -swarm-host string
        bind address for the swarm relay (default swarm.host, else 0.0.0.0)
  -swarm-pairing-token string
        credential nodes must present to register (else FOXXYCODE_SWARM_PAIRING_TOKEN, else swarm.pairing_tokens)
  -swarm-port string
        listen port for the swarm relay (default swarm.port, else 12346)
  -t	alias of --test-config
  -test-config
        check config.yaml against the schema and the loader's rules, print every problem with its line and how to fix it, then exit without starting anything
```

### foxxycode serve

```text
Usage of serve (runs every subsystem enabled in config.yaml):
  -H string
        bind address for the HTTP API (default httpserver.host, else 127.0.0.1)
  -P string
        listen port for the HTTP API (default httpserver.port, else 12345)
  -auth-token string
        bearer token required on /v1/* and /foxxycode/* (else FOXXYCODE_HTTP_TOKEN, else httpserver.auth_token). Empty = no auth
  -config string
        path to config.yaml (FOXXYCODE_CONFIG, else <home>/config.yaml or legacy search paths)
  -cwd string
        default session cwd when a client omits it (FOXXYCODE_CWD, default process cwd)
  -d	alias of --daemon
  -daemon foxxycode serve status|stop|restart
        run in the background under a dispatcher that restarts the process if it dies (see foxxycode serve status|stop|restart)
  -dry-run
        check config.yaml and probe what it points at - paths, model servers and their credentials, listen addresses, MCP commands, the Telegram and Pachca tokens - then exit without starting anything; prints only problems and a status line (add --test-config for the full report); exit status 1 when a probe fails
  -gateway
        run the Telegram bot; overrides gateways.telegram.enable (the Pachca bot follows gateways.pachca.enable)
  -home string
        agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)
  -host string
        alias of -H
  -http
        run the HTTP API in this process; overrides httpserver.enable (default true)
  -log-file string
        log file path when output includes file (default from config)
  -log-format string
        text|json (default from config)
  -log-level string
        log level: a bare level (debug|info|warn|error), or a comma-separated spec with per-component overrides such as info,gateway.telegram=debug (default from config)
  -log-output string
        stdout|stderr|file|both (default from config)
  -mcp-project-trust string
        trust policy for project-local .foxxycode/mcp.json: ask (approve each declaration), allow (start them automatically), deny (never load them); overrides mcp.project_trust (default "ask")
  -port string
        alias of -P
  -scheduler
        run the cron scheduler; overrides scheduler.enable
  -session-id string
        optional session id for new sessions (folder name)
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
  -skills-auto-discovery
        model-driven skill auto-discovery (load_skill tool); pass =false to disable and override config (default true)
  -swarm
        run the swarm relay; overrides swarm.enable
  -swarm-allow-insecure
        permit binding the relay off loopback without a client token
  -swarm-auth-token string
        bearer token clients must present to the relay (else FOXXYCODE_SWARM_TOKEN, else swarm.auth_token)
  -swarm-host string
        bind address for the swarm relay (default swarm.host, else 0.0.0.0)
  -swarm-pairing-token string
        credential nodes must present to register (else FOXXYCODE_SWARM_PAIRING_TOKEN, else swarm.pairing_tokens)
  -swarm-port string
        listen port for the swarm relay (default swarm.port, else 12346)
  -t	alias of --test-config
  -test-config
        check config.yaml against the schema and the loader's rules, print every problem with its line and how to fix it, then exit without starting anything
```

### foxxycode serve install

```text
Usage: foxxycode serve install (check ~/.foxxycode/config.yaml, install the systemd user unit for this binary when the package did not, enable foxxycode.service and start it working in ~/FoxxyCode)
```

### foxxycode serve uninstall

```text
Usage: foxxycode serve uninstall (stop and disable foxxycode.service and remove the unit that install wrote; ~/.foxxycode and ~/FoxxyCode are kept)
```

### foxxycode serve status | stop | restart

```text
Usage of serve status:
  -home string
        agent state directory (FOXXYCODE_HOME, default ~/.foxxycode)
```

### foxxycode sessions list

```text
Usage of sessions list:
  -cwd string
        only list sessions saved with this cwd (absolute)
  -origin string
        only list the sessions of one surface: local, gateway or print (one-shot runs); empty lists every one, print runs included
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
```

### foxxycode sessions export

```text
usage: foxxycode sessions export <session-id> [--format md|html|json|jsonl|pdf|docx] [--out <path>] [--no-tools] [--no-thinking] [--sessions-dir <path>]
  -format string
        export format: md, html, json, jsonl, pdf, docx (default: from a file --out extension; md when --out is omitted or names a directory)
  -no-thinking
        leave out the model's reasoning
  -no-tools
        leave out tool calls and their results
  -out string
        output file or directory (default: the current directory)
  -sessions-dir string
        sessions root (empty uses config sessions.dir or ~/.foxxycode/sessions)
```

### foxxycode providers

```text
Usage of providers:
  -api-base string
        neuraldeep: API endpoint to sign in against, one of https://api.neuraldeep.ru/v1, https://api.neuraldeep.tech/v1 (default: the provider's api_base, else the first)
  -browser
        neuraldeep: sign in through a loopback browser callback instead of the device flow
  -device
        neuraldeep: the device flow, which is the default (accepted for compatibility)
  -devin-cli
        devin: use credentials from the Devin CLI instead of browser sign-in
  -home string
        override FOXXYCODE_HOME
  -no-config
        login: do not add the provider and its models to config.yaml after login
  -type string
        login: type of a provider config.yaml does not list yet (neuraldeep, codex or devin), so another profile of a type is created by signing it in
flag: help requested
```

### foxxycode plugin

```text
plugin commands:
  plugin marketplace add <owner/repo|url>     add a marketplace and read its plugin list (installs nothing)
  plugin marketplace list [<marketplace>]     list marketplaces and sources, or the plugins of one marketplace
  plugin marketplace update [<marketplace>]   refresh marketplaces and what is installed from them (alias: sync)
  plugin marketplace remove <marketplace>     remove a marketplace or a source
  plugin marketplace trust <marketplace>      approve a project marketplace or source for this workspace (terminal only)
  plugin marketplace untrust <marketplace>    withdraw that approval
  plugin install <plugin>@<marketplace>       install one plugin of an added marketplace
  plugin install <owner/repo|url>             install every skill a source publishes and keep them in sync
  plugin remove <name>                        remove an installed skill
  plugin enable <name>                        enable a skill
  plugin disable <name>                       disable a skill
  plugin list                                 list installed skills with versions
```

### foxxycode update

```text
Usage of update:
  -check
        report whether a newer release exists and exit
  -no-notes
        do not print what changed after the update (also FOXXYCODE_UPDATE_NOTES=0)
  -no-restart
        Windows only: install the update but do not start FoxxyCode again
  -repo string
        GitHub repository owner/name for releases (default "hijera/foxxy-agent")
  -version string
        install a specific release tag (X.Y.Z) instead of latest
  -y	install without confirmation
  -yes
        install without confirmation (same as -y)

Downloads release assets from https://github.com/hijera/foxxy-agent/releases
```
<!-- docsgen:cli:end -->

<!-- docsgen:source sha256=f976839f5adcb0a7 -->
