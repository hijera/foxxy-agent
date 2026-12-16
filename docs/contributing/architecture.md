# Architecture: FoxxyCode Agent

## Overview

FoxxyCode is a **distroless-friendly ACP harness** written in Go. At its core it is protocol plumbing
(STDIO JSON-RPC server, sessions, configuration, MCP wiring) plus a **ReAct** execution loop backed
by pluggable LLM providers. Ship it as one binary suitable for scratch or distroless images,
sidecars, CI sandboxes, or local installs.

The default toolset and prompts are tuned so the harness presents as an **interactive coding agent**
(ACP clients spawn `foxxycode acp`; users get filesystem, commands, MCP, project rules from `.foxxycode`/`.cursor`/`.claude`/`.codex` rule trees plus nested `AGENTS.md` files under session cwd, and skills from `skills.dirs`).
That coding-agent surface is **a productized profile on top of the harness**, not the only way to run FoxxyCode.

## High-Level Architecture

```
┌──────────────────────────┐   ┌──────────────────────────────────┐
│   ACP client (editor)    │   │  Messenger (Telegram, …)         │
│      Zed / scripts       │   │  (build tag: gateway.telegram    │
└────────────┬─────────────┘   │             or gateway)          │
             │ JSON-RPC 2.0    └─────────────┬────────────────────┘
             │ over stdio                    │ long-polling
             ▼                               ▼
┌────────────────────────┐    ┌────────────────────────────────────┐
│   ACP Server Layer     │    │  Gateway Hub (external/gateway/)   │
│  initialize            │    │  one goroutine per adapter         │
│  session/new           │    │  auto-restart on error             │
│  session/prompt        │    └──────────────┬─────────────────────┘
│  session/cancel        │                   │
└────────────┬───────────┘                   │
             │                               │
             └──────────────┬────────────────┘
                            │
                            ▼
            ┌───────────────────────────────┐
            │        Session Manager        │
            │  per-session state, mode,     │
            │  history, rules, skills       │
            └───────────────┬───────────────┘
                            │
                            ▼
            ┌───────────────────────────────┐
            │      ReAct Agent Loop         │
            │  [THINK] → [ACT] → [OBSERVE]  │
            │  → loop or [ANSWER]           │
            └──────┬──────────┬─────────────┘
                   │          │
        ┌──────────┘    ┌─────┴──────┐   ┌─────────────┐
        ▼               ▼            ▼   ▼             │
   ┌─────────┐    ┌──────────┐ ┌──────────────┐        │
   │   LLM   │    │  Tools   │ │  MCP Clients │        │
   │Provider │    │Registry  │ │  (external)  │        │
   └─────────┘    └──────────┘ └──────────────┘        │
                                               ┌───────┘
                                               │
                                    ┌──────────▼────────────┐
                                    │  optional external/   │
                                    │  memory  scheduler    │
                                    └───────────────────────┘
```

### Fork feature boundaries

Three untagged packages own the domain logic used by the agent, CLI and optional
HTTP surface. Their behavior can be exercised without starting an HTTP server:

| Package | Responsibility | Integration boundary |
| --- | --- | --- |
| `internal/svn` | Configured SVN discovery, branch operations, tool classification, explicit mode contributions and read-result invalidation | `internal/tools/svn` constructs callable tools; the agent retains approval and eviction; HTTP retains session locks, relocation and catalog reloads |
| `internal/idehost` | Editor/terminal prompt annotations, `.idea`/`.vscode` project context and host event fan-out | Snapshot stores remain in `ideenv`/`ideterm`; the agent requests context annotations; `ide_routes.go` registers HTTP adapters and SSE encodes events |
| `internal/autocomplete` | Completion text rules, provider construction, FIM/chat fallback, cancellation/timeouts, statistics and bounded related-file excerpts | A zero-value `Service` receives per-request provider, related-file and display-path dependencies; HTTP handles JSON and status/Retry-After mapping |

SVN replay policies are independent of whether the client is installed or the
tools are currently enabled. Mutation approval is distinct from invalidating
old file reads: `svn_add` and `svn_commit` do not rewrite those files. Workspace
operations return a destination or reload effect rather than operating on a
session manager. IDE event hubs and autocomplete services own their state;
creating another instance does not share subscriptions or model fallback memory.

These boundaries preserve routes, configuration keys and tool names. They do
not introduce build tags or change restricted-mode or child-tool permissions.
Domain rules belong in these packages; protocol and session lifecycle decisions
remain in their adapters. Run the independent package tests with:

```bash
go test ./internal/svn ./internal/idehost ./internal/autocomplete
```

Then run the existing agent and HTTP feature suites for their integration.


## Component Descriptions

### ACP Server Layer (`internal/acp`)

Implements the JSON-RPC 2.0 server that speaks the ACP protocol over stdio.
Handles:
- `initialize` - version negotiation, capability exchange
- `session/new` - create session, connect MCP servers, return modes and Session Config Options (model + mode selectors)
- `session/load` - restore a persisted bundle from disk (**`$FOXXYCODE_HOME/sessions`** by default, usually **`~/.foxxycode/sessions`**), replay history via `session/update`
- `session/list` - enumerate persisted sessions (ACP `sessionCapabilities.list`)
- `session/prompt` - receive user message, start ReAct loop
- `session/cancel` - cancel in-progress turn
- `session/set_mode` - switch between `agent`, `plan`, `docs`, `ask`, and `debug` modes (legacy, kept in sync with config options)
- `session/set_config_option` - change mode or model for the session (preferred ACP API)

### Session Manager (`internal/session`)

Maintains the state for each conversation session:
- Conversation history (messages, tool results)
- Current operating mode (`agent` / `plan` / `docs` / `ask` / `debug`)
- Optional model override per session (when the user selects a model via ACP)
- Connected MCP server clients
- Working directory
- Active context (skills + project rules in separate prompt sections)
- In-memory plan entries for todo tools (**`session.Plan`**), mirrored to **`todos/active.md`** when persistence is enabled (**`filesystem.go`**)
- Child sessions for subagent runs (**`subagent.go`**): **`CreateSubagentSession`**, **`RunSubagentTurn`** and **`RetireSubagentSession`** implement **`agent.SubagentRuntime`**, so a child is created, run for its one turn and retired through the manager, never built inside the agent. A child carries an ordinary **`sess_`** id and its bundle is written **inside its parent's**, under **`session.ChildSessionsDirName`** (**`subagents/`**), by **`FileStore.EnsureChildLayout`**; **`FileStore.SessionPath`** resolves a nested id from an index the store fills as bundles are created and, for a bundle written by an earlier process, by walking the root. Every prompt path against a child answers **`ErrSubagentReadOnly`** (**409** over HTTP), decided on the bundle's **`subagentRun`** metadata rather than on the shape of its id; **`ListSnapshotsWith(ListOptions{IncludeSubagents: true})`** is the only listing that descends into the nested bundles; **`SessionTree`** / **`DeleteSessionTree`** walk that directory tree and remove a parent together with its descendants, stopping their tasks first. See **`docs/features/subagents.md`**.

### ReAct Agent Loop (`internal/agent`)

The core reasoning engine (**`react.go`**):

1. Loads tool definitions from **`internal/tooling.Registry.AllToolDefinitions`** and applies the session **`ToolSet`** from **`internal/agent/toolsets.go`** (empty set means no registry filtering). MCP tool definitions from connected servers are appended in **`agent`**, **`plan`**, and **`debug`**. Ask and docs have closed tool surfaces with no MCP.
2. Builds the system prompt from **`internal/prompts.Render`**. The built-in defaults are assembled from reusable section fragments under **`internal/prompts/sections/`** (one ordered manifest per mode and provider family; see **`sections.go`**), so shared blocks like the agent body, the conditional footer, and the read/search and background guidance stay in one place instead of being forked per family. Custom files under **`prompts.dir`** keep the legacy one-file-per-mode shape and bypass section assembly. Configurable names **`prompts.agent_prompt`**, **`prompts.plan_prompt`**, **`prompts.docs_prompt`**, and **`prompts.ask_prompt`** default to **`agent.md`**, **`plan.md`**, **`docs.md`**, and **`ask.md`**; there is no **`prompts.debug_prompt`** key: a custom debug prompt uses **`debug.md`** as its base filename, with a matching **`debug.<variant>.md`** tried first, while the built-in prompt is assembled from **`internal/prompts/sections/debug/manifest`**. Model-specific and family-specific built-ins resolve to a notes fragment spliced into the mode manifest (for example the **`openai`** family adds **`agent/notes_openai`**; ask ships **`openai`** and **`gpt-oss`** alternate manifests). Template data includes **`CWD`**, tools markdown, skills markdown, rules markdown (**`{{.Rules}}`** via **`internal/rules`**), mode-specific plan/todo context, optional **`Memory`**, and **`UTCNow`** (RFC3339 UTC refreshed on every render). FoxxyCode then appends an **`<environment_context>`** block containing **`<os>`**, **`<arch>`**, and the detected **`<shell>`**, even when a custom prompt template is used. The message is rendered **once per turn** and then frozen, so the provider's prompt cache keeps the conversation behind it; the built-in section footers render neither **`UTCNow`** nor **`TodoList`**, and what moves during a turn is sent after the history in a **`<turn_context>`** block (**`internal/agent/turn_context.go`**, and *The turn context block* in **`docs/contributing/react-agent.md`**).
3. Prepends that system message to the session message list and appends the newest user turn.
4. **Before every LLM invocation** inside one **`session/prompt`**, appends the **`<turn_context>`** block after the history (**`internal/agent/turn_context.go`**): the wall clock, the todo checklist after a **`foxxycode_todo_*`** call, the memory subagent's report, and the background tasks of the session that are still running. The **`system` message itself is not touched** - rewriting it would throw away the provider's cached copy of the conversation behind it. The exception is a template under **`prompts.dir`** that prints **`{{.UTCNow}}`** or **`{{.TodoList}}`** itself: it is re-rendered per call as before, and its block omits the duplicate clock and checklist but can still carry the Git workspace, memory report and running-background-task sections.
5. Streams the LLM response, executes tool calls (each one passing through the operator hooks of **`internal/hooks`**: `PreToolUse` before the permission gate, `PostToolUse` or `PostToolUseFailure` after the tool), appends assistant and tool messages.
6. Loops until there are no tool calls, the **`max_turns`** cap is reached (165 by default; explicit 0 disables it), the loop guard stops a runaway turn, or cancellation.
6a. Loop guard (**`agent.loop_guard`**, on by default, **`internal/agent/loopguard.go`**): a streamed channel that degenerates into repeating the same passage has its stream cancelled and the repeated run stripped from the stored message, a tool call repeated with identical canonical arguments stops being executed, and a whole sequence of calls the model keeps rotating through (**`agent.loop_tool_cycle_repeats`**, the case a consecutive counter cannot see) stops being executed too. The model is nudged to change course up to **`agent.loop_nudge_max`** times, after which **`agent.loop_stuck_action`** decides: **`quarantine`** (default) blocks the looping calls for the rest of the turn - pinning a re-read's content first - and lets the turn finish, withholding the tools for one request if nothing but the loop is left; **`stop`** ends the turn with **`StopReasonRefused`** and a UI notice. A degenerate stream always ends the turn.
6b. Provider recovery shares the per-step retry allowance described below; unanswered attempts preserve useful model steps.

Identical tool calls within one response count as one observation for loop detection; intentionally repeated calls in a batch still execute.
7. On **`session/cancel`** (or HTTP **`POST /foxxycode/sessions/{id}/cancel`**) while the LLM stream is active, stream providers return **`context.Canceled`** together with any **`Response`** body accumulated so far; **`react.go`** appends that assistant **`content`** to session history when non-empty, then ends the turn with **`StopReasonCancelled`**. **`GET /foxxycode/sessions/{id}/messages`** can briefly trail that append until the filesystem bundle is read again.

### Prompt templates (`internal/prompts`)

Built-in system prompts are assembled from reusable Markdown section fragments, with no monolithic per-mode prompt files. The assembler does not enumerate variants; it resolves keys supplied by the caller through file conventions. Tuning an already-classified provider/model family is therefore a drop-in file change. Classifying a genuinely new family still requires updating **`family.go`**.

**Layout and naming conventions** (paths are relative to **`internal/prompts/sections/`**):

| File | Purpose |
|------|---------|
| **`<mode>/manifest`** | Base structure: section IDs, one per line, in render order. |
| **`<mode>/manifest.<variant>`** | Optional per-variant structure override (replaces the base ID list). |
| **`<mode>/<id>.md`** | Shared fragment for section **`<id>`**. |
| **`<mode>/<id>_<variant>.md`** | Optional variant-specific fragment override. |

**`<mode>`** is one of the five fixed session modes (**`agent`**, **`plan`**, **`docs`**, **`ask`**, **`debug`**). **`<variant>`** is any provider family or per-model slug resolved by the caller (for example **`anthropic`**, **`openai`**, **`deepseek`**, **`gpt-oss`**, or a model slug). The assembler does not enumerate variant names; family detection remains in **`family.go`**.

**Resolution** for a render with variants most-specific-first (for example `[model-reference-slug, API-model-slug, family]`, or `[model-reference-slug, API-model-slug, deepseek, family]` for a DeepSeek id):

1. **Structure** — the first variant that has a **`<mode>/manifest.<variant>`** file supplies the section ID list; otherwise **`<mode>/manifest`** (the base) is used. Unknown modes fall back to the **`agent`** manifest.
2. **Content** — for each section ID, the first existing fragment wins, trying **`<mode>/<id>_<variant>.md`** across variants in order, then the shared **`<mode>/<id>.md`**. A section ID that resolves to no file is silently skipped, so the base manifest can list an optional **`notes`** slot that is only rendered when a variant supplies **`notes_<variant>`** (provider guidance spliced in right after the header).

**Tuning a classified provider family** (fragment-only change):

- *Agent* (same body, family-specific guidance): drop **`sections/agent/notes_<family>.md`**. The base manifest already lists the **`notes`** slot.
- *Plan* (override some sections): drop **`sections/plan/<id>_<family>.md`** for each section you want to override (for example **`howto_<family>`**), plus optional **`notes_<family>`**. The base plan manifest is reused.
- *Ask* (restructure the body): drop **`sections/ask/manifest.<family>`** with the reordered/new section IDs, then the **`<id>_<family>.md`** fragments for each ID.
- *Per-model* overrides work the same way. The configured model-reference slug resolves first, followed by the resolved API-model slug and then the ordered family chain: **`deepseek`** first for DeepSeek ids; for a distill id such as **`deepseek-r1-distill-qwen-*`**, a recognized distilled base family replaces the serving provider's family rather than being followed by it. This lets a provider-neutral file such as **`model_notes_gpt-oss-20b.md`** work for both **`ollama/gpt-oss-20b`** and **`neuraldeep/gpt-oss-20b`**. A **`<id>_<model-slug>.md`** or **`manifest.<model-slug>`** fragment overrides less-specific content for that model.

The built-in gpt-oss prompts use a shared Harmony-aware family fragment plus separate **`gpt-oss-20b`** and **`gpt-oss-120b`** profiles in all four modes. The 20B profiles favor short, explicit, independently verifiable steps; the 120B profiles use broader cross-file synthesis while keeping visible output concise.

The shared footer fragment (tools, skills, rules, instructions, memory, UTC) and the agent body sections are single-sourced this way, which is what prevents the per-family drift that previously dropped the read/search and background guidance from every agent family fork.

Each fragment may use Go **`text/template`** with the **`TemplateData`** fields documented in **`loader.go`** (**`{{.CWD}}`**, **`{{.Tools}}`**, **`{{.Skills}}`**, **`{{.Rules}}`**, **`{{.Memory}}`**, **`{{.TodoList}}`**, **`{{.PlanContext}}`**, **`{{.DiscardedPlans}}`**, **`{{.Instructions}}`**, **`{{.UTCNow}}`**); use **`{{if .X}}...{{end}}`** for sections that must be omitted when empty. Custom on-disk prompts configured under YAML **`prompts.dir`** keep the legacy one-file-per-mode shape (default file names **`agent.md`** / **`plan.md`** / **`docs.md`** / **`ask.md`**, overridable via **`prompts.agent_prompt`** / **`plan_prompt`** / **`docs_prompt`**) and bypass section assembly entirely.

### LLM Provider (`internal/llm`)

Abstracted interface for LLM backends. Configured via `config.yaml`.
The Anthropic serializer omits an assistant history row when it has no replayable non-whitespace text, tool use, or signed thinking block and a later message follows it. A signature without thinking text cannot be replayed and must not become an empty text block. A trailing unreplayable assistant row, or a tool result immediately after one, is refused before contacting Anthropic: omitting it could turn an earlier assistant answer into a continuation prefix, and the tool result has no replayable tool use to answer. The row remains in the session transcript; this wire projection does not change the agent's recovery or retry allowance.

The resilient wrapper (**`resilient.go`**) repeats a call up to **`agent.llm_retry_max`** times when **`isRetryableLLMError`** says the failure belongs to the attempt, not to the request: HTTP **`429`**, **`408`**, **`500`**, **`502`**, **`503`** and **`504`**; a transport failure with no status while nothing reached the caller (an unexpected EOF, a connection reset, an HTTP/2 stream the peer reset - `stream error: stream ID N; INTERNAL_ERROR; received from peer`, as net/http prints it, with no `http2:` prefix - a **`GOAWAY`**, or an HTTP/2 connection the health check closed: **`http2: client connection lost`**); and a request that never left the client - a TLS handshake that timed out or a dial that did not complete (**`isDialFailure`**: a timeout, no route, a temporary DNS failure). The dial check runs ahead of the **`context.DeadlineExceeded`** gate, because a dial timeout matches that sentinel just like the caller's own timer; the caller's timer is ruled out earlier by the **`ctx.Err()`** check in **`callWithRetry`**. A cancellation, an unknown host and any failure after deltas were emitted stay final.

The providers built for every turn share one transport per proxy setting (**`transport.go`**), so a request reuses the previous turn's connection instead of opening a TLS session of its own. The transports come from the proxy helpers of **`proxy_http_client.go`** - the response-header timeout, the environment and system proxy, the HTTP/2 health check - and each client wraps its transport in the debug and connection-trace layer; the pool key follows the proxy variables and the system proxy in effect.

The stall guard (**`stream_idle_guard.go`**, **`agent.llm_stream_idle_timeout_ms`**) wraps the provider rather than the transport and is re-armed by the chunks the stream readers hand on, **`Progress`** frames included, so a gateway's keep-alive comments do not hold a dead stream open. The Codex backend answers its stream with no `Content-Type`; the provider-level guard needs no header to recognise and watch that stream. It sits outside the resilient wrapper, so its clock spans a replayed attempt, and cuts with an error **`IsStreamStalled`** recognises, next to the text already delivered. What the turn then does - carry the answer on, re-issue a call that showed nothing, wait out a silent provider - is the ReAct loop's (**`docs/contributing/react-agent.md`**); **`llm.IsTransientProviderError`** tells it which failures after text are worth carrying on. These are decisions the fork keeps over upstream: **`.claude/rules/upstream-divergences.md`**.

Supported backends (see **`docs/getting-started/configuration.md`** for shapes):
- OpenAI and OpenAI-compatible HTTP APIs (**`type: openai`**)
- Anthropic (**`type: anthropic`**)
- NeuralDeep hub (**`type: neuraldeep`**; OpenAI-compatible, fixed endpoint)
- Ollama and other local OpenAI-compatible stacks (**`api_base`**)

### Tools Registry (`internal/tools`)

The **tool types and registry mechanics** live in **`internal/tooling`** (`Tool`, `Env`,
`Registry`, JSON `ParseArgs`, **`AllToolDefinitions`**). The **`internal/tools`** package is the
composition root (`NewRegistry` wires everything) and exposes the same APIs via type aliases so
call sites such as **`internal/agent`** keep importing **`tools`** only.

- **`internal/tools/web`** - **`http_request`** (`http_request.go`: the curl-like tool, `ParseHTTPRequest` is the one validated value the tool sends and the permission gate in **`internal/permission/http.go`** decides on; `client.go`: the shared client - transport per route (proxy, certificate check), redirect policy, per-hop guard), **`websearch`** (several engines asked in parallel behind the `searchFn` seam, each reporting `ok` / `empty` / `blocked` / `error` so a backend that was turned away is named rather than counted as nothing found; merge deduplicated by normalised URL, relevance gate against decoy result sets) and **`webfetch`** (fetch public `http(s)` pages, readability + Markdown; SSRF guards)

Built-in implementations are grouped in subfolders under **`internal/tools/`**:

- **`internal/tools/fs`** - path helpers (`paths.go` with `ResolvePath`, `CheckInsideCWD`,
  `PathEscapesCWD`, `ToolPathsEscapeCWD`) and tools (`read.go` **`read`**, **`glob.go`** **`glob`**,
  **`grep.go`** **`grep`**, **`print_tree.go`** **`print_tree`** (directory tree, read-only), **`write.go`** **`write`**, **`edit.go`** **`edit`**, **`patch.go`**
  **`apply_patch`**, **`mkdir`**, **`rmdir`**, **`touch`**, **`rm`**, **`mv`**).
  **`grep`** uses a system **`rg`** when one is available (the pattern is passed to it untouched)
  and otherwise falls back to the built-in Go walker/matcher in **`search.go`**. **`glob`** uses
  the same built-in walker when **`rg`** is unavailable, so filesystem discovery also works in
  Windows and distroless binaries without sidecar executables.
  **Fork-specific:** a **non-ASCII pattern always uses the built-in engine**, which decodes each
  file through **`decodeText`** (**`text_encoding.go`**) first, so Cyrillic searches match
  **Windows-1251** sources as well as UTF-8 ones. System **`rg`** matches raw bytes and would
  silently miss them. ASCII patterns still go to **`rg`** (faster, honors **`.gitignore`**);
  files above **`maxDecodedSearchFileBytes`** (8 MiB) stream as UTF-8 without the decode step.
  Note that **`rg`** also cannot answer an ASCII pattern against **UTF-16**, whose ASCII
  characters are not single bytes on disk; such files are reached through the built-in engine.
- **`internal/textenc`** - the one place a file's encoding is decided, shared by prompt
  attachments (**`internal/session/promptfiles.go`**) and every file tool. Tiers: byte-order
  marks (**UTF-8/16/32**), a UTF-8 fast path, a binary guard, **chardet** detection run twice
  (whole input, then only the lines carrying non-ASCII bytes, so a mostly-ASCII source with
  Russian comments is not dragged onto ISO-8859-1), and finally the system **ANSI code page**
  (**`platform.DecodeANSI`**, Windows only). **`Decode`** also reports the **`Encoding`** so
  **`write`** / **`edit`** / **`apply_patch`** put a file back byte for byte, mark included.
  **Fork-specific:** **`internal/tools/fs`** adds one last rung after all of those,
  **Windows-1251**, so a legacy file the detector cannot name still reads as text - which is
  what this layer always did unconditionally. Prompt attachments do **not** get that rung: an
  undecodable attachment is refused with **`ErrNotDecodableText`** rather than inlined as noise.
- **`internal/platform`** - shared host shell detection: **`pwsh` → `powershell` → `cmd`** on Windows and **`bash` → `sh`** elsewhere; also renders the prompt environment context.
  It also starts every child process windowless on Windows (**`HideConsoleWindow`**,
  **`hidewindow_windows.go`**). The desktop shell links with **`-H=windowsgui`** and owns no console, so
  Windows hands each console child one of its own - with a visible window and a taskbar button. A turn
  starts those in bursts (git for the workspace chips, ripgrep behind a search tool, the shell behind
  **`run_command`**, an MCP stdio server), which is why a row of windows used to blink open and shut on
  the desktop. **`CREATE_NO_WINDOW`** keeps the console and drops the window, so the code page
  **`DecodeOutput`** reads is unchanged; it is a deliberate no-op when this process does own a console,
  where the child inherits the terminal the operator is watching. Every spawn site calls it, and
  **`hidewindow_guard_test.go`** walks the tree to fail a new **`exec.Command`** that forgets to.
- **`internal/tools/shell`** - **`run_command`**, bound to the shared detected shell and documented to the model with platform-appropriate command examples.
  A **foreground** command that outlives its timeout is **not** killed: **`foreground.go`** starts it in a detached process group with its own **`cmd.Wait`**, and at the deadline **`bgtask.Pool.Adopt`** takes it over, **`switchwriter.go`** redirects its output into the task sink with everything captured so far flushed in first, and the tool answers with the task id followed by that output. Killing was wrong twice over: a dev server is doing exactly what was asked, and a grandchild holding the output pipe kept **`cmd.Wait`** from ever returning. The result is **`(string, nil)`**, not an error, because the agent loop discards the result string when a tool errors - which is what used to throw the captured output away.
- **`internal/tools/svn`** - Subversion working copy tools (**`svn_info`**, **`svn_status`**, **`svn_diff`**,
  **`svn_log`**, **`svn_list`**, **`svn_add`**, **`svn_revert`**, **`svn_resolve`**, **`svn_update`**,
  **`svn_commit`**, **`svn_switch`**, **`svn_merge`**, **`svn_checkout`**) over **`internal/svnws`**.
  Registered only when **`vcs.svn.enable`** is on (default) **and** an svn client is installed; the
  registry is rebuilt every prompt turn, so unchecking the setting removes them without a restart.
  Mutating tools require permission; detection is independent of git, so a branch folder that also
  holds a git repository works with both.
- **`internal/tools/todo`** - todo/plan list (**`foxxycode_todo_plan_read`**, **`foxxycode_todo_plan_replace`**,
  **`foxxycode_todo_plan_archive`**, **`foxxycode_todo_item_add`**, **`foxxycode_todo_item_remove`**,
  **`foxxycode_todo_item_update`**, **`foxxycode_todo_item_move`**)
- **`internal/tools/spawn_agent.go`** - **`spawn_agent`**, delegation of a self-contained task to a subagent
  (registered when **`subagents.enable`**). The tool only forwards to the **`tooling.Env.SpawnAgent`** hook
  that **`internal/agent`** wires, so the registry stays below the session layer; the runtime, the project
  trust check and the child session live in **`internal/agent/subagent.go`**, **`internal/subagents`** and
  **`internal/session`**. It is offered in **`agent`**, **`plan`** and **`debug`** turns and never in **`ask`**
  or **`docs`**. See **`docs/features/subagents.md`**.

**Tool exposure** - **`internal/agent/toolsets.go`** defines a **`ToolSet`** name allowlist per mode. An **empty** `ToolSet` means no registry filtering. **Plan** and **Docs** use fixed registry allowlists; **`ModeAllowsMCPTools`** separately limits MCP exposure to Agent and Plan.

Agents see:

- **`agent`** mode - every built-in registered by **`internal/tools.NewRegistryFor`** (filesystem, shell, todo, optional scheduler tools, **`websearch`**, **`webfetch`**, **`question`**, **`plan_exit`**, etc.) plus MCP tools from connected servers.
- **`plan`** mode - **`read`**, **`glob`**, **`grep`**, **`print_tree`**, **`websearch`**, **`webfetch`**, **`run_command`**, **`question`**, **`plan_write`**, **`plan_list`**, **`plan_read`**, **`spawn_agent`** (a child of a plan-mode parent stays in plan mode), and the read-only **`svn_info`** / **`svn_status`** / **`svn_diff`** / **`svn_log`** / **`svn_list`**, plus MCP tools. General workspace writes, todo tools and scheduler tools are not advertised to the LLM. Memory tools belong only to the memory subagent's registry, never to an ordinary session's registry.
- **`docs`** mode - **`read`**, **`glob`**, **`grep`**, **`websearch`**, **`webfetch`**, **`question`**, **`docs_write`**, and **`docs_edit`**. It receives neither **`run_command`** nor MCP tools, so its only built-in mutations are the guarded Markdown writers.

The Docs writers accept only **`.md`** paths inside the session CWD, reject paths that escape after resolving symlinks, and protect **`internal/prompts/`**. **`docs_write`** requires **`overwrite: true`** before replacing an existing file; **`docs_edit`** requires a non-empty exact **`oldString`** that is unique unless **`replaceAll`** is set. The Docs prompt also treats review-only requests as non-mutating and requires an explicit user request before changing documentation.

`run_command`, optional write paths, out-of-tree paths, and interactive **`question`** flows still coordinate with the client (**`session/request_permission`** for destructive paths; HTTP streaming uses **`event: question`** plus **`POST /foxxycode/sessions/{id}/question`**).

### Messenger Gateway (`external/gateway`)

The gateway is a separate process entry point (`foxxycode gateway`) that lets messenger bots (Telegram today, others via the same interface) drive the same session manager and ReAct loop used by `foxxycode acp` and `foxxycode http`.

Compiled only when built with **`-tags gateway.telegram`** (Telegram) or **`-tags gateway`** (all adapters). Without these tags the `foxxycode gateway` subcommand is present but returns a "not compiled" error.

**Key packages:**

| Package | Role |
|---------|------|
| `external/gateway` | `Adapter` interface, `Hub`, `Start()` entry point |
| `external/gateway/access` | Access control: `CanAccess`, `EffectiveAccess`, `EffectiveIsolation` |
| `external/gateway/sessionstore` | `Store`: maps stable chat/user keys to FoxxyCode session IDs; `Reset` on `/clear` |
| `external/gateway/telegram` | `Bot` (polling, trigger rules, ACL), `Sender` (implements `acp.UpdateSender`) |

**Data flow for one incoming message:**

1. Adapter receives raw update, normalises it to `IncomingMessage`.
2. `access.CanAccess` rejects the message if the user fails the configured access level.
3. `sessionstore.SessionKey` derives a deterministic string key from gateway name, chat ID, user ID, and isolation mode.
4. `store.Get(key)` returns the current FoxxyCode session ID for that key (creating one on first use).
5. `manager.EnsureHTTPSession` loads or creates the session bundle.
6. `manager.HandleSessionPromptWithSender` runs the ReAct loop with the adapter's `Sender`.
7. `sender.Flush()` sends accumulated text back to the chat.

**Extending with a new adapter** — implement `gateway.Adapter`, add a `Sender` that satisfies `acp.UpdateSender`, tag files with `//go:build gateway || gateway.<name>`, append to `Start()`. See [`docs/surfaces/gateway.md`](../surfaces/gateway.md) for the full walkthrough.

### Optional `external` tool packages (scheduler, memory)

Some features live under **`external/`** and define tools that are **not** registered through **`internal/tools.NewRegistry`**, but still use the same **`internal/tooling.Tool`** shape as the core harness.

**Contract (mirror `external/scheduler/tools/job_get.go`):**

1. **One tool per file** - a package-local constructor returns **`*tooling.Tool`** with **`Definition`** (name, description, **`InputSchema`**) and **`Execute`** in one place. **`Execute`** takes **`context.Context`**, JSON args as a string, and **`*tooling.Env`** (use **`CWD`** or other fields when the tool needs session context; pass **`&tooling.Env{}`** when unused).
2. **JSON schema maps** - prefer **`map[string]interface{}`** for **`InputSchema`** and **`[]interface{}`** for **`required`** and enum lists so OpenAI and Anthropic marshaling stay consistent with existing scheduler tools.
3. **`register.go`** - collects constructors. **`external/scheduler/tools`** exposes **`RegisterTools`** for the main agent registry. **`external/memory/tools`** exposes **`PersistTools`** and **`RecallTools`**, which **`external/memory.Tools`** hands to **`internal/agent`** for the registry of the memory subagent (a child session the runtime starts per user turn), never for an ordinary session.
4. **Naming** - scheduler files use the **`job_*.go`** prefix; memory tool bodies use the **`mem_*.go`** prefix; **`external/memory/tools`** keeps **`env.go`**, **`names.go`**, **`register.go`** without the **`mem_`** prefix.

### MCP Client (`internal/mcp`)

Connects to external MCP servers declared in two files (the global
`${FOXXYCODE_HOME}/mcp.json` and the project `./.foxxycode/mcp.json`, which overrides a name)
plus servers specified in `session/new`. `config.yaml` declares none: an old
`mcp_servers` list is moved into the global file on load (`internal/config/legacy_keys.go`),
and the session manager watches that file (`ReloadMCPDeclarations`).
Transports (dispatched by `mcp.Connect` over a shared `transport` interface):
- stdio - local subprocess, newline-delimited JSON-RPC; the process lifetime is
  transport-owned (the connect ctx only bounds the handshake)
- streamable HTTP (`type: http`) - JSON-RPC POSTs answered as JSON or SSE
  chunks, `Mcp-Session-Id` round-trip, automatic legacy-SSE fallback
  (capability: `mcpCapabilities.http`)
- legacy HTTP+SSE (`type: sse`) - GET event stream announcing the POST
  endpoint (capability: `mcpCapabilities.sse`)

`mcp.Probe` backs the `/foxxycode/mcp` management API (connect, `tools/list`,
close); `manage.go` resolves which file owns a server for enable/disable
persistence. Tools from MCP servers are appended to the LLM tool list in
**`agent`**, **`plan`**, and **`debug`** modes (see **`internal/agent/react.go`**),
filtered per turn by the disable switches. Ask and docs never receive MCP tools.

### Skills loader (`internal/skills`)

Loads `SKILL.md` from the default skill folders and then the extra `skills.dirs` (see `docs/features/skills.md`). The defaults, always read, lowest → highest priority: **`${HOME}/.agents/skills`** (shared with `npx skills`/`npx skillsbd`), the project's **`.agents/skills`**, **`${FOXXYCODE_HOME}/skills`** (FoxxyCode's own), the project's **`.foxxycode/skills`**; each entry of `skills.dirs` comes after them (`config.Skills.SearchDirs`, a folder named twice read at its last place). The **standard delivery** - the skills the binary carries in **`internal/skills/bundled/`** - is prepended below all of them, and is also written into **`~/.foxxycode/skills`** on first sight (**`internal/skills/seed.go`**), so the copy on disk is what a session actually reads and the in-binary one is the fallback for a home that could not be written.

### Subagents (`internal/subagents`)

Loads subagent definitions - markdown files with YAML frontmatter whose body is a child agent's role - from four default folders, always read (**`${HOME}/.agents/agents`**, **`${CWD}/.agents/agents`**, **`${FOXXYCODE_HOME}/agents`**, **`${CWD}/.foxxycode/agents`**), and then the extra **`subagents.dirs`** (**`config.Subagents.SearchDirs`**; later dirs override earlier ones by name, a folder named twice is read at its last place, and the three built-ins **`general`**, **`explore`** and the hidden **`crossreview`** sit below all of them), decides each file's **scope** on canonical paths (**`project`** inside the workspace, **`user`** elsewhere), holds the **trust receipts** for project-scope files (**`TrustStore`**, **`<home>/subagents-trust.json`**, keyed by canonical workspace, name and file digest; policy **`subagents.project_trust`**), bounds concurrent runs with a process-wide **`Limiter`**, and renders the **catalog** (the prompt block for the parent model, the table for **`foxxycode agents list`**, the rows for **`GET /foxxycode/subagents`**). It also owns the pure narrowing rules: permission mode never widens, the child's tool set is an intersection with the parent's, timeouts resolve like the pool's. The package knows nothing about sessions or the loop; **`internal/agent/subagent.go`** applies its decisions, runs the child through the session manager and registers the run in **`internal/bgtask`** with **`Pool.Launch`**. Guide: **`docs/features/subagents.md`**.

### Hooks (`internal/hooks`)

Loads operator **lifecycle hooks** - commands that read one JSON document on stdin and answer with an exit code plus optional JSON on stdout - from the files of **`hooks.files`** (defaults **`${FOXXYCODE_HOME}/hooks.json`**, the workspace's **`.claude/settings.json`** and **`.claude/settings.local.json`** for compatibility, **`${CWD}/.foxxycode/hooks.json`**), in Claude Code's file shape (**`definition.go`**: event -> matcher groups -> command handlers with `timeout`, `async`, `failClosed`, `args` for the exec form, `commandWindows`). **`matcher.go`** applies Claude Code's matcher rules (exact list or unanchored regex) with tool-name aliases, so `Bash` matches **`run_command`** and `mcp__server__tool` matches an MCP tool. **`loader.go`** decides each file's **scope** on canonical paths (**`project`** at or under the workspace, **`user`** elsewhere) and holds project files under **`hooks.project_trust`** the way MCP declarations and subagent definitions are held: **`trust.go`** keeps the receipts (**`<home>/hooks-trust.json`**, keyed by canonical workspace, workspace-relative file and digest; **`foxxycode hooks list|trust|untrust`**, **`GET /foxxycode/hooks`**, **`POST /foxxycode/hooks/trust|untrust`**), **`catalog.go`** renders the rows those surfaces show, and a held file is reported once per session as a `notice`-level UI log row. **`runner.go`** builds the payload (session fields plus event fields), runs the matching handlers one after another with the session cwd, the `FOXXYCODE_*` / `CLAUDE_PROJECT_DIR` environment, a timeout and a detached process group through **`internal/platform`**, and merges their answers into one **`Outcome`** (the most restrictive decision wins; `updatedInput` chains; every `additionalContext` is kept; a crash or timeout is a non-blocking error unless the handler fails closed). The package knows nothing about sessions or the loop; **`internal/agent/hooks.go`** builds the runner per turn and **`executeToolCall`** consults it: `PreToolUse` before the permission gate (deny, allow past the prompt, force the prompt, rewrite the arguments, add context), `PostToolUse` / `PostToolUseFailure` after the tool. **`Run`** fires `UserPromptSubmit` before the prompt becomes a message (a block rejects the prompt; context goes into the `## Hook context` block of the system prompt), the loop fires `Stop` before `end_turn` (a block submits the reason as the next user message, at most `hooks.stop_loop_limit` times per turn), **`CompactSession`** fires `PreCompact` (veto) and `PostCompact`, and **`session.Manager`** fires `SessionStart` on `session/new` and `session/load`, storing the returned context on the session (`hookContext` in `session.json`). **`subagent.go`** fires `SubagentStart` (a block refuses the spawn, context is prepended to the child's task) before a child starts and `SubagentStop` after its turn, and the permission gate fires `Notification` (`permission_prompt`) before asking the client. Guide: **`docs/features/hooks.md`**; design record: **`docs/plans/hooks.md`**.

### Rules engine (`internal/rules`)

Discovers `.mdc` / `.md` rules from one project folder under session CWD - the first of `.foxxycode/rules`, the tool-neutral `.agents/rules` (system id `agents-dir`), `.cursor/rules`, `.claude/rules` and `.codex/rules` that holds a rule file, so another agent's mirror of the same rules is never loaded next to it - plus the operator's own **`${FOXXYCODE_HOME}/rules`** (system id `user`), which applies in every workspace and loses a file name clash to the project. The `AGENTS.md` and `DESIGN.md` documents ([agents.md](https://agents.md/) convention) come in three layers that no setting turns off (**`project_docs.go`**, **`agents.go`**): the agent home's pair, then the workspace's, both in the system prompt, and the nested pair of every folder on the way down to a file a filesystem tool or a mention reaches, attached to that tool result or user message. The rules that always apply go into **`{{.Rules}}`** separately from skills, after the first two layers, and the files of `instructions.files` into **`{{.Instructions}}`** after them; every file once, by its real path (**`DocKey`**). The standing parts are rendered once per rules generation of the session (a compaction, a config reload or a workspace switch starts the next one), so they do not move the cached system message, and **`internal/agent/system_prompt.go`** places them in whatever template the turn runs on, appending the documents a template did not print. See **`docs/features/rules.md`**.

The extension selects the dialect (**`markdown.go`**): `.mdc` is read as a Cursor rule (`description`, `globs` as a comma-separated string or list, `alwaysApply`, default manual), `.md` as a Claude Code rule (`paths`; unconditional without them). Headers are read as YAML first, then by a lenient line reader, because Cursor's own `globs: **/*.go` is not valid YAML. Globs use doublestar syntax anchored at the session cwd (`Rule.Root`, **`MatchGlob`**).

Activation uses globs, **`alwaysApply`**, **`@mention`** and filesystem tool paths (`MatchScoped`: a `read`/`edit`/... targeting a matching file, or a path in a nested `AGENTS.md` subtree, activates the rule); see **`docs/features/rules.md`**. A rule a tool call activates rides in that call's result (**`llm.Message.Rules`**, **`internal/agent/rules_activation.go`**), and a rule a mention brings - one the user names, one a mentioned path activates - in that user message (**`internal/agent/mentions.go`**); neither enters **`{{.Rules}}`**, and each comes once until a compaction folds it away.

### Mentions (`internal/mention`)

The one grammar of **`@`** references (**`grammar.go`**: paths relative, absolute, under **`~`** or above the workspace, quoted paths, line ranges **`:N-M`** and **`#L`**, folders, **`@session:`** / **`@rule:`** / **`@agent:`** / **`@foxxycode:`**, web pages; every reading of an ambiguous token, longest first, with the one that exists on disk winning), path resolution against a session's workspace (**`paths.go`**), the workspace index for completion (**`index.go`**: **`git ls-files`** in a checkout, a walk elsewhere, cached per root and rebuilt when a mention starts), fuzzy ranking (**`fuzzy.go`**) and the **`<foxxycode_attachment>`** element a resolved mention is written as, with its display twin **`ForDisplay`** (**`attachment.go`**). Pure: no sessions. **`internal/session/mentions.go`** resolves a prompt's mentions once, when the message is sent - a file, a folder listing, another session's digest, a rule, a subagent, a plan, a page of the built-in documentation, a web page through the fetcher **`internal/tools/web`** registers - and **`mention_search.go`** answers completion for the console, the web UI and a remote console (**`GET /foxxycode/mentions`**); **`mention_check.go`** runs the same resolver dry, reading nothing, so the web composer highlights only a mention sending would attach (**`POST /foxxycode/mentions/check`**). **`internal/agent/mentions.go`** renders the attachments into the user message and adds the rules the mentioned paths activate to that same message, so no mention moves the system prompt. The web composer's twin of the grammar is **`external/ui/src/ui/skills/draftAt.ts`**; both are tested against **`internal/mention/testdata/grammar_cases.json`**. See **`docs/features/mentions.md`**.

### Built-in documentation (`internal/docs`)

The pages of **`docs/nav.yaml`** are embedded by **`docs/embed.go`** (package **`docs`** at the root of the tree, the only place the embed pattern can reach them from), in English and in the Russian translation under **`docs/ru/`**, and read by **`internal/docs`**: **`LoadLang`** / **`For`** (**`Default`** for English) build the **`Library`** of groups and pages of one language, each page split into headings with the anchors GitHub gives them (**`Anchor`**, which **`internal/docsgen`**'s link check uses too, so an anchor the check accepts is one every reader finds). A section's canonical anchor is positional - the English heading's anchor at that place answers in both languages - and **`Resolve`** accepts either spelling. A page's links are rewritten for a reader outside the repository (**`foxxycode:<slug>#<anchor>`** between pages, GitHub at the release tag for images and repository files). **`Search`** ranks sections with BM25F over the page title, the section heading and the text, the index built once per language on first use; **`Resolve`** turns every spelling of a page into the page and its anchor; **`Page.Read`** returns a page or a section under a budget of characters with the offset to continue at. Pure: it reads only the embedded tree. The consumers are the tools **`foxxycode_docs_search`** / **`foxxycode_docs_read`** (**`internal/tools`**), the **`@foxxycode:`** mention (**`internal/session/mentions.go`**, **`mention_search.go`**), **`GET /foxxycode/docs*`** (**`external/httpserver/docs_http.go`**), the console's help (**`external/cli/docs_modal.go`**) and **`foxxycode docs`** (**`cmd/foxxycode/docs.go`**). See **`docs/features/built-in-docs.md`**.

### Config (`internal/config`)

YAML-based configuration. Resolution uses **`FOXXYCODE_HOME`** (default **`~/.foxxycode`**), **`FOXXYCODE_CWD`**, **`FOXXYCODE_CONFIG`**, optional **`config.yaml`** in the process working directory when **`$FOXXYCODE_HOME/config.yaml`** is absent, and CLI flags (see **`docs/getting-started/configuration.md`** and **`README.md`**).

### Diagnostics (`debug`)

An opt-in layer that makes a turn inspectable (`config.Debug`, off by default). `debug.enable` forces the process logger to debug level, turns on raw LLM HTTP capture and the LLM connection trace, and starts a per-session trace; `debug.capture_llm` gates the raw bodies alone. Full guide: **`docs/operate/debugging.md`**.

The three moving parts:

- **Runtime log level.** The logger is built once over a shared **`slog.LevelVar`** (**`internal/logger`**), so **`PUT /foxxycode/config`** re-levels the live handler through **`Server.ReplaceConfig`** instead of rebuilding the logger. Toggling diagnostics needs no restart.
- **Raw LLM capture.** A debug **`http.RoundTripper`** wraps every provider client in **`HTTPClientForOptionalProxy`** (**`internal/llm/debug_transport.go`**), so openai, anthropic, codex, and neuraldeep are covered uniformly. Bodies are capped at 16 KB for the log while the provider still receives them whole, and the response is **teed as it is read** so SSE streams are not buffered. Request **headers are never logged**, which keeps provider API keys out of the log; request **bodies are**, and they carry the whole conversation.
- **Connection trace.** The same wrapper follows each request at the network level (**`internal/llm/net_trace.go`**): the route through a proxy, DNS, dial, SOCKS handshake, proxy `CONNECT`, TLS, connection reuse, first byte, a heartbeat while it is silent, and how it ended. It logs no bodies and no headers. The agent's guards cancel a call with a cause of their own (**`internal/agent/llm_call_log.go`**), so the trace names who cut a request.
- **Trace.** The ReAct loop emits `turn_start` / `llm_request` / `llm_response` / `tool_start` / `tool_finish` through **`internal/agent/debug_emit.go`**. Each event is appended to **`<session>/debug_trace.jsonl`** (**`internal/session/debug_trace.go`**) and forwarded as an ACP **`DebugUpdate`**, which the HTTP bridge emits as SSE **`event: debug`**. **`GET /foxxycode/sessions/{id}/debug`** returns the persisted timeline. Tracing is best-effort: a write error is logged and never breaks a turn.

This is unrelated to the **`debug`** session mode below; the mode changes the model's behaviour, this layer changes what FoxxyCode records.

## Session Modes

### `agent` mode (default)
- Full tool access (read, write, run commands)
- Executes tasks end-to-end
- Requests permission before destructive operations
- Suitable for: code generation, refactoring, debugging

### `plan` mode
- Narrow **registry** tool surface enforced by **`internal/agent.ToolSetForMode("plan")`**
- **`read`**, **`glob`**, **`grep`**, **`print_tree`**, **`websearch`**, **`webfetch`**, **`run_command`**, **`question`**, **`spawn_agent`** (a child of a plan-mode parent stays in plan mode), the **`plan_*`** document tools and the rest of the allowlist ([Operating modes](../features/modes.md#plan) has the whole list), plus any **MCP** tools from configured servers
- No built-in workspace writes or **foxxycode** todo tools in the advertised set (switch to **agent** for those)
- Like **ask**, the allowlist is also enforced at execution time (**`toolCallRefusedByMode`**, on the permission-resume path as well): a tool call outside the set, for example one replayed from history, is refused with a notice instead of being executed, and approving a pending call with **allow always** records no grant. MCP tool names pass the check and are left to **`callMCPTool`**
- Suitable for: design docs, specs, architecture planning, external research, and light shell or MCP inspection without offering full mutating builtins

### `docs` mode
- Closed documentation-maintenance surface enforced by **`internal/agent.ToolSetForMode("docs")`**
- Read/search/web/question tools plus guarded **`docs_write`** and **`docs_edit`** Markdown writers
- No shell, MCP, general filesystem mutators, plan tools, todo tools, scheduler tools, or memory tools
- Suitable for: evidence-based documentation reviews and explicit Markdown documentation updates without code changes

### `debug` mode
- Same unrestricted tool surface as **`agent`**: **`ToolSetForMode("debug")`** returns the empty (unrestricted) set, and MCP tools are exposed exactly as in agent mode
- The difference is the prompt (**`internal/prompts/debug.md`**): enumerate 5-7 possible sources, distill to the 1-2 most likely, validate with logging or a focused test before changing behavior, then confirm the diagnosis through the **`question`** tool before applying a fix
- Fixes stay minimal and targeted, and the temporary diagnostics are removed afterwards
- Ported from kilocode's **`debug`** primary agent, which likewise registers full permissions and keeps the discipline prompt-level
- Suitable for: root-cause analysis, intermittent failures, regressions, and any bug where a guessed fix is worse than none

### `ask` mode
- Read-only question-answering surface enforced by **`internal/agent.ToolSetForMode("ask")`** and re-checked at execution time: a call that names a tool outside the set (for example one replayed from history recorded in agent mode) is refused with a read-only notice instead of run
- Tools: **`read`**, **`keep_result`**, **`glob`**, **`grep`**, **`print_tree`**, **`websearch`**, **`webfetch`**, **`question`**, and **`load_skill`**
- No shell, no plan/todo/config tools, no MCP tools, no file/document writers, no scheduler or SSH tools, no browser automation, and no memory mutations (the memory subagent runs in recall-only mode)
- Suitable for: repository-grounded explanations, reviews, investigation, and user questions without changing project state

Mode switching:
- Client calls `session/set_config_option` with `configId` `mode` (preferred) or `session/set_mode` with `agent`, `plan`, `docs`, `ask`, or `debug`
- Agent sends `current_mode_update` and `config_option_update` when mode changes

## Directory Structure

Top level after **`git clone`** (folder name is arbitrary; **`foxxy-agent`** is common):

```
.
├── cmd/foxxycode/                   # CLI entry (acp, http, sessions, skills)
├── internal/                    # core harness (acp, session, agent, config, tools, …)
├── external/
│   ├── memory/                  # long-term memory subagent (`-tags memory`)
│   ├── httpserver/              # optional REST gateway (build tag http)
│   ├── ui/                      # Vite SPA sources (embedded when built with http+ui)
│   ├── scheduler/               # optional cron runner (build tag scheduler)
│   └── gateway/                 # messenger gateway (build tag gateway | gateway.telegram)
│       ├── access/              # ACL: CanAccess, EffectiveIsolation
│       ├── sessionstore/        # chat/user → session ID mapping
│       └── telegram/            # Telegram bot adapter (tgbotapi v5)
├── examples/                    # ACP and HTTP Python harnesses
├── docs/                        # guides (see docs/README.md)
├── Dockerfile
├── docker-compose.yml
├── docker-compose.dev.yml
├── config.example.yaml
├── go.mod
├── go.sum
└── README.md
```

Optional layers **`external/httpserver`**, **`external/ui`**, **`external/scheduler`**, and **`external/memory`** are omitted from the binary unless you pass the matching **Go build tags**; see **`docs/contributing/build.md`** and **`README.md`**. Long-term memory runtime behavior is toggled with **`memory.enable`** when the binary was built with **`memory`**.

## Shared retry allowance

Transport failures, empty answers and first-token reissues share `agent.llm_retry_max` extra attempts per model step (default 10). Tool progress or a new follow-up starts a new allowance. No-answer recovery replays the frozen request before adding one no-answer nudge; it preserves prompt-cache prefixes and does not consume `max_turns`. An exhausted allowance ends the retry, including a provider outage. Interrupted answers instead use the separate `llm_continue_max` turn budget and keep their existing continuation delays, even when `llm_retry_max` is zero. Loop guards, Stop hooks, fallback chains and quota-reset waits keep their own limits.

The built-in prompt sections also receive `ModelSwitch` and `BackgroundWake` capability flags. They explain user-requested model changes and completion wakes only when the corresponding capability is available.

### Stream frames cut inside JSON

The OpenAI-compatible, Codex and Anthropic readers classify an event that ends inside its JSON as a typed stream truncation. The decoder cause remains available for diagnostics. Before any output it may be retried; after output the existing continuation policy preserves the partial answer and excludes unfinished tool calls. A malformed frame that is not truncated is final, even when its bytes contain an HTTP status or transport-error phrase. Progress-only chunks still do not count as emitted output.
