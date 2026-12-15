# Operating modes

A session runs in one of five modes: `agent`, `plan`, `docs`, `ask` or `debug`. The mode decides which tools the model is offered on a turn and, for `plan`, `docs` and `ask`, which calls may run at all. This page lists what each mode allows, how plan mode hands its document over to implementation, how restricted modes are enforced when a call executes, and how to switch on every surface. The mode is separate from the permission mode (`ask`, `accept_edits`, `bypass`), which decides when the agent prompts before a command or a file write; the two combine.

## The five modes

### `agent`

The default, made for implementing, refactoring, debugging and running things. The model is offered every built-in in the registry - the read tools of the other two modes plus file writes and edits, the shell with its background tasks, the todo checklist, the staged config tools, the plan tools and `spawn_agent` - and the tools of every connected MCP server. Which of those calls prompt you first is the permission mode's business, not the operating mode's.

### `plan`

Made for design documents, specs and the investigation that precedes a change. The model is offered a fixed allowlist:

- `read`, `keep_result`, `glob`, `grep` and `print_tree` for the repository;
- `websearch` and `webfetch` for the web;
- `run_command`, with `background_list`, `background_output`, `background_wait` and `background_stop`, so a slow read-only command need not be waited on;
- `question`, and the read-only `config_get` and `config_changes` (staging and committing a configuration change stay in agent mode);
- `plan_write`, `plan_list` and `plan_read` for the plan document, and `plan_exit`, which switches the session to agent mode and starts the implementation (dropped under `tools.plan_no_self_run`, so only **Run plan** can start it);
- `svn_info`, `svn_status`, `svn_diff`, `svn_log` and `svn_list` while `vcs.svn` is on;
- `load_skill`, and `spawn_agent`, whose child stays in plan mode;
- `compact_context`, to fold the history a long investigation piled up ([Context compaction](compaction.md#the-model-can-ask-for-it)), and `session_describe`, to file the session under a title and tags of its own ([Sessions](sessions.md#tags-and-the-archive));
- the tools of connected MCP servers.

No built-in file writes and no todo tools: once the plan is ready, implementation happens in agent mode. The same list is enforced again when a call runs (see [Plan and ask mode at execution time](#plan-and-ask-mode-at-execution-time)).

### `docs`

Made for writing and maintaining documentation. The model is offered `read`, `keep_result`, `glob`, `grep`, `websearch`, `webfetch`, `foxxycode_docs_search`, `foxxycode_docs_read` and `question`, plus `docs_write` and `docs_edit`, which create and edit Markdown files only - `README.md`, `AGENTS.md`, `DESIGN.md` and pages under `docs/` - and never source code or prompt templates, `session_describe` for the session's own title and tags, and `switch_model` for its model and reasoning level. No shell, no MCP tools, no `spawn_agent`. The system prompt comes from `docs.md` (`prompts.docs_prompt`).

### `ask`

Made for questions about the codebase, review, diagnosis and web research. The model is offered `read`, `keep_result`, `glob`, `grep`, `print_tree`, `websearch`, `webfetch`, `question`, `load_skill`, `foxxycode_docs_search`, `foxxycode_docs_read`, `session_describe` and `switch_model`, and nothing else: no shell, no plan, todo or config tools, no `spawn_agent`, no MCP tools. Filing writes only the session's title and tags. The same list is enforced again when a call runs, which separates ask from plan (see [Plan and ask mode at execution time](#plan-and-ask-mode-at-execution-time)).

### `debug`

Made for finding the cause of a failure before changing anything. The tool set is agent mode's - unrestricted, MCP tools and `spawn_agent` included - and the difference is the system prompt (`internal/prompts/sections/debug`): reproduce and observe first, list the plausible sources, confirm the leading one with a log line, an assertion or a focused test, state the diagnosis and ask before editing, then remove the scaffolding. It is unrelated to the `debug` diagnostics switch in `config.yaml` ([Diagnostics](../operate/debugging.md)).

The allowlists are fixed in `internal/agent.ToolSetForMode`; agent and debug modes are unrestricted. `load_skill` exists only while `skills.auto_discovery` is on, and `spawn_agent` only while `subagents.enable` is. A toolset - the one the session picked with `/toolset` or the one its model names - can narrow the offer further ([Toolsets](../getting-started/configuration.md#toolsets)); the mode's list always applies first and a toolset never adds a tool to it. The choice is stored with the session in `session.json`.

### What they share

The allowlists are fixed in `internal/agent.ToolSetForMode`; agent mode is unrestricted. `load_skill` exists only while `skills.auto_discovery` is on, and `spawn_agent` only while `subagents.enable` is; a subagent definition's own `mode` applies only under an agent-mode parent. Each mode renders its own system prompt from the embedded prompt sections (`internal/prompts/sections/<mode>`), replaceable through `prompts.dir` with `prompts.agent_prompt`, `plan_prompt`, `docs_prompt` and `ask_prompt` ([config reference](../reference/config.md#prompts)). The choice is stored with the session in `session.json`.

## Plan mode and the plan document

In plan mode the model records its design with `plan_write`, which writes `plans/<slug>.plan.md` into the session bundle: YAML frontmatter (`name`, `overview`, `todos`) and a markdown body. `plan_list` and `plan_read` find and reread those files. After every `plan_write` FoxxyCode publishes a `plan` session update whose checklist entries come from the frontmatter, so any ACP client shows a preview, and persists a `plan_document` row in `messages.json` for the web UI.

The web UI renders that row as the plan document card in the chat column:

- **Collapsed**: the title (`name`, else the slug, with the file path as tooltip), a one-line description, and **Discard** and **Run plan** in the footer.
- **Expanded**: the rendered markdown by default; the eye toggle switches to the markdown line editor, which holds the body without the frontmatter and autosaves through `PUT /foxxycode/sessions/{id}/plans/{slug}` about 600 ms after the last keystroke. The pane grows with the document instead of scrolling inside itself.
- **Discard** (`DELETE` on the same route) marks the plan discarded: the card stays in the transcript, muted, with its controls disabled, and the plan leaves the plan-mode system prompt.
- **Run plan** sends the next prompt with `metadata.runPlanSlug` (`_meta` `foxxycode.dev/runPlanSlug` over ACP): FoxxyCode switches the session to agent mode, injects the plan body into the system prompt and runs the turn. The switch is the session's like `/agent`: a mode override armed with `--once` or `--count=N`, `/plan` or `/ask`, ends with it, so the plan is carried out in agent mode and never under the plan or ask tool set ([Session settings](session-settings.md)). A session in ask mode refuses to run a plan (below). The session todo list is not filled from the plan. The plan body stays with that turn for as long as it can still be continued - a turn stopped on a permission prompt renders its system prompt again when the answer arrives, so the text is held in the bundle (`pending_plan_context.json`) and released once the turn is over.
- In the read-only transcript of a subagent child the card has no footer and its editor is read-only.

The portable route, for a client without that hook, is to switch to agent mode and mention `@plans/<slug>.plan.md` in the prompt. Details: [Web UI](../surfaces/web-ui.md#plan-document-card-plan-mode-transcript), [ACP protocol](../reference/acp-protocol.md#design-plans-plan-mode).

![The plan document card in the web UI, with Discard and Run plan](../assets/plan-document-card-dark-1280.png)

*The card `plan_write` leaves in a plan-mode chat: the plan's name and summary with Discard and Run plan; the model's answer below repeats the plan.*

## Plan and ask mode at execution time

Both restricted modes limit what the model is offered, and both check every tool call against their list again when it is about to execute. A model can replay a call from earlier history recorded in another mode, or name a tool it was never shown, and a provider can ignore the list it was given. A call outside the set is not executed:

- the tool result is `error: tool "write" is not available in Ask mode because it is not read-only` in ask mode, and `error: tool "write" is not available in Plan mode because it is outside the plan tool set; the user can switch to Agent mode to use it` in plan mode. The model is re-prompted with that refusal;
- over HTTP the stream carries the call as cancelled with the same text;
- approving such a pending call with *allow always* records no grant, and the same check runs when a permission answer resumes the call, so a write approved after the session moved to plan or ask mode is refused too.

The two modes differ in MCP tools. Ask offers none, so it refuses every `server__tool` name. Plan offers the tools of the connected servers, so an MCP name passes the mode check and the MCP layer decides as in agent mode: a call to a server that is not connected, or to a tool that its disable switches turned off, is rejected there ([MCP servers](mcp.md#permission-model)).

The rest of the ask boundary follows from its read-only tool set. A `metadata.runPlanSlug` on `POST /v1/responses` with `model` `ask` is answered with `409` before the turn starts, and the same hook over ACP is refused with an error. A `@plans/<slug>.plan.md` mention is inlined as reading material rather than run, also in a turn that `/ask --once` or `--count=N` puts in ask mode and in a turn that `/agent --once` lends an ask session. The memory subagent recalls but never saves. `spawn_agent` is not offered, so an ask turn cannot delegate. The deterministic operator commands typed as the prompt (`/compact`, `/plugin`) are outside this boundary. The happy paths are `features/plan_mode.feature`, `features/ask_mode.feature` and `features/ask_mode_http.feature`.

## Switching on each surface

| Surface | How |
|---|---|
| Web UI | the **Mode** pill in the composer, next to **Model**, or `/agent`, `/plan`, `/ask` and `/debug` in the slash menu; the choice is saved for the session and travels as the top-level `model` of `POST /v1/responses`. `/docs` opens the built-in reader; choose `docs` editing mode from the pill |
| Console | `/mode` in the chat (any mode the agent advertises), `/agent`, `/plan`, `/ask` or `/debug`, or `--mode` at launch, which also combines with `-c`, `--resume` and `-p`; in `--remote` mode the choice changes the server session |
| ACP | `session/set_config_option` with `configId` `mode` and any of the five mode ids (preferred), or the legacy `session/set_mode` with `modeId`; the agent answers with `current_mode_update` and `config_option_update`, and `session/new` advertises all five in `configOptions` and `modes` |
| HTTP API | `model` set to a mode id on `POST /v1/responses` or `POST /v1/chat/completions`; `GET /v1/models` lists the five with `owned_by` `foxxycode`, and `metadata.model` picks the backend |
| Telegram | `/agent`, `/plan`, `/ask` or `/debug` changes the session mode |
| Scheduler | `mode:` in the job file frontmatter, `agent` when omitted |

Every command also takes `--once` or `--count=N`, which switches the mode for the next turn or the next N turns and then returns to the session's own: `/plan --once how would you split this package?` plans one answer and leaves the session in agent mode. The commands work the same over ACP and HTTP, sent as the start of the prompt text ([Session settings](session-settings.md)).

A one-shot run picks the mode the same way: `foxxycode --mode ask -p "..."` answers without touching the workspace. Surface guides: [Console (TUI)](../surfaces/console.md), [Web UI](../surfaces/web-ui.md), [ACP protocol](../reference/acp-protocol.md), [HTTP API](../reference/http-api.md), [Telegram gateway](../surfaces/gateway.md), [Scheduler](../operate/scheduler.md).
