<p align="center">
  <a href="README.md">Русский</a> | <strong>English</strong>
</p>

<p align="center">
  <a href="https://go.dev/doc/go1.26"><img src="https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/hijera/foxxy-agent" alt="MIT License" /></a>
  <a href="https://github.com/hijera/foxxy-agent/actions/workflows/tests-on-pr.yaml"><img src="https://github.com/hijera/foxxy-agent/actions/workflows/tests-on-pr.yaml/badge.svg" alt="Tests on PR" /></a>
  <a href="https://agentclientprotocol.com/"><img src="https://img.shields.io/badge/ACP-harness-9333EA" alt="ACP harness" /></a>
  <img src="https://img.shields.io/badge/distroless%20ready-252525" alt="distroless-ready" />
  <img src="https://img.shields.io/badge/single%20binary-252525" alt="single binary" />
</p>

<h1 align="center">FoxxyCode Agent</h1>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/foxxy-agent-logo-dark.svg" />
    <img src=".github/foxxy-agent-logo.svg" alt="FoxxyCode Agent" width="240" />
  </picture>
</p>

<p align="center">
  <strong>Run a full general purpose agent from one static Go binary.</strong><br />
  ReAct, filesystem and shell tools, MCP, Skills, optional OpenAI-compatible API with an embedded UI, scheduler, and long-term memory.<br />
  An IDE-friendly fork that is easy to adapt to your editor of choice.
</p>

<p align="center">
  <a href="https://hijera.github.io/foxxy-agent/?lang=en"><strong>Website</strong></a> - downloads, screenshots, <a href="https://hijera.github.io/foxxy-agent/compare/?lang=en">comparison</a>, <a href="https://hijera.github.io/foxxy-agent/changelog/?lang=en">changelog</a>
</p>

> **FoxxyCode (the `foxxy-agent` repository) is based on [coddy-agent](https://github.com/coddy-project/coddy-agent)** by the Coddy project (MIT).
> This fork keeps the upstream architecture and stays merge-compatible with it, while rebranding the
> distribution (repository, binary name, releases) and focusing on easy IDE adaptation.

**What FoxxyCode adds over coddy-agent** (see [full list](docs/getting-started/foxxycode-and-coddy.md)):

- **Native desktop window (WebView2)** with desktop notifications, an audio chime, and a first-run guided tour
- **Deep IDE integration** - open-files context (`<foxxycode_ide_context>`), terminal tracking (`@terminal`), file drag-drop mentions, project folder picker, `.vscode`/`.idea` project metadata, and native IntelliJ inline diffs
- **Interactive browser tool** - drives real Chrome via chromedp with keyboard input, waits, tabs, dialogs, network mocks and storage writes, and returns screenshots to the model; shipped in the full builds (`browser` tag) and off by default until `browser.enable` is set - see [browser tool](docs/features/browser-tool.md)
- **Automatic context compaction** - auto-summarizes long conversations (on by default)
- **Russian settings i18n** and a full `foxxyCode` rebrand of the distribution

![Initial picture](docs/assets/foxxycode1.png)



FoxxyCode is a distroless-friendly **harness**: drop it into minimal images (`scratch`, `distroless`, read-only workspaces) without a full OS shell. The harness layer (ACP RPC, sessions, prompts, providers) stays the same if you tighten the toolset or drive it from automation instead of an IDE. The design also targets **container fleets** - many FoxxyCode instances in Docker (orchestrator-defined limits, read-only rootfs, mounted workspace) with **full control of each container**, similar in spirit to agent OS / swarm-style agents, not a single shared chat pool.

## Contents

- [Features](#features)
- [Quick start](#quick-start)
  - [Install](#install)
  - [Other installation methods](#other-installation-methods)
  - [Build tags](#build-tags)
  - [Docker](#docker)
  - [Paths (`FOXXYCODE_HOME`, `FOXXYCODE_CWD`)](#paths-foxxycode_home-foxxycode_cwd)
  - [Configuration](#configuration)
- [How to update](#how-to-update)
- [Operating modes](#operating-modes)
- [Editor and IDE integration](#editor-and-ide-integration)
- [Rules](#rules)
- [Skills](#skills)
- [MCP server integration](#mcp-server-integration)
- [Messenger gateway](#messenger-gateway)
- [Configuration (reference)](#configuration-1)
- [Architecture](#architecture)
- [Documentation](#documentation)
- [Examples (ACP over stdio)](#examples-acp-over-stdio)
- [Persistent sessions](#persistent-sessions)
- [Development](#development)
- [Which build is for whom](#which-build-is-for-whom)
- [License](#license)

## Features

- **Harness-first** - ACP server, session lifecycle, prompts, LLM backends, MCP merge, distroless-ready binary
- **ReAct loop** - LLM alternates between reasoning, acting (tool calls), and observing results (coding-agent persona out of the box)
- **Five operating modes** - `agent` (full tool access), `plan` (planning without implementation), `docs` (guarded Markdown documentation), `ask` (read-only answers and investigation), and `debug` (systematic root-cause diagnosis before a fix)
- **Rules** - reads the first populated project rules root: FoxxyCode, its legacy roots, **`.agents/rules/`**, Cursor, Claude Code or Codex. Nested **`AGENTS.md`** ([agents.md](https://agents.md/)) files are read on demand for the folders a tool enters; your own **`~/.foxxycode/AGENTS.md`**, **`~/.foxxycode/DESIGN.md`** and **`~/.foxxycode/rules/`** apply in every workspace - see [Rules and instructions](docs/features/rules.md)
- **Mandatory instructions** - `AGENTS.md` and `DESIGN.md` from the agent home, workspace root and nested folders apply independently of rules settings and prompt templates; `instructions.files` appends other documents - see [Rules and instructions](docs/features/rules.md)
- **Skills** - slash commands and **`SKILL.md`** packs from four always-read folders (**`~/.agents/skills`**, **`${CWD}/.agents/skills`**, **`~/.foxxycode/skills`**, **`${CWD}/.foxxycode/skills`**), followed by additive **`skills.dirs`** (later dirs override earlier), installable from any repository or marketplace with version tracking (**`marketplaces.json`**, project trust, **`/plugin`**, Settings → Skills) - see [Skills](docs/features/skills.md)
- **Hooks** - your own commands at lifecycle points of a session: a `PreToolUse` hook can deny a tool call whatever the permission mode, approve it past the prompt, rewrite its arguments or add context; `PostToolUse` / `PostToolUseFailure` see the result; `UserPromptSubmit`, `Stop`, `SessionStart`, `PreCompact` / `PostCompact`, `SubagentStart` / `SubagentStop` and `Notification` cover the rest of the turn. Definitions are JSON files in Claude Code's shape (**`~/.foxxycode/hooks.json`**, the workspace's **`.foxxycode/hooks.json`** and **`.claude/settings*.json`**); a file found inside the workspace runs nothing until it is approved there (**`foxxycode hooks trust <file>`**) - see [Hooks](docs/features/hooks.md)
- **Session export** - the built-in `/export [md|html|json|jsonl|pdf|docx] [path]` writes the conversation to a file in the workspace, and the panel's download button renders the same document; `--no-tools` / `--no-thinking` trim it (the panel exports the conversation alone by default, the command keeps the tool calls) - see [Session export](docs/features/session-export.md)
- **MCP server integration** - connect any MCP server for additional tools
- **Web UI sign-in** - a server on a network closes with a password for the browser (**`foxxycode serve set-password`**, or **`FOXXYCODE_HTTP_USER`** / **`FOXXYCODE_HTTP_PASSWORD`** in **`~/.foxxycode/.env`**) and a bearer token for API clients; the plugin panels and the desktop window on the same machine never meet the form ([Remote mode](docs/operate/remote.md#the-sign-in-form))
- **Multi-provider LLM** - OpenAI, Anthropic, Ollama, any OpenAI-compatible API; **`POST /v1/chat/completions`** itself streams the strict OpenAI contract, so FoxxyCode works as a model in VS Code Copilot ([tutorial](docs/tutorials/foxxycode-as-a-model-in-vs-code.md))
- **Devin** - sign in through the browser or reuse `devin auth login`, then select model families and reasoning levels; see [Devin](docs/features/devin.md).
- **Works behind a corporate proxy** - with no proxy set on the provider or in the environment, the Windows system proxy applies, PAC script and automatic detection (WPAD) included; the proxy field in Settings hides the password, and its **…** button builds the address from host, port, login and a password with any characters - see [Working behind a proxy](docs/operate/proxy.md)
- **Multimodal / file attachments** - attach images and files via the composer (📎) when `multimodal: true` in the model config; assets saved to `~/.foxxycode/sessions/<id>/assets/` and injected into the agent context; file chips displayed in the user bubble
- **Background tasks** - `run_command` can detach from the turn (`background: true` plus the model's own `expected_seconds` estimate); `background_list` / `background_output` / `background_wait` / `background_stop` collect the result later, the **Background tasks** panel shows what is still running, and the permission dialog can widen a grant to a whole program (`curl`, `git status`) so a series of similar calls asks once - see [Background tasks](docs/features/background-tasks.md)
- **Message queue** - steer a running turn or send a separate prompt after its answer, including attached images. Choose a default on first use; Tab switches the mode for one submission. Every browser, editor panel and console (`/queue`) shares the same queue - see [Message queue](docs/features/message-queue.md)
- **Subagents** - the model delegates a bounded, self-contained task to a child agent with its own context window and session (`spawn_agent`, foreground or detached); definitions are markdown files with YAML frontmatter under **`~/.agents/agents`**, **`.agents/agents`**, **`~/.foxxycode/agents`** and **`.foxxycode/agents`**, plus **`subagents.dirs`** (**`.claude/agents`** requires an explicit entry there), two built-ins (**`general`**, **`explore`**) ship embedded, project files need a one-time approval (**`foxxycode agents trust <name>`**), tools and permission mode can only narrow, and every run is a background task with a read-only child transcript reachable from the **Tasks** panel - see [Subagents](docs/features/subagents.md)
- **Session goal** - `/goal <objective>` keeps the agent working until a second model judges the tool evidence sufficient and a read-only verifier confirms the result in the files; a watchdog cuts stalled or looping turns, and the goal is visible in the web UI and console - see [Session goal and supervisor](docs/features/session-supervisor.md)
- **Transcript export** - any session downloads as **PDF**, **DOCX**, **HTML**, or **JSON**. Markdown in the messages is really rendered: tables, syntax-highlighted code, nested and task lists, blockquotes, links that stay clickable, and images from the session's own `assets/`; a remote `http(s)` image is deliberately never fetched at export time. Editor panels that cannot accept a download get a separate route that writes the document to disk and reveals it in the OS file manager - see [HTTP API](docs/reference/http-api.md)
- **Diagrams and formulas** - Mermaid and SVG fences render as pictures and LaTeX as formulas in the web UI and Telegram Mini App. Source remains one click away and downloads as MMD/SVG, diagrams follow the active theme, and Mermaid/KaTeX load only when needed - see [Diagrams and formulas](docs/surfaces/web-ui.md#diagrams-and-formulas)
- **Project scheduler jobs** - jobs in `<workspace>/.foxxycode/scheduler` travel with the repository alongside personal jobs in `${FOXXYCODE_HOME}/scheduler`. Cron and manual runs require approval of the exact job file, and the legacy `scheduler.dir` is migrated automatically - see [Scheduler](docs/operate/scheduler.md#project-jobs-and-trust)
- **Reasoning level** - for reasoning models (gpt-5, o-series, gpt-oss, qwen3, Claude thinking models) a composer dropdown picks the effort level (`minimal`/`low`/`medium`/`high`), mapped to OpenAI `reasoning_effort` or Anthropic extended-thinking `budget_tokens`; levels auto-detect from the model id and are configurable per model — see [Configuration](docs/getting-started/configuration.md)
- **Agent self-configuration** - the agent can change FoxxyCode's own configuration on request, but never behind your back: `config_get` reads a dotted path (secrets come back as `<redacted>`), `config_set` **stages** uci-style commands (`set`, `add_list`, `del_list`, `delete`) without touching the file, `config_changes` shows what is staged, `config_commit` applies the batch in one transaction - schema-validated, snapshotted to `config.yaml.prev`, hot-reloading skills, rules, tools and MCP policy, and always behind a permission dialog - while `config_revert` and `config_rollback` undo the staged or the applied batch. The bundled `/configure-foxxycode` skill teaches the syntax - see [Configuration reference](docs/reference/config.md#agent-self-configuration)
- **Improve prompt** - a wand button on the composer's context row rewrites the draft through the model (`POST /foxxycode/enhance-prompt`); **Ctrl+Z** restores the original and a failure leaves the draft untouched - see [Embedded UI](docs/surfaces/web-ui.md)
- **ACP protocol** - FoxxyCode is an **ACP server** (`foxxycode acp`); pair it with editors or scripts that implement an ACP client (see [Editor and IDE integration](#editor-and-ide-integration))
- **SSH remote execution** - built-in `ssh_run_command` tool runs commands on remote hosts over pure-Go SSH (no external binary); authenticates via SSH agent (`SSH_AUTH_SOCK`) or `~/.ssh` key files — see [Configuration](docs/getting-started/configuration.md#ssh-remote-execution)
- **Subversion support at the git level** - when an SVN working copy is detected, an SVN chip appears next to the git chip (branch `trunk` / `branches/<name>` plus revision): switch the branch in place (`svn switch`) or check it out into its own branch folder. The agent drives Subversion through dedicated `svn_info`, `svn_status`, `svn_diff`, `svn_log`, `svn_list`, `svn_add`, `svn_revert`, `svn_resolve`, `svn_update`, `svn_commit`, `svn_switch`, `svn_merge`, `svn_checkout` tools; the mutating ones ask for permission. Git and svn detection are independent, so an SVN branch folder that also holds a git repository works with both. Switchable off in the settings (`vcs.svn.enable`); with no svn client installed everything stays hidden — see [Configuration](docs/reference/config.md#vcs)
- **Messenger gateway** - optional Telegram bot adapter (`-tags gateway.telegram`); per-user sessions, group isolation modes, admin ACL; extensible to Discord, Slack, etc. — see [Messenger Gateway](docs/surfaces/gateway.md)

## Editor and IDE integration

FoxxyCode is an **ACP server** (`foxxycode acp`). **Obsidian**, **VS Code**, **Zed**, scripts, and the bundled **`foxxycode http`** UI are clients that share the same **`FOXXYCODE_HOME`** sessions when configured with the same home directory.

Configure clients with the **absolute path** to the binary rather than relying on `PATH` — some harnesses spawn the agent via `cmd /c` or `sh -c` without the user `PATH` (on Windows: `%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe`; see [`docs/getting-started/install.md`](docs/getting-started/install.md#windows)).

Protocol details: **`docs/reference/acp-protocol.md`**. Harness examples: **`examples/acp/`**.

## Quick Start

### Install

**Build from source** (recommended - see prerequisites under "Other installation methods"):

```bash
git clone https://github.com/hijera/foxxy-agent
cd foxxy-agent
make build TAGS="http ui scheduler memory miniapps cli browser gateway swarm"
make install   # copies build/foxxycode to ~/.local/bin or /usr/local/bin
```

On **Windows** (or without GNU Make), use the interactive wizard instead:
**`python scripts/build.py`** — Russian console menus for CLI binary, IntelliJ plugin, VS Code VSIX,
build tags, and cross-platform targets. See **[`docs/contributing/build.md`](docs/contributing/build.md#interactive-build-wizard)**.

**Linux** - every release publishes a **`.deb`** and an **`.rpm`** for x86_64 and arm64, so FoxxyCode installs and removes the way the rest of the system does, man page and shell completions included:

```bash
curl -fsSLO https://github.com/hijera/foxxy-agent/releases/latest/download/foxxycode_0.2.63_linux_amd64.deb
sudo apt-get install ./foxxycode_0.2.63_linux_amd64.deb   # or: sudo dnf install ./...rpm
```

**macOS** - the Homebrew cask from the same release:

```bash
brew install --cask https://github.com/hijera/foxxy-agent/releases/latest/download/foxxycode.rb
```

Or download an archive for your platform from **[GitHub Releases](https://github.com/hijera/foxxy-agent/releases)** and put the **`foxxycode`** binary on **`PATH`**. Every method is in **[`docs/getting-started/install.md`](docs/getting-started/install.md)**.

Bootstrap the config: **`mkdir -p ~/.foxxycode && cp config.example.yaml ~/.foxxycode/config.yaml`**.

> **Windows.** Put the binary at `%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe`; config and sessions live under `%USERPROFILE%\.foxxycode\` (use `$env:USERPROFILE`, not `$HOME`). A terminal open during install does not see the updated `PATH` — open a new one or refresh it in place. Details: [`docs/getting-started/install.md`](docs/getting-started/install.md#windows).

Then set a provider key in **`~/.foxxycode/config.yaml`** (or **`OPENAI_API_KEY`** in the environment) and run **`foxxycode http`** for the UI, or **`foxxycode acp`** for an editor client.

**Docker** - same full binary in **`ghcr.io/hijera/foxxy-agent`**: **`docker compose up -d`** (see [Docker](#docker)).

Upgrade later with **`foxxycode update -y`** ([How to update](#how-to-update)).

<a id="other-installation-methods"></a>
<details>
<summary><strong>Other installation methods</strong> (build from source, Go install, manual)</summary>

**Prerequisites for building**

- **Go** - same minor version as [`go.mod`](go.mod) (currently **1.25**).
- **Git** - used by the Makefile for the embedded version string.
- **Node.js / npm** - only if you build with **`http`** and **`ui`** (the Makefile runs **`ui-build`** for embedded assets).

**Install with Go (lean module default, no `http` / UI tags)**

```bash
go install github.com/hijera/foxxycode-agent/cmd/foxxycode@latest
```

Note: `go install` names the binary after the package directory (**`foxxycode`**). For **`foxxycode http`**, the bundled SPA, scheduler, and memory, use a **release archive** or **build from source** (see [Install](#install)).

**Manual `go build`**

When **`TAGS`** includes **`http`** and **`ui`**, run **`make ui-build`** first.

```bash
make ui-build
VERSION="$(make -s print-version)"
go build -tags=http,ui,scheduler,memory,miniapps,cli \
  -ldflags "-X github.com/hijera/foxxycode-agent/internal/version.Version=${VERSION}" \
  -o build/foxxycode \
  ./cmd/foxxycode/
```

Lean **ACP-only** binary: **`make build`** (no **`http`** / UI / scheduler / memory tags).

**Windows desktop app** (WebView2 GUI, double-click **`foxxycode-desktop.exe`**):

```bash
make build-desktop
```

The desktop app opens projects as folders: the project pill in the chat header opens the native Windows folder dialog, new chats run in the chosen folder, and recently opened projects are kept in `~/.foxxycode/projects.json` (**`GET/PUT /foxxycode/project`**, **`GET /foxxycode/projects/recent`**). Without an explicit **`-cwd`**, the last opened project is restored on start.

Build reference: **[`docs/contributing/build.md`](docs/contributing/build.md)**.

</details>

**`foxxycode -v`** prints the embedded version. **`foxxycode acp --help`** lists ACP flags (**`--home`**, **`--cwd`**, **`--config`**, etc.).

### Build tags

Use **`Makefile`** variable **`TAGS`** with **spaces** (**`make build TAGS="http ui scheduler memory miniapps cli browser gateway swarm"`**). **`go build`** uses **commas** (**`-tags=http,ui,scheduler,memory,miniapps`**).

| Tag | Enables | Docs |
|-----|---------|------|
| **`memory`** | Long-term memory copilot (**`memory.enable`** in YAML); with **`http`**, session memory REST under **`/foxxycode/sessions/{id}/memory/*`** | [`external/memory/README.md`](external/memory/README.md) |
| **`http`** | **`foxxycode http`**, REST gateway, **`/docs`**, **`/openapi.yaml`** | [`docs/reference/http-api.md`](docs/reference/http-api.md) |
| **`ui`** | Embedded SPA on **`/`** (needs **`http`**) | [`docs/surfaces/web-ui.md`](docs/surfaces/web-ui.md), [`DESIGN.md`](DESIGN.md) |
| **`scheduler`** | Scheduler daemon and **`foxxycode_scheduler_*`** tools; with **`http`**, **`/foxxycode/scheduler`** REST | [`docs/operate/scheduler.md`](docs/operate/scheduler.md), [`external/scheduler/README.md`](external/scheduler/README.md) |
| **`miniapps`** | Mini Assistants: versioned workflows distilled from successful tool-backed sessions; with **`http`** and **`ui`**, authoring, catalog, and runner surfaces | [`docs/features/mini-apps.md`](docs/features/mini-apps.md), [`docs/reference/http-api.md`](docs/reference/http-api.md#mini-assistants-rest--tagshttpminiapps) |
| **`browser`** | Interactive browser tools (**`foxxycode_browser_*`**: navigate/click/fill/press_key/wait_for/tabs/handle_dialog/network/route/storage_set) driving a local Chrome/Chromium via chromedp; the model sees page screenshots (**`browser.enable`** in YAML) | [`docs/features/browser-tool.md`](docs/features/browser-tool.md) |
| **`cli`** | Interactive console TUI — bare **`foxxycode`** on a terminal (or **`foxxycode cli`**): chat with streaming, tool boxes, permission modals, **`!!<command>`** to run a shell command locally that the agent never sees; **`foxxycode -c`** continues the latest session, **`foxxycode -p "..."`** runs one prompt non-interactively; **`git diff | foxxycode -p "review"`** attaches piped data and **`foxxycode -i brief.md`** reads a prompt file, **`--remote <name|host:port|url>`** (+ `--remote-token` / `FOXXYCODE_REMOTE_TOKEN`) drives a remote `foxxycode http` server — the same flags work on `foxxycode acp`. Visual design inspired by the [pi coding agent](https://github.com/badlogic/pi-mono) TUI (MIT, Mario Zechner) | [`docs/surfaces/console.md`](docs/surfaces/console.md) |
| **`gateway.telegram`** | Telegram bot adapter — **`foxxycode gateway`** subcommand, per-user sessions, access control | [`docs/surfaces/gateway.md`](docs/surfaces/gateway.md) |
| **`gateway`** | All messenger adapters (superset of `gateway.telegram`; add Discord/Slack without changing the core) | [`docs/surfaces/gateway.md`](docs/surfaces/gateway.md) |
| **`swarm`** | Swarm relay: nodes register into it and relays chain into each other. Run it with **`foxxycode serve`** and **`swarm.enable: true`**; the **`swarm.join`** list is honoured by any build, which is what makes an ordinary agent reachable through a relay | [`docs/operate/swarm.md`](docs/operate/swarm.md) |
| **`desktop`** | Windows WebView2 desktop app (**`foxxycode desktop`** / **`foxxycode-desktop.exe`**; needs **`http`**, **`ui`**, Windows) | [`docs/contributing/build.md`](docs/contributing/build.md#desktop-windows-webview2) |

Extended narrative and Docker alignment - **[docs/contributing/build.md](docs/contributing/build.md)**.

### Docker

Release images are published on **[GitHub Container Registry](https://github.com/hijera/foxxy-agent/pkgs/container/foxxy-agent)** as **`ghcr.io/hijera/foxxy-agent`** (tags such as **`latest`** and **`X.Y.Z`**, **linux/amd64** and **linux/arm64**). Each SemVer git tag also gets **GitHub Release** archives (Linux, Windows, macOS Intel and Apple Silicon) - see **[docs/contributing/build.md](docs/contributing/build.md#release-binaries-ci)**. The published image is built with **`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`miniapps`**, **`cli`**, **`browser`**, **`gateway`** and **`swarm`** - the same feature set as **`make build TAGS="http ui scheduler memory miniapps cli browser gateway swarm"`**, so the default command (**`serve`**) runs whichever subsystems the mounted **`config.yaml`** enables, see **[docs/getting-started/docker.md](docs/getting-started/docker.md)**.

**1. Config and workspace** (from the repo root, or any directory where you keep **`config.yaml`**):

```bash
cp config.example.yaml config.yaml
mkdir -p workspace foxxycode_home
# Edit config.yaml: at least one provider api_key (or rely on OPENAI_API_KEY etc. in compose)
```

**2. Start with Compose** (pull published image, no local build):

```bash
docker compose pull
docker compose up -d
```

To **build the image locally** instead, use **`docker-compose.dev.yml`**: **`docker compose -f docker-compose.dev.yml up -d --build`**.

**3. Open the bundled UI** in a browser on the host:

```text
http://127.0.0.1:12345/
```

The SPA is served on **`GET /`** by **`foxxycode http`**. Pick a **model** in the composer (YAML backends from **`GET /v1/models`**), choose **agent**, **plan**, **docs**, **ask**, or **debug** mode, then send a message - the UI creates a session and streams the reply via **`POST /v1/responses`**. Agent files and shell tools use the mounted workspace (**`./workspace`** → **`/workspace`** in the container). Live YAML editing: **`http://127.0.0.1:12345/#/settings`**.

Sanity check without a browser: **`curl -sS http://127.0.0.1:12345/v1/models | head`**.

There is **no login** on the HTTP surface - expose port **12345** only on trusted networks. Full compose options, volumes, and CI image tags: **[docs/getting-started/docker.md](docs/getting-started/docker.md)**. Smoke script: **`examples/httpserver/docker.sh`**.

### Paths (`FOXXYCODE_HOME`, `FOXXYCODE_CWD`)

- **`FOXXYCODE_HOME`** (or **`foxxycode acp --home`**) is the agent state directory. Default **`~/.foxxycode`**. The process creates **`sessions/`** and **`skills/`** under it. Config defaults to **`$FOXXYCODE_HOME/config.yaml`**.
- **`FOXXYCODE_CWD`** (or **`foxxycode acp --cwd`**) is the default session working directory when `session/new` sends an empty **`cwd`**. Default is the process current directory at startup. Editors that pass a path in **`session/new`** use that path instead.

### Configuration

**`FOXXYCODE_HOME`** defaults to **`~/.foxxycode`**. Unless you set **`FOXXYCODE_CONFIG`** or pass **`--config`**, the primary config file is **`config.yaml`** at **`$FOXXYCODE_HOME/config.yaml`**.

Copy the example and edit it:

```bash
mkdir -p ~/.foxxycode && cp config.example.yaml ~/.foxxycode/config.yaml
```

If **`$FOXXYCODE_HOME/config.yaml`** is absent, the loader may use **`config.yaml`** in the process working directory (useful when running from a repository clone). See **`docs/getting-started/configuration.md`**.

**Providers and models**

- **`providers`** - named backends (**`type`**: **`openai`** for OpenAI and OpenAI-compatible HTTP APIs, **`anthropic`** for Anthropic, **`neuraldeep`** for NeuralDeep at either of its two official endpoints, selected with **`api_base`**, **`codex`** for ChatGPT OAuth through the official Codex backend). Each **`name`** must be ASCII letters, digits, hyphen, or underscore, starting with a letter (it becomes the prefix in model ids). API-key providers accept **`api_key`** (literal, **`${ENV}`** expanded when the file loads, or empty to read **`NAME_API_KEY`** from the environment at LLM call time, with **`NAME`** derived from **`providers[].name`** in uppercase and hyphens mapped to underscores) and optionally **`api_base`**. For **`codex`**, use **Sign In with ChatGPT** in the bundled web UI or **`foxxycode providers login codex`** in a terminal (**`foxxycode codex login`** remains a deprecated alias that prints a warning); `api_key` and `api_base` are ignored and credentials live under **`$FOXXYCODE_HOME/providers/<name>/`**. The terminal login also adds the provider, the subscription models Codex lists, and an **`agent.model`** to **`config.yaml`** when they are missing (**`--no-config`** skips that). Codex is only a model backend - the agent keeps FoxxyCode's own prompt, tools and permissions - and an existing Codex CLI login at **`~/.codex/auth.json`** is picked up as a fallback. For **`neuraldeep`**, **`api_base`** picks the deployment: **`https://api.neuraldeep.ru/v1`** (Russia, the default) or **`https://api.neuraldeep.tech/v1`** (the international mirror); any other value falls back to the default. Instead of pasting a key you can sign in with your hub account: **`foxxycode providers login neuraldeep`** prints a short code and the hub page to confirm it on (the device flow, RFC 8628 - the browser can be on any machine, which is what a server reached over SSH needs; **`--browser`** asks for the loopback callback instead, which only completes in a browser running on this machine; **`--api-base`** picks the deployment and moves an existing row to it), stores the hub-issued key under **`$FOXXYCODE_HOME/providers/<name>/neuraldeep-auth.json`**, and adds the tier's models to **`config.yaml`** (**`--no-config`** skips that); the bundled web UI offers an endpoint dropdown and **Sign In with NeuralDeep** on the provider row. An explicit **`api_key`** / **`api_key_command`** / **`NEURALDEEP_API_KEY`** still wins over the stored login. **`foxxycode providers list`** shows every provider with the credential source requests actually use, and **`foxxycode providers logout <name>`** revokes the key on the hub (best-effort) and forgets it locally.
- **`models`** - selectable models. Each **`model`** string is **`<provider_name>/<api_model_id>`** where **`provider_name`** matches **`providers[].name`**. Tunables include **`max_tokens`**, **`temperature`**, and optional **`max_context_tokens`**.
- **`agent`** - **`model`** picks the default ReAct model (must match one **`models[].model`** entry). **`max_turns`** (165 by default; explicit 0 disables the cap) and **`max_tokens_per_turn`** bound one user turn.

Example (**`openai`** provider and **`gpt-5.4-mini`**; store secrets in the environment, not in git):

```yaml
providers:
  - name: openai
    type: openai
    api_key: "${OPENAI_API_KEY}"

models:
  - model: "openai/gpt-5.4-mini"
    max_tokens: 400000
    temperature: 0.2

agent:
  model: "openai/gpt-5.4-mini"
  max_turns: 35
  max_tokens_per_turn: 128000
```

Then export the key the YAML references:

```bash
export OPENAI_API_KEY="sk-..."
```

Other setups (Anthropic, Ollama, a non-default **`api_base`**, and env-based defaults) are covered in **`config.example.yaml`** and **[docs/getting-started/configuration.md](docs/getting-started/configuration.md)**.

## How to update

Official CLI binaries are published on **[GitHub Releases](https://github.com/hijera/foxxy-agent/releases)** (assets such as **`foxxycode_0.9.3_linux_amd64.tar.gz`**). Each release matches the full feature set from **`make build TAGS="http ui scheduler memory miniapps cli browser gateway swarm"`**.

**`foxxycode update`** downloads the archive for your OS/architecture and replaces the binary you invoked (symlinks resolved). That is the usual path after **`make install`** (**`~/.local/bin/foxxycode`**) or when you run **`./build/foxxycode update`** to refresh a local build artifact.

**1. See what you run today**

```bash
which foxxycode
foxxycode -v
```

**2. Check for a newer release**

```bash
foxxycode update --check
```

Exit code **0** means you are already on the latest published **`X.Y.Z`** (or newer). Exit code **1** means a newer release is available.

**3. Install**

```bash
foxxycode update          # asks [y/N]
foxxycode update -y       # no prompt
```

**4. Confirm**

```bash
foxxycode -v
foxxycode http --help     # only when the binary includes -tags=http (release builds do)
```

**Common flags**

| Flag | Purpose |
|------|---------|
| **`--check`** | Only report whether an update exists (no download). |
| **`-y`** / **`--yes`** | Install without confirmation. |
| **`--version X.Y.Z`** | Install a specific release, not only "latest". |
| **`--repo owner/name`** | Alternate GitHub repo (default **`hijera/foxxy-agent`**). |

**Notes**

- Update the same binary you intend to use. If **`which foxxycode`** points at **`~/.local/bin/foxxycode`**, run **`foxxycode update`** from that install, not a different copy on **`PATH`**.
- **`$FOXXYCODE_HOME`** (config, sessions, skills) is untouched; only the executable changes.
- To build from source or change tags, use **`make build`** instead. For containers, use **`docker compose pull`**. See **[docs/getting-started/update.md](docs/getting-started/update.md)** for platform tables, limitations, and other upgrade paths.

## Operating Modes

### Agent Mode (default)

Full task execution mode. The agent has access to all tools:
- Read and write files
- Execute shell commands (with permission prompt)
- Search codebase
- Call MCP server tools

Best for: code generation, refactoring, debugging, feature implementation.

### Plan Mode

Planning and documentation mode. Restricted tools:
- Read and search the workspace
- Use shell and configured MCP tools for inspection
- Save and load design plans with the dedicated plan tools

When the plan is ready, switch to **agent** mode yourself for full tools and implementation.

Best for: architecture planning, writing specs, design documents, code review.

### Docs Mode

Documentation maintenance mode with a closed tool surface:
- Review requests are non-mutating unless the user explicitly asks for an update
- Read and search the workspace, then verify claims against implementation and observable tests
- Write or edit `.md` files under the session CWD via guarded **`docs_write`** and **`docs_edit`** tools
- No shell, MCP, general filesystem mutators, plan tools, or todo tools

The Markdown writers reject out-of-workspace and symlink escapes, protect **`internal/prompts/`**, require explicit opt-in before overwriting an existing file, and require a non-empty unique exact match for targeted edits unless replacing all matches deliberately. Switch to **agent** mode for source-code or configuration changes.

Best for: keeping README and `docs/` aligned with the code, updating operator guides, API prose.

### Ask Mode

Read-only question-answering and investigation mode:

- The model is offered only **`read`**, **`keep_result`**, **`glob`**, **`grep`**, **`print_tree`**, **`websearch`**, **`webfetch`**, **`question`**, **`load_skill`** and **`session_describe`** (the session's own title and tags; nothing in the working copy changes)
- No shell, no plan/todo/config tools, no MCP tools, no file or documentation writers, no scheduler, SSH, browser automation, or memory mutations (the memory copilot runs recall-only)
- A tool call outside that set (for example one replayed from history recorded in agent mode) is refused at execution time with a read-only notice instead of running
- Running a saved plan through **`metadata.runPlanSlug`** or **Run plan** is refused with 409 in ask mode; switch to agent first

Best for: answering repository questions, code reviews, and evidence-based investigation without changing project state.

### Debug Mode

Systematic diagnosis mode. The tool surface is the same as **agent** - the fix has to land somewhere - but the prompt changes how the agent works:

- Establish the actual failure first: reproduce it, or pin down the command, input, error text, and versions
- Reflect on 5-7 distinct possible sources across layers, then distill to the 1-2 most likely and say why the rest are ruled out
- Validate the leading hypothesis with logging, a diagnostic print, or a focused failing test **before** changing behavior
- Confirm the diagnosis with you through the **`question`** tool before applying a fix
- Fix minimally, verify the original failure is gone, and remove the temporary diagnostics afterwards

Ported from kilocode's **`debug`** agent, which registers the same full permissions and keeps the discipline in the prompt.

Best for: root-cause analysis, regressions, intermittent failures, and any bug where a guessed fix is worse than no fix.

Use your editor session mode selector (or **`session/set_config_option`**).

## Rules

Standing rules keep **`{{.Rules}}`** stable until the next context generation. Scoped and mentioned rules arrive once in the activating message or tool result. Project rules use the first populated root under the session working directory, in this order: **`.foxxycode/rules`**, the legacy **`.foxxyrules`** / **`.foxyrules`** roots, the tool-neutral **`.agents/rules`** (the rules sibling of `.agents/skills`), **`.cursor/rules`**, **`.claude/rules`** and **`.codex/rules`**; nested **`AGENTS.md`** files are never walked for, they are read the moment a filesystem tool enters their folder.

The file extension selects the dialect, so one folder can hold both kinds. A **`.mdc`** file is a Cursor rule (`description`, comma-separated `globs`, `alwaysApply`, manual unless one of them says otherwise); a **`.md`** file is a Claude Code rule (`paths`, and unconditional without them):

```markdown
---
description: Go coding standards
globs: **/*.go
alwaysApply: false
---

Write all comments in English.
Use fmt.Errorf("context: %w", err) for error wrapping.
```

```markdown
---
description: Go coding standards
paths:
  - "**/*.go"
---

Write all comments in English.
Use fmt.Errorf("context: %w", err) for error wrapping.
```

## Skills

Slash commands and **`SKILL.md`** packs (injected as **`{{.Skills}}`**) extend the agent with domain knowledge and specialized workflows.

**Default directories (lowest → highest priority):**

| Priority | Path | Purpose |
|----------|------|---------|
| lowest | `~/.agents/skills/` | Global skills — installed by `npx skills` or `npx skillsbd`, shared with all agents |
| ↑ | `~/.foxxycode/skills/` | FoxxyCode-specific skills; may contain symlinks into `~/.agents/skills/` |
| highest | `${CWD}/.foxxycode/skills/` | Project-local skills — override anything from higher directories |

Later directories override earlier ones when the same skill name appears in multiple locations.

**Finding and installing skills:**

- **[skills.sh](https://skills.sh)** — community registry, install with `npx skills add <owner/repo@skill>`
- **[neuraldeep.ru/skills](https://neuraldeep.ru/skills)** — skillsbd registry curated for FoxxyCode, install with `npx skillsbd install <name>`
- **Marketplaces** — FoxxyCode installs skills itself from a GitHub repo (`owner/repo[@ref]`), a git URL or an agents-standard `marketplace.json` (Claude Code plugin marketplaces included), no Node.js needed. Declare sources in the global and project **`marketplaces.json`** files, with project entries requiring trust, and install on demand from **Settings → Skills** (web UI and the IntelliJ and VS Code panels), the **`/plugin`** chat command or **`foxxycode plugin …`**; installed versions and updates are tracked

**CLI:**

```bash
foxxycode skills list                              # list installed skills with enabled/disabled status
foxxycode skills enable <name>                     # enable a skill
foxxycode skills disable <name>                    # disable without uninstalling
foxxycode plugin marketplace add <owner/repo>      # add a marketplace and install its skills
foxxycode plugin marketplace list                  # configured marketplaces and their status
foxxycode plugin install <owner/repo>              # install or update a source's skills
```

See **[`docs/features/skills.md`](docs/features/skills.md)** for the full reference.

## MCP Server Integration

Connect external tools over MCP via `stdio` (a local command), `http` (Streamable HTTP with
an automatic fallback to legacy SSE), or `sse`. Declare servers in the global
Cursor-compatible `~/.foxxycode/mcp.json` or the project's `./.foxxycode/mcp.json`
(project entries override names and require workspace trust), or pass them per
session through ACP. Manage servers and individual tools through `/foxxycode/mcp*`
or **Settings → MCP servers**. Legacy `config.yaml` declarations migrate to the
global file on load, keeping a `config.yaml.bak-<time>` backup.

Example `mcp.json` with a GitHub server and a remote server:

```json
{
  "mcpServers": {
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_TOKEN}"}
    },
    "remote-tools": {"url": "https://mcp.example.com/mcp"}
  }
}
```

A remote server behind a self-signed or expired certificate could not be connected at all.
For those, an entry takes `insecure_skip_verify` (`insecureSkipVerify` in `mcp.json`) - the
**Ignore SSL certificate errors** checkbox on the server row under **Settings -> MCP servers**.
It is off by default, shown only for `url`-backed servers, and **removes the protection against
a man in the middle** - use it only on a trusted network. The flag is part of the approved
declaration, so turning it on makes a project-local server ask for approval again.

A project-local `./.foxxycode/mcp.json` arrives with the checkout, which means the repository -
not you - picks the command a session would run. Such entries therefore **do not start until
they are approved** for that working folder (`mcp.project_trust: ask`, the default):

```bash
foxxycode mcp list
```

```bash
foxxycode mcp trust <name>
```

The same decision is available over `POST /foxxycode/mcp/{name}/trust` and from the shield
button under **Settings -> MCP servers**. An approval binds to the working folder and to the
digest of the declaration, so editing an entry asks again. Servers from `config.yaml` and
`~/.foxxycode/mcp.json` are yours and never pass through the gate.

For a working folder you already trust (or for CI), set `mcp.project_trust: allow` in
`config.yaml`, or pass `--mcp-project-trust allow` to `foxxycode acp` / `foxxycode http` to
affect just that one process; `deny` does not load project servers at all.

See [MCP Integration Guide](docs/features/mcp.md) for details.

## Messenger gateway

The release CLI archives and the desktop app ship with the **`gateway`** tag, so `foxxycode gateway` works out of the box. For your own build, use **`-tags gateway.telegram`** (Telegram only) or **`-tags gateway`** (all adapters).

```bash
make build TAGS="gateway.telegram"
./build/foxxycode gateway --config ~/.foxxycode/config.yaml
```

Minimal config addition (`config.yaml`):

```yaml
gateways:
  telegram:
    enable: true
    token: "${TELEGRAM_BOT_TOKEN}"
    admins: [YOUR_USER_ID]
    default_access: "admins"   # all | admins | group:<name>
    default_isolation: "admin" # individual | shared | admin
    rich_messages: true        # Bot API 10.1 Rich Messages (native Markdown + tool blocks)
```

Each user or chat gets its own isolated session. In group chats the bot responds only when @mentioned or replied to. `/clear` (no space) starts a fresh session.

With `rich_messages: true` the bot uses [Bot API 10.1 Rich Messages](https://core.telegram.org/bots/api#rich-messages): the agent's full Markdown (headings, tables, code, task lists) renders natively, tool activity streams as a "Thinking…" placeholder, and executed tools appear in a collapsible block. It falls back to legacy formatting if the Bot API server doesn't support it. See [docs/surfaces/gateway.md](docs/surfaces/gateway.md#rich-messages).

Full guide — access levels, group isolation modes, per-chat overrides, and how to write adapters for new messengers: **[docs/surfaces/gateway.md](docs/surfaces/gateway.md)**.

## Configuration

Full configuration reference in [docs/getting-started/configuration.md](docs/getting-started/configuration.md); field-by-field tables in [docs/reference/config.md](docs/reference/config.md). A [JSON Schema](docs/config.schema.json) enables editor autocomplete and validation via a `# yaml-language-server: $schema=...` header (see `config.example.yaml`). The same schema is embedded into the binary: **`foxxycode -t`** (also `foxxycode serve -t`, `foxxycode http -t`, `foxxycode acp -t`) checks the file a start would load against it and the loader's rules, printing each problem with its line and how to fix it, and exits with status 1 on errors (see [docs/getting-started/configuration.md](docs/getting-started/configuration.md#checking-the-file-from-the-command-line)). **`foxxycode --dry-run`** runs that check and then probes what the file points at - directories, model servers and their credentials, MCP commands, the Telegram token, listen addresses - reporting each problem next to the line it comes from and closing with one status line; add `--test-config` for the full report ([docs/getting-started/configuration.md](docs/getting-started/configuration.md#dry-run-probing-what-the-file-points-at)).

Key settings:

```yaml
providers:
  - name: local
    type: openai
    api_key: "${OPENAI_API_KEY}"
    api_base: "${OPENAI_API_BASE}"

models:
  - model: "local/gpt-4o"
    max_tokens: 8192
    temperature: 0.2

agent:
  model: "local/gpt-4o"
  max_turns: 30

tools:
  require_permission_for_commands: true
```

## Architecture

```
ACP client (editor / script / CI)        Messenger (Telegram, …)
        |                                        |
    JSON-RPC 2.0 over stdio              gateway Hub (per adapter goroutine)
        |                                        |
    ACP Server Layer                     session.Manager (shared)
        |                                        |
    Session Manager ─────────────────────────────┘
        |
    ReAct Agent Loop
 /      |       |      \
LLM   Tools    Skills    MCP
```

See [Architecture docs](docs/contributing/architecture.md) for full details.

## Upstream 1.2.46–1.2.54 capabilities

- Immutable downloadable files and inline image previews through `share_file`.
- History state dots, persistent collapsed groups, richer subagent cards and workspace controls.
- Session-scoped MCP management, explicit background activation and recovery from removed worktrees.
- Provider proxy authentication, repaired outbound tool-call pairing and Anthropic history fixes.
- Vendored Crossreview 2.0 with independent reviewers and trusted project rosters.

## Upstream 1.2.55–1.2.60 capabilities

- Telegram Mini App: the web UI opens from the bot menu or `/app`, follows Telegram navigation and signs in bot admins from the launch data.
- Pachca integration bot with direct chats, groups and threads, quoted replies, admin-only settings and offline test coverage.
- Group members who are not bot admins can chat but cannot change the model, resume sessions or run privileged tools.
- `models[].allow_reasoning_off` makes Off an explicit per-model capability instead of inferring it from the model name.

## Documentation

- [Built-in documentation](docs/features/built-in-docs.md) - pages in the binary, searchable and readable through the web UI, console, CLI and agent tools
- [What FoxxyCode adds over coddy-agent](docs/getting-started/foxxycode-and-coddy.md) - fork-specific features vs upstream
- [Roadmap](ROADMAP.en.md) - plans for 0.3.x-0.6.x and what has already shipped
- [Build from source](docs/contributing/build.md) - prerequisites, **`make build`**, **`TAGS`** vs **`go build -tags`**, **`build/foxxycode`**
- [Updating FoxxyCode](docs/getting-started/update.md) - **`foxxycode update`**, release assets, **`PATH`** vs **`make install`**
- [Docker](docs/getting-started/docker.md) - GHCR image, **`docker compose`**, bundled UI at **`http://127.0.0.1:12345/`**
- [Architecture](docs/contributing/architecture.md) - system design and component overview
- [ACP Protocol](docs/reference/acp-protocol.md) - protocol reference and message formats
- [ReAct Agent](docs/contributing/react-agent.md) - ReAct loop design and tool specifications
- [Configuration](docs/getting-started/configuration.md) - full config file reference; [field tables](docs/reference/config.md) and [JSON Schema](docs/config.schema.json) for editor validation
- [HTTP API](docs/reference/http-api.md) - REST gateway (**`-tags=http`**) and embedded UI (**`-tags=http,ui`**); includes **`/foxxycode/config`** for live YAML editing from the SPA (**#/settings**).
- [Embedded UI](docs/surfaces/web-ui.md) - functional spec, Vite dev workflow, build tags
- [DESIGN.md](DESIGN.md) - UI tokens and layout (English)
- [AGENTS.md](AGENTS.md) - repo map and contributor notes for automation
- [Rules](docs/features/rules.md) - project rules (`.cursor/rules`, `.foxxycode/rules`, …)
- [Skills](docs/features/skills.md) - slash commands and **`skills.dirs`**
- [Background tasks](docs/features/background-tasks.md) - detached commands, the task pool, timeouts, and the whole-program grant
- [Message queue](docs/features/message-queue.md) - a follow-up written during a turn, when the turn reads it, taking one back, the composer and console surfaces, the queue routes
- [Subagents](docs/features/subagents.md) - definition files, project trust receipts, the **`spawn_agent`** tool, capability narrowing, child sessions
- [Hooks](docs/features/hooks.md) - the event table, the JSON contract on stdin and stdout, project trust receipts, and the CLI and HTTP approval surfaces
- [Session export](docs/features/session-export.md) - the `/export` command, the `foxxycode sessions export` twin, the formats and what the document holds
- [Custom tools](docs/contributing/custom-tools.md) - how to add a tool of your own to the agent
- [IntelliJ embedding](docs/contributing/intellij-embedding.md) - how the plugin hosts the SPA and the bundled binary
- [Remote control](docs/plans/remote-control.md) - driving a remote `foxxycode http` from the CLI or ACP
- [Codex hooks](docs/contributing/codex-hooks.md) - how `.cursor/rules/*.mdc` reach a Codex CLI session on this repo
- [OpenCode hooks](docs/contributing/opencode-hooks.md) - deterministic `.cursor/rules/*.mdc` delivery into OpenCode sessions
- [ZCode hooks](docs/contributing/zcode-hooks.md) - the same for ZCode sessions
- [MCP Integration](docs/features/mcp.md) - MCP server integration guide
- [Diagnostics](docs/operate/debugging.md) - opt-in `debug:` layer: raw LLM capture, per-session turn trace, `GET /foxxycode/sessions/{id}/debug`, runtime toggle
- [The `serve` daemon](docs/operate/serve.md) - one process for every enabled subsystem: foreground, the background dispatcher (`--daemon`), `serve status|stop|restart`; on Linux, an opt-in systemd user service with `serve install|uninstall`
- [Swarm](docs/operate/swarm.md) - the relay nodes register into: `foxxycode serve`, chained relays, the reverse tunnel for a node behind a firewall, and the topology screen in the web UI
- [Messenger Gateway](docs/surfaces/gateway.md) - Telegram bot adapter, session isolation, ACL, and how to write new adapters

## Examples (ACP over stdio)

[**`examples/acp/acp_e2e_todo.py`**](examples/acp/acp_e2e_todo.py) is a newline-delimited JSON-RPC harness against **`foxxycode acp`** ( **`stdbuf -oL`**, permission auto-reply, nil-result responses). Use it as reference when building your own minimal client rather than chaining naive **`echo`** lines into a pipe.

[**`examples/acp/acp_e2e_memory.py`**](examples/acp/acp_e2e_memory.py) drives **`build/foxxycode`**, an isolated **`FOXXYCODE_HOME`**, and **`RPA_API_KEY`** to verify recall, persist, and optional prune of markdown under **`$FOXXYCODE_HOME/memory`**. See the script docstring for flags. Overview of all harnesses - [**`examples/README.md`**](examples/README.md).

## Persistent sessions

By default, `foxxycode acp` and `foxxycode http` store each session bundle under **`$FOXXYCODE_HOME/sessions/<sessionId>/`** (default **`~/.foxxycode/sessions/`**) with `session.json`, `messages.json`, an `assets/` directory, and `todos/active.md` (plus `todos/archive/` when completed lists are replaced). Override the root with **`foxxycode acp --sessions-dir`**, **`foxxycode http --sessions-dir`**, or **`sessions.dir`** in **`config.yaml`**. If the sessions directory cannot be created, startup fails with an error.

- **`foxxycode sessions list`** prints stored sessions (`--sessions-dir` and `--cwd` filters supported).
- **`foxxycode acp --session-id <id>`** makes the **next** `session/new` either reopen snapshots for that folder (if present) or create a fresh bundle whose directory name matches that id.
- **`session/load`** restores history and notifies the client; **`session/list`** lists bundles for ACP-aware clients.

The foxxycode_todo_* tools keep the active checklist mirrored to `todos/active.md`. A wholesale **`foxxycode_todo_plan_replace`** while items are incomplete is rejected until you finish rows or run **`foxxycode_todo_plan_archive`**; replacing when every row is **`completed`** moves the prior `active.md` into **`todos/archive/`** (`todo-<nanos>.md`). **`foxxycode_todo_plan_archive`** finishes open rows to **`completed`**, writes **`todos/archive/plan_<unix_seconds>.md`**, then clears the session plan when persistence is on.

When the persisted plan is **non-empty**, the agent injects **`### Current todo checklist`** plus rendered markdown checklist lines into the system prompt template. Embedded templates are assembled from section fragments under **`internal/prompts/sections/`**, while files under **`prompts.dir`** keep the legacy one-file-per-mode shape with configurable **`agent.md`**, **`plan.md`**, and **`docs.md`** names plus fixed **`ask.md`** and **`debug.md`**. The todo block uses `{{if .TodoList}}` … `{{end}}` and is omitted when there is nothing to track. Before **each** LLM call inside one **`session/prompt`** turn, FoxxyCode refreshes that system message so a todo list created or updated earlier in the same ReAct episode stays visible immediately.

## Development

```bash
# Run tests
go test ./...
make test          # express run: the SPA suite plus one pass with every tag
make test-matrix   # every tag combination in sequence (what CI runs per job)

# Example harnesses (see examples/README.md): ./examples/build_foxxycode.sh && ./examples/test_acp.sh && ./examples/test_httpserver.sh

# Full-featured local binary (HTTP + UI + scheduler), same defaults as Docker
make build TAGS="http ui scheduler memory miniapps cli browser gateway swarm"

./build/foxxycode -v    # same as --version

# Run with debug logging (ACP mode); optional --log-output, --log-file, --log-format
foxxycode acp --log-level debug

# Single-line sanity check only (responses may omit JSON-RPC "result" for nil payloads; prefer examples/acp/acp_e2e_todo.py)
echo '{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}' | foxxycode acp
```

## Which build is for whom

FoxxyCode is one source tree and one binary; builds differ by their **tag set** (see
[Build tags](#build-tags)). The table runs from "install it and go" to "build your own".

| Build | Where to get it | What is inside | Who it is for |
|-------|-----------------|----------------|---------------|
| **Desktop app** | `foxxycode-desktop_<version>_windows_amd64.zip` on [Releases](https://github.com/hijera/foxxy-agent/releases) | the full set plus `desktop` (a WebView2 window, no console) | Anyone who wants an ordinary windowed app: chat, settings, notifications and an audio cue, a first-run guided tour. **Windows x64 only** |
| **CLI release archive** | `foxxycode_<version>_<os>_<arch>.{tar.gz,zip}` on [Releases](https://github.com/hijera/foxxy-agent/releases) | `http ui scheduler memory cli browser gateway` | **The default choice for most people.** Console TUI (`foxxycode`), web UI (`foxxycode http` -> `http://127.0.0.1:12345/`), scheduler, memory, browser tools, messenger gateway (`foxxycode gateway`). Linux, Windows, macOS (Intel and Apple Silicon) |
| **IDE plugin** | the IntelliJ zip and the VS Code `.vsix` are attached to the same GitHub Release. IntelliJ also has a [plugin repository](docs/contributing/release-setup.md#5-репозиторий-плагина-для-intellij-автообновление) that auto-updates: add `https://hijera.github.io/foxxy-agent/updatePlugins.xml` under **Settings -> Plugins -> gear -> Manage Plugin Repositories** | the same full set, minus `cli` and `gateway` | Anyone working inside an editor: chat panel, open-files context, `@terminal`, file drag-drop, native inline diffs in IntelliJ. The binary ships inside the plugin - no separate install |
| **Docker image** | `ghcr.io/hijera/foxxy-agent` (`latest`, `X.Y.Z`; linux/amd64 and linux/arm64) | `http scheduler ui memory cli browser` | A server, a team, or CI: one shared instance with the web UI and the working directory mounted as a volume. **The image ships no Chrome** - derive an image for the browser tools; it carries no `gateway` tag either |
| **Full build from source** | `make build TAGS="http ui scheduler memory cli browser gateway"` | same as the release archive | Anyone hacking on the fork, or building for a platform the releases do not cover |
| **Lean, ACP only** | `make build` (no tags) | ACP server, sessions, prompts, tools | Embedding into an editor or a script over ACP, and minimal containers (`scratch`, distroless, read-only rootfs): no HTTP, no SPA, no scheduler, no memory - the smallest binary |
| **Messenger gateway** | already in the CLI release archive and the desktop app; slim self-build: `make build TAGS="http ui scheduler memory gateway.telegram"` or `docker-compose.dev.yml` | the `foxxycode gateway` subcommand | A Telegram bot with per-user isolated sessions. Only the published Docker image lacks the `gateway` tag - build your own image for that |
| **`go install`** | `go install github.com/hijera/foxxycode-agent/cmd/foxxycode@latest` | no optional tags | A quick try when all you need is ACP. No `foxxycode http`, no SPA, no scheduler - use a release archive for those |

For a non-standard tag set, the **`python scripts/build.py`** wizard offers tag presets and
target platforms - see **[docs/contributing/build.md](docs/contributing/build.md#interactive-build-wizard)**.

## License

This project is licensed under the MIT License, see the [LICENSE](LICENSE) file in the repository root for details.
