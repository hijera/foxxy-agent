# IDE tool delegation

A connected IDE client can execute a tool call instead of the agent. The editor plugin declares its capabilities and canonical project on the event-stream subscription, receives the call, performs it through the editor and returns the result. The model sees an ordinary tool call and result; only where the work happened changes.

For filesystem writes, edits land in the editor's **document model**, ride its **undo stack**, and can be reviewed in a native diff. A buffer with unsaved changes is a conflict, never a write target.

## How it works

1. The plugin subscribes to **`GET /foxxycode/ide/events?handles=write,edit,apply_patch&workspace=/abs/project`**. `handles` names executable tools (`*` covers every delegable tool, including MCP names such as `server__tool`). Runtime-owned tools — todos, questions, background tasks, subagents, configuration and session/model tools — always stay local. `workspace` is the canonical project path. A subscription without `handles` only watches events; an execution subscriber without a matching workspace receives no calls.
2. The agent sends **`event: tool_execute`** to exactly one capable subscriber in that workspace: `{type, toolCallId, sessionId, tool, args, nonce, cwd, deadline, path, before, after}`. `args` is a **JSON-encoded string containing the effective arguments after PreToolUse rewrites**. `cwd` resolves relative paths. `deadline` is epoch milliseconds after which the client must not start work. Filesystem write calls carry the resolved `path` / `before` / `after` preview computed by the same local transforms. Other clients never see the request or nonce. Full queues are skipped. If no matching client accepts delivery, the agent runs the tool locally.
3. The client answers **`POST /foxxycode/ide/tool-result`** with `{toolCallId, nonce, status, output?, error?}`:
   - **`handled`** — the client owns the outcome; `output` is the result and `error` is the failure text for the model;
   - **`not_handled`** — the client did no work and declines; the agent runs locally.

PreToolUse/PostToolUse hooks, the permission gate, result persistence, output limits and transcript bookkeeping remain in force. Generic ToolExecute handlers run before IDE delegation and produce the same file-edit and plan bookkeeping as local execution.

## Fallback and uncertain outcomes

Delegation is best-effort only **before work starts**:

- no capable subscriber in the session workspace, a full queue, or `not_handled` before work — local execution;
- a filesystem preview that fails validation, cannot be read, or is not valid UTF-8 for the JSON wire — local execution through the agent's `textenc`-aware tools;
- a turn cancelled before dispatch — no work starts;
- subagents never delegate.

After a request has been delivered, the outcome may be uncertain. A 60-second timeout, cancellation, lost transport, or an exception after mutation **never causes a local retry**. The agent returns a handled error telling the model to inspect the command or file effect before retrying. A result that won the race with cancellation is used; a later answer receives `409`, not a false `204`. A client that starts after `deadline` must not run the call.

## Client requirements

- Declare only tools the client can execute and the correct `workspace`.
- For `write` / `edit` / `apply_patch`, compare the document with `before`, ignoring BOM and line-ending style. Apply `after` through the document model when they match. On a dirty or diverged buffer answer **`status:"handled"`** with the conflict in **`error`**, so the model re-reads; never silently apply to stale text.
- Recheck the document version immediately before mutation. After mutation begins, save failures return a handled unknown-outcome error and the original text is restored where possible.
- Echo `nonce`. Missing fields are `400`; an unknown call or wrong nonce is `409`.

## Trust

Direct loopback clients may call `/foxxycode/ide/*` without bearer credentials. The nonce prevents a blind local process from forging an outcome. Bearer authentication is not bypassed for remote or proxied callers. Coddy hook credentials are passed to helper processes through a token file, not process arguments. Installers create it with mode `0600` and reset those permissions on every install where POSIX modes are supported; other filesystems use their inherited access controls.

## IntelliJ

The plugin delegates `write` / `edit` / `apply_patch`, `read` from editor buffers (including unsaved text), `plan_write`, `mkdir` / `rm` / `mv` / `touch`, and bounded foreground `run_command` in an IDE terminal. **Terminal interception (beta)** is off by default and delegates only commands with an explicit `timeout_seconds` from 1 through 50; an omitted value or a value above 50 keeps the native timeout/background-adoption behavior. When the session has an enabled background task pool, FoxxyCode runs commands locally even with an explicit timeout so that a command that outlives it gets a task ID. Terminal markers are unique per run, and a partially submitted command never falls back to a second native run. Each tool has a Settings switch, and changing those switches resubscribes the client with the new handles.

The pre-send `window.foxxycodeBeforeSend(snapshotId)` hook pushes open-buffer text before a composer POST. The snapshot is bound to the canonical project and to `metadata.ideSnapshotId` on that exact submission, which atomically consumes it once. A background or concurrent turn cannot read it, and ordinary selection updates do not replace it. The snapshot is capped at 8 KiB per buffer / 8 buffers / 32 KiB total. Unsaved or diverged buffers are not overwritten, and non-UTF-8 files stay with native tools.

With **Coddy 1.4.60 or newer**, the same execution switches use Coddy's synchronous `ToolExecute` hook. The first window starts `coddy serve -d` on the configured port (12345 when the setting is 0); later windows attach and closing a window detaches. Restart with the identical signature uses `serve restart`; changed launch settings require stopping the old daemon first when its endpoint is still running. Cached attachments are health-checked. The compatibility frontend is installed through `serve --add-extension` and synchronized without deleting the working package first or blocking attachment on an optional update failure. `plan_write` stays local to Coddy.

## VS Code

With **Coddy 1.4.60 or newer**, select the Coddy binary in `foxxycode.binaryPath`. The extension installs `ToolExecute` handlers for `write` / `edit` / `apply_patch` and applies them through `TextDocument` and `WorkspaceEdit`. Calls are serialized, document versions are rechecked before mutation, and a failed save rolls back only while the document still has the tool-produced version and text. A changed buffer is preserved, and a failed new-file save can leave a created file or modified buffer for the user to inspect. Canonical workspace containment includes symlink targets. Non-UTF-8 files, subagents and outside-workspace paths decline. Backend switches dispose native registrations, and settings changes update or remove Coddy hooks for the running backend's launch-time home.

`coddy serve` also runs every gateway, scheduler and relay enabled in `config.yaml`; the extension warns that restarting the backend or shutting down the extension stops those shared services too.

The full design record is [`docs/plans/ide-tool-delegation.md`](../plans/ide-tool-delegation.md).
