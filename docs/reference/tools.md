# Tools

For `spawn_agent`, set `isolation: "worktree"` to give the child its own checkout. See [subagents](../features/subagents.md).

The built-in tools the model can call, their arguments, permissions and the modes that expose them. Names, argument names and permission flags are taken from the constructors under `internal/tools` and the optional packages; `internal/tools.NewRegistryFor` builds the registry from them, and `internal/agent.ToolSetForMode` in `internal/agent/toolsets.go` decides which definitions each mode sends to the model. Agent and debug modes are unrestricted; plan, docs and ask carry fixed allowlists, and restricted modes re-check their lists at execution time so a call replayed from history cannot cross them. The reasoning behind the modes is in [Operating modes](../features/modes.md#the-five-modes); how to add a tool is in [Custom tools](../contributing/custom-tools.md).

## Permissions

The Permission column uses the classes the gate in `internal/agent/react.go` applies under the session's permission mode (`ask` until another is chosen, `accept_edits`, `bypass`; see [Security and trust](../operate/security.md#permission-modes-and-prompts)):

- `none`: never prompts;
- `write`: the file-write class - prompts under `ask` unless the path was granted in this session, auto-approved under `accept_edits` and `bypass`;
- `command`: `run_command` - prompts unless the command is covered by `tools.command_allowlist` or a session grant (including the program-wide grants a prompt can store, see [Background tasks](../features/background-tasks.md#permissions)); `bypass` skips the prompt;
- `config`: `config_commit` and `config_rollback` - prompts under `ask` and `accept_edits`, since a commit can start MCP processes and change the permission policy itself; only `bypass` skips it;
- `http`: `http_request` - prompts under `ask` and `accept_edits` unless the destination is in `tools.http_request.allowlist` or was approved in this session and everything the request carries (local files, a proxy, an unchecked certificate, and under `ask` the file it saves) was approved with it; `bypass` skips it ([HTTP requests](../features/http-requests.md#permissions));
- `always`: tools that set `RequiresPermission` outside those classes - the permission mode does not change them, and only a PreToolUse hook answering `allow` skips the prompt.

## Files

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `read` | Read text with an optional 1-based line range, or list a directory; shared encoding detection supports UTF-16 and legacy code pages, and PNG, JPEG, GIF and WebP pictures are sent to multimodal models ([Images](../features/images.md)); other binary files are refused with type and size | `path`, `offset`, `limit`, `recursive`, `show_hidden`, `keep` | none | agent, plan, docs, ask, debug |
| `keep_result` | Mark a page already read or a grep result as useful so result eviction keeps it ([Context compaction](../features/compaction.md#result-eviction)) | `path`, `offset`, `limit`, `pattern` | none | agent, plan, docs, ask, debug |
| `glob` | Find files by glob pattern, newest first, at most 100 paths | `pattern`, `path` | none | agent, plan, docs, ask, debug |
| `grep` | Regular-expression search over file contents | `pattern`, `path`, `glob`, `case_sensitive`, `max_results`, `keep` | none | agent, plan, docs, ask, debug |
| `print_tree` | Print a directory tree like `tree` | `path`, `depth` | none | agent, plan, ask, debug |
| `edit` | Replace an exact text range; line endings are preserved | `path`, `oldString`, `newString`, `replaceAll` | write | agent, debug |
| `write` | Create or overwrite a file; parent directories are created | `path`, `content` | write | agent, debug |
| `apply_patch` | Apply a unified diff or a Codex V4A patch | `path`, `patch` | write | agent, debug |
| `mkdir` | Create a directory; `parents` works like `mkdir -p` | `path`, `parents` | write | agent, debug |
| `rmdir` | Remove an empty directory | `path` | write | agent, debug |
| `touch` | Create an empty file or refresh its modification time | `path`, `create_parents` | write | agent, debug |
| `rm` | Remove a file, or a whole tree with `recursive` | `path`, `recursive` | write | agent, debug |
| `mv` | Move or rename; destination parents are created | `src`, `dst` | write | agent, debug |

## Documentation (docs mode)

The two writers docs mode has instead of the file tools: Markdown files only, inside the working directory after resolving links, and never under `internal/prompts` (`internal/tools/docs_write.go`, `docs_edit.go`).

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `docs_write` | Create a documentation file, or overwrite one when `overwrite` is set | `path`, `content`, `overwrite` | none | docs |
| `docs_edit` | Replace an exact text range in a documentation file | `path`, `oldString`, `newString` | none | docs |

## Shell and background tasks

The `background_*` tools are registered only while `tools.background` is enabled (the default), and `preview_server` while `tools.preview_server` is enabled as well. `canvas_show` and `canvas_inspect` are registered while `tools.canvas` is enabled (the default). The guide is [Background tasks](../features/background-tasks.md#model-facing-surface).

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `share_file` | Copy one regular, non-symlink file from the workspace into the current persisted session as an immutable downloadable artifact. The copy is content-addressed, capped at 25 MiB (100 MiB per session), and does not enter model prompt content or transcript exports. It is unavailable to subagents. | `path` | always | agent, debug |
| `run_command` | Run a shell command in the workspace through the host shell; `background: true` returns a task id and wakes the agent on completion by default where available. A foreground command that outlives its timeout is handed to the pool and also wakes on completion by default; `notify_on_finish: false` disables either wake | `command`, `cwd`, `permission_rationale`, `timeout_seconds`, `background`, `notify_on_finish`, `expected_seconds` | command | agent, plan, debug |
| `worktree_open` | Move the session into the [worktree](../features/worktrees.md) that holds a branch, or open one for it (origin fetched; a new branch from the default branch, or with `base: "head"` from the commit the session is on); with `path` instead, enter an existing worktree, a detached one too, creating and fetching nothing. A `branch` written as `<remote>/<name>` opens the local `<name>` tracking that remote branch. A new worktree gets a copy of the ignored files the main checkout's `.worktreeinclude` names, listed in `included` | `branch` or `path`, `base` | always | agent, debug |
| `worktree_list` | List the worktrees of the session's repository, the main checkout first, with where each stands: branch, last commit, uncommitted and unpushed changes, ahead and behind the default branch, locked or gone, which one is the session's and which other sessions work in each | none | none | agent, plan, ask |
| `worktree_exit` | Move the session from its [worktree](../features/worktrees.md) back to the main checkout. `action` `auto` (the default) removes the worktree and its branch when it holds nothing of its own and keeps it otherwise, saying why in `kept`; `keep` keeps it; `remove` removes it or refuses: removal is refused with uncommitted changes unless `discard_changes` (they are kept as a snapshot under `refs/foxxycode/worktree-snapshots/`, which `git stash apply --index` brings back), and always on commits no branch, remote branch or tag holds, with initialised submodules or a git repository of its own inside it, for a locked worktree, while another session of this process or a background task works in it, and for a worktree FoxxyCode did not open; the branch goes too only when another branch, a remote branch or a tag holds every commit of it | `action`, `discard_changes` | always | agent, debug |
| `background_list` | List the session's background tasks with status, elapsed time and estimate | none | none | agent, plan, debug |
| `background_output` | Return the captured stdout and stderr of a task | `task_id`, `tail_lines` | none | agent, plan, debug |
| `background_wait` | Wait for a task to finish, bounded by a default and a maximum | `task_id`, `timeout_seconds` | none | agent, plan, debug |
| `background_stop` | Terminate a task and everything it spawned | `task_id` | none | agent, plan, debug |
| `background_reap` | Find and kill processes of this session that outlived the run which started them | none | always | agent, debug |
| `preview_server` | Serve a project directory on a free port and return its URL ([Preview server](../features/preview-server.md)); requires background tasks and preview_server to be enabled | `path`, `timeout_seconds` | none | agent, debug |
| `canvas_show` | Put an HTML page of the workspace on a `.canvas` board the web UI opens in its Files window, as a live frame at a device size or a custom one ([Canvas](../features/canvas.md)) | `path`, `file`, `title`, `device`, `width`, `height`, `root`, `frame` | none | agent, debug |
| `canvas_inspect` | Read what the browser running a canvas frame reported: load state, title, console errors and warnings, and uncaught exceptions | `file`, `frame`, `wait_seconds` | none | agent, debug |
| `ssh_run_command` | Run a command on a remote host over SSH, using the agent socket and then key files ([Configuration](../getting-started/configuration.md#ssh-remote-execution)) | `host`, `command`, `port`, `timeout_seconds`, `permission_rationale` | always | agent, debug |

## Web

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `websearch` | Ask several search engines at once and merge the results; each engine reports its own outcome ([Web search](../features/web-search.md)) | `query`, `page`, `max_results` | none | agent, plan, docs, ask, debug |
| `webfetch` | Download a public page and return its main text as Markdown; private networks and localhost are refused, every redirect included | `url`, `timeout_seconds`, `max_chars` | none | agent, plan, docs, ask, debug |
| `http_request` | Send any HTTP or HTTPS request, like curl, and return the status line, headers and body, or save the body to a file ([HTTP requests](../features/http-requests.md)) | `url`, `method`, `query`, `headers`, one of `body` / `body_base64` / `body_file` / `json` / `form` / `form_data`, `output_file`, `follow_redirects`, `proxy`, `verify_tls`, `timeout_seconds`, `permission_rationale` | http | agent, debug |

## Browser

The interactive browser drives a real Chrome or Chromium through chromedp and hands screenshots back to the model ([Browser tool](../features/browser-tool.md)). The tools exist only in a binary built with the `browser` tag and are registered while `browser.enable` is on (`internal/tools/browser`); a session gets its own browser process, closed with the session or by `foxxycode_browser_close`.

Actions that can capture a screenshot accept optional `screenshot` and
`screenshot_prompt` arguments. See [Working with screenshots](../features/browser-tool.md#working-with-screenshots)
for capture defaults, visual checks and how the request budget is applied.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `foxxycode_browser_navigate` | Open a URL; returns the resolved URL, console output and a screenshot | `url` | always | agent, debug |
| `foxxycode_browser_click` | Click an element or a viewport point | `selector` or `x`, `y` | always | agent, debug |
| `foxxycode_browser_navigate_back` | Move through the current tab's history | `direction` | always | agent, debug |
| `foxxycode_browser_fill_form` | Fill inputs, textareas, selects and checkboxes in one action | `fields` | always | agent, debug |
| `foxxycode_browser_press_key` | Send real key events, including modifiers | `key`, `selector` | always | agent, debug |
| `foxxycode_browser_select_option` | List options or select one by value or visible label | `selector`, `value`, `label` | always | agent, debug |
| `foxxycode_browser_drag` | Drag with mouse events between elements or coordinates | `from_selector` or `from_x`, `from_y`; `to_selector` or `to_x`, `to_y` | always | agent, debug |
| `foxxycode_browser_upload_file` | Attach local files to a file input | `selector`, `path` or `paths` | always | agent, debug |
| `foxxycode_browser_wait_for` | Wait for text, its disappearance, a selector or a delay | `text`, `gone_text`, `selector`, `seconds` | none | agent, debug |
| `foxxycode_browser_handle_dialog` | Arm a one-shot response before triggering a dialog | `accept`, `prompt_text` | always | agent, debug |
| `foxxycode_browser_tabs` | List, open, select or close tabs | `action`, `tab`, `url` | always | agent, debug |
| `foxxycode_browser_resize` | Change the viewport size or reset it with zero dimensions | `width`, `height` | always | agent, debug |
| `foxxycode_browser_find` | Find matching lines in the text page outline | `query` | none | agent, debug |
| `foxxycode_browser_network` | List requests or read a response body | `what`, `filter`, `id` | none | agent, debug |
| `foxxycode_browser_route` | Mock responses, remove or list mocks, toggle offline mode | `action`, `url_substring`, `status`, `content_type`, `body` | always | agent, debug |
| `foxxycode_browser_storage_set` | Set, delete or clear localStorage, sessionStorage or cookies | `scope`, `action`, `key`, `value` | always | agent, debug |
| `foxxycode_browser_fill` | Replace the value of an input or textarea matching a selector | `selector`, `text` | always | agent, debug |
| `foxxycode_browser_hover` | Move the mouse over an element, revealing hover menus and tooltips | `selector` | always | agent, debug |
| `foxxycode_browser_scroll` | Scroll an element into view or the window by pixel offsets | `selector`, `x`, `y` | always | agent, debug |
| `foxxycode_browser_evaluate` | Evaluate a JavaScript expression in the page and return its JSON result | `expression` | always | agent, debug |
| `foxxycode_browser_screenshot` | Capture the current page | `screenshot_prompt` | none | agent, debug |
| `foxxycode_browser_read_page` | Outline the page as one line per element with a selector to act on it, no screenshot | `interactive_only` | none | agent, debug |
| `foxxycode_browser_inspect` | Report storage and cookies, load timing or memory without touching the page | `what` | none | agent, debug |
| `foxxycode_browser_page_log` | Console output, uncaught exceptions and failed network responses since the last report | none | none | agent, debug |
| `foxxycode_browser_close` | Close the session's browser and release the Chrome process | none | none | agent, debug |

## Subversion

Working-copy tools for a workspace that is an SVN checkout; they are registered while `vcs.svn` is on and a client is installed (`internal/tools/svn`). The write class applies to every command that changes the working copy or the repository, and each takes the paths it acts on explicitly, so a nested git clone in the same folder is never swept in.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `svn_info` | Branch, repository URL, working copy root and revision of the session folder | none | none | agent, plan, debug |
| `svn_status` | Working copy status in svn's columns | `paths` | none | agent, plan, debug |
| `svn_diff` | Unified diff of the working copy, or between revisions | `paths`, `revision` | none | agent, plan, debug |
| `svn_log` | Revision history of the working copy, a path or a URL | `target`, `limit` | none | agent, plan, debug |
| `svn_list` | Repository entries, for example the branches directory | `target` | none | agent, plan, debug |
| `svn_add` | Schedule the listed paths for addition (`--parents`) | `paths` | write | agent, debug |
| `svn_update` | Bring the working copy up to date; an empty `paths` updates the session folder recursively | `paths`, `revision` | write | agent, debug |
| `svn_commit` | Commit the listed paths with a message | `paths`, `message` | write | agent, debug |
| `svn_revert` | Discard local changes in the listed paths | `paths` | write | agent, debug |
| `svn_resolve` | Mark conflicted paths resolved | `paths`, `accept` | write | agent, debug |
| `svn_switch` | Point the working copy at another branch in place | `branch` | write | agent, debug |
| `svn_merge` | Merge another branch into the working copy | `source`, `revision` | write | agent, debug |
| `svn_checkout` | Check a branch out into its own folder | `branch`, `destination`, `revision` | write | agent, debug |

`websearch` asks the engines named in `tools.websearch.engines` (Brave then Bing by default) and reports each one's outcome next to the results, so an engine that answered a challenge page is named rather than counted as nothing found; a search where every engine was turned away fails instead of returning an empty list. Which engines exist, how the relevance gate discards an unrelated result set, and how to point it at your own SearXNG: [Web search](../features/web-search.md).

`http_request` is the tool for everything else over HTTP: APIs, services on localhost, uploads and downloads. It refuses no address, which is why it is gated; `webfetch` shares its client and differs in the SSRF guard, the fixed `GET` and the Markdown conversion ([HTTP requests](../features/http-requests.md#webfetch-on-the-same-client)). Headers the operator wants on every request, such as a browser `User-Agent`, go into `tools.http_request.default_headers`, which only `http_request` sends and a call's own `headers` override ([Default headers](../features/http-requests.md#default-headers)).

## Interaction, skills and subagents

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `question` | Ask the user one or more multiple-choice questions and wait for the answers; a typed answer is offered unless `custom` is `false` | `questions[]` of `header`, `question`, `options[]` (`label`, `description`), `multiple`, `custom` (default `true`) | none (the turn waits for the user) | agent, plan, docs, ask, debug |
| `load_skill` | Load the full instructions of a catalogued skill by name; registered only while `skills.auto_discovery` is on ([Skills](../features/skills.md)) | `name` | none | agent, plan, ask, debug |
| `foxxycode_docs_search` | Search FoxxyCode's own documentation, built into the binary, with BM25 over the sections, in English or Russian ([Built-in documentation](../features/built-in-docs.md#the-agents-tools)) | `query`, `limit`, `lang` | none | agent, docs, ask, debug |
| `foxxycode_docs_read` | Read a page or a section of that documentation, or its contents without a page, in the turn's language unless `lang` names one; long pages come in parts | `page`, `offset`, `lang` | none | agent, docs, ask, debug |
| `spawn_agent` | Delegate a self-contained task to a subagent, waiting for its report or running it as a background task. A detached child wakes the parent on completion by default where available; `notify_on_finish: false` disables it. `resume` continues a finished run in its own child session instead of starting over ([Subagents](../features/subagents.md#the-spawn_agent-tool)) | `agent`, `prompt`, `description`, `model`, `reasoning`, `background`, `expected_seconds`, `timeout_seconds`, `notify_on_finish`, `resume` | none itself; the child's own calls prompt through the parent | agent, plan, debug (the child of a plan-mode parent stays in plan mode); hidden in docs and ask, and at `subagents.max_depth` except within these delegating modes when an effective built-in or user-scope `spawns` allowlist keeps it for exactly one extra level; hidden where no runtime exists |
| `switch_model` | Change the model or reasoning level only when the user asks; applies from the next request for the session by default, or only this turn with `scope: turn` ([Session settings](../features/session-settings.md#changing-the-model-on-request)) | `model`, `reasoning`, `scope` (`session` or `turn`) | none | agent, docs, ask, debug; never offered to a subagent |

## Todo checklist

The session's plan document as a checklist, persisted in the bundle and shown as the ACP `plan` update ([Sessions](../features/sessions.md#the-todo-checklist)). Agent and debug modes only.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `foxxycode_todo_plan_read` | Read the checklist without changing it; with no checklist it answers with a note that none is active and names `foxxycode_todo_plan_replace`, never an empty result | none | none | agent, debug |
| `foxxycode_todo_plan_replace` | Replace the whole checklist from Markdown | `markdown` | none | agent, debug |
| `foxxycode_todo_plan_archive` | Finalise the checklist: incomplete items are marked completed and the plan is archived | none | none | agent, debug |
| `foxxycode_todo_item_add` | Add one item, at the end or after an index | `content`, `status`, `after_index` | none | agent, debug |
| `foxxycode_todo_item_remove` | Remove one item by zero-based index | `index` | none | agent, debug |
| `foxxycode_todo_item_update` | Change the content or the status of one item | `index`, `content`, `status` | none | agent, debug |
| `foxxycode_todo_item_move` | Move one row | `from_index`, `to_index` | none | agent, debug |

## Design plans

Plan documents live at `plans/<slug>.plan.md` inside the session bundle ([Operating modes](../features/modes.md#plan-mode-and-the-plan-document), [ACP protocol](../reference/acp-protocol.md#design-plans-plan-mode)).

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `plan_write` | Write or replace a plan document | `slug`, `content` | none | agent, plan, debug |
| `plan_list` | List the plan documents of the session | none | none | agent, plan, debug |
| `plan_read` | Read one plan document | `slug` | none | agent, plan, debug |
| `plan_exit` | Switch the session from plan mode to agent mode | none | none | plan (dropped under `tools.plan_no_self_run`), agent, debug |

## Context

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `compact_context` | Fold the older history into a summary so the session keeps fitting the model's context window ([Context compaction](../features/compaction.md#the-model-can-ask-for-it)) | `instructions`, `model` (the summariser for this one call, passed only when the user named one: a configured model id, its name without the provider, or a part of one that matches exactly one) | none | agent, plan, debug; not in ask (whose tools stay read-only) or docs; hidden when `compaction.enable` is false |

## The session's own filing

The title a conversation is listed under and the tags it is grouped by ([Sessions](../features/sessions.md#tags-and-the-archive)). The session the tool files is the one it runs in - a subagent files its own child session, never its parent's.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|------|---------|-------------------|------------|-------|
| `session_describe` | Read the session's title and tags, and change either; called with no arguments it only reports them | `title`, `tags`, `add_tags`, `remove_tags` | none | every mode: it writes the session's own filing and nothing a reader of the workspace could see change |

## Self-configuration

Staged edits to the live `config.yaml` ([config.yaml reference](../reference/config.md#agent-self-configuration)). The editing family is offered only when the surface wired a configuration reloader; without one, `config_get` is the only member left.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `config_get` | Read a redacted value by dotted uci-style path; `.` is the whole file | `path` | none | agent, plan, debug |
| `config_changes` | List the staged commands a commit would apply | none | none | agent, plan, debug |
| `config_set` | Stage uci-like commands against the active file: `set <path>=<value>`, `add_list <path>=<value>`, `del_list <path>=<value>`, `delete <path>` | `commands[]` | none | agent, debug |
| `config_revert` | Discard staged commands, all of them or those under a path | `path` | none | agent, debug |
| `config_commit` | Validate the batch, snapshot the previous file and apply; hot-reloads the running process | none | config | agent, debug |
| `config_rollback` | Restore the snapshot written by the last commit | none | config | agent, debug |

## Scheduler

Compiled in with the `scheduler` tag and registered only while the scheduler is enabled (`internal/tools/scheduler_hook.go`, `external/scheduler/tools/register.go`). `job_id` is the file basename; every per-job tool takes `scope`, `user` (default, `${FOXXYCODE_HOME}/scheduler`) or `project` (`<session cwd>/.foxxycode/scheduler`, a job that runs only once the operator approved it; no tool approves one); the job fields are those of the frontmatter ([Scheduler](../operate/scheduler.md#tools-when-scheduler-is-enabled)). Agent and debug modes only.

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `foxxycode_scheduler_jobs_list` | List the user jobs and the project jobs of the session's workspace and of the workspaces the scheduler runs, each with its scope and trust | `include_body` | none | agent, debug |
| `foxxycode_scheduler_job_get` | Load one job | `scope`, `job_id` | none | agent, debug |
| `foxxycode_scheduler_job_runs` | List the runs of a job, newest first: the task under the job session, the run session that holds the transcript, trigger, status and timing | `scope`, `job_id`, `limit` | none | agent, debug |
| `foxxycode_scheduler_job_create` | Create a job file | `scope`, `job_id`, `description`, `schedule`, `paused`, `cwd`, `model`, `mode`, `agent`, `permission_mode`, `body` | always | agent, debug |
| `foxxycode_scheduler_job_replace` | Replace every field of a job | `scope`, `job_id`, `description`, `schedule`, `paused`, `cwd`, `model`, `mode`, `agent`, `permission_mode`, `body` | always | agent, debug |
| `foxxycode_scheduler_job_patch` | Change only the given fields, optionally renaming the job | `scope`, `job_id`, `new_job_id`, `description`, `schedule`, `paused`, `cwd`, `model`, `mode`, `agent`, `permission_mode`, `body` | always | agent, debug |
| `foxxycode_scheduler_job_pause`, `foxxycode_scheduler_job_resume` | Set or clear `paused` | `scope`, `job_id` | always | agent, debug |
| `foxxycode_scheduler_job_delete` | Delete a job, its `.state` sidecar and its run history when no run is in flight | `scope`, `job_id` | always | agent, debug |
| `foxxycode_scheduler_job_run` | Start one run now, as a background agent task under the job session; answers with the task and the run session | `scope`, `job_id` | always | agent, debug |
| `foxxycode_scheduler_job_cancel` | Stop the run of a job that is in flight | `scope`, `job_id` | always | agent, debug |

## Memory subagent

With the `memory` tag, every user turn starts a memory subagent, a child agent run in the background task pool, and these are its tools: they are registered into that child's registry only (`internal/agent/memory_hooks.go`, `external/memory/tools`), so the main model never sees them. A recall-only child (an ask-mode turn) gets the first three, every other child all six. Paths are `scope:relative/path.md` ([Long-term memory](../features/memory.md#the-tools)).

| Tool | Purpose | Arguments (short) | Permission | Modes |
|---|---|---|---|---|
| `foxxycode_memory_search` | Rank the notes under the chosen roots against a query | `query`, `scope` | none | memory child |
| `foxxycode_memory_list` | List directories and notes one level under a path | `path` | none | memory child |
| `foxxycode_memory_read` | Read one note | `path` | none | memory child |
| `foxxycode_memory_mkdir` | Create nested folders under a scope | `path` | none | memory child |
| `foxxycode_memory_save` | Write or overwrite a note | `title`, `body`, `scope`, `relative_path` | none | memory child |
| `foxxycode_memory_delete` | Delete a note or a folder with everything under it, never a root | `path` | none | memory child |

## MCP tools

Every enabled tool of every connected MCP server joins the same function-calling list under the name `server__tool`, with the server's own input schema and a description prefixed with `[server]` (`internal/mcp/client.go`; [MCP servers](../features/mcp.md#tool-namespacing)). Because `__` is the separator, a server name may not contain it. The definitions are appended in agent, plan and debug modes and never in docs or ask mode. Ask mode also refuses such a call at execution time; docs mode omits the definitions without an execution-time MCP refusal. A call whose name contains `__` bypasses the registry: the agent routes it to the owning server and applies the `default` output limit to the result. There is no built-in permission prompt for MCP calls; whether a server may start is the workspace trust decision, and the per-server and per-tool disable switches bound what a running server may do ([MCP servers](../features/mcp.md#permission-model)).

Such a call reads as an action like every built-in one rather than as its registry id: the transcript row and the console box say *calling `browser_navigate` on the MCP server `playwright`* (Russian: *запускаю browser_navigate на MCP-сервере playwright*), and the live status line spends its target on `playwright/browser_navigate`, since the generic verb cannot say what the call does. The `mcp__server__tool` spelling other agents use is read the same way. Beside the label the row names what the call acts on, from its `path`, `url` or `name` argument as for a built-in tool; a server that names its arguments otherwise falls back to the first one that reads as a label - single-line, not a body ([Web UI](../surfaces/web-ui.md#tool-call-card-bundled-spa-current)).

## What runs before a tool call

Operator hooks see every call, MCP tools included, before the permission gate and whatever the permission mode ([Hooks](../features/hooks.md#what-a-hook-answers)). A `PreToolUse` hook answering `permissionDecision: deny` stops the call; it is never executed and the model reads `blocked by hook: <reason>` as the tool result. `allow` skips the prompt a tool would otherwise raise, `ask` forces one even under `accept_edits` or `bypass`, and `updatedInput` replaces the argument object before the call runs. Several matching hooks all run, and the most restrictive decision wins.

A `toolsets[]` preset narrows the tools a session is offered with `tools` and `disallowed_tools`; a model names its preset, and a session can pick another with `/toolset` ([Toolsets](../getting-started/configuration.md#toolsets)), for a small-window local model that should not carry the schemas of tools it never calls. The names above are the names those lists take, and MCP tools match as `server__tool` or `server__*`. A call to a tool the request that produced it did not offer is refused after the mode's own check and before any hook or permission prompt, with `error: tool "<name>" is not offered: this session runs with the toolset "<name>" ...` as the result.

A subagent's tool set is narrowed from the parent's ([Subagents](../features/subagents.md#how-capabilities-narrow)): a definition's `tools` and `disallowed_tools` only remove names, and `question`, the five config editing tools and `plan_exit` are excluded from every child, so a child can neither ask the user nor rewrite the configuration nor leave plan mode. Results are capped by `tools.output_limits` before they reach the model, for built-in and MCP tools alike.
