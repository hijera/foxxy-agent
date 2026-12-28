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

Registering an executor with `handles` requires a configured Bearer token or the IDE launch credential in `X-FoxxyCode-IDE-Token`, even on loopback. IntelliJ passes a fresh key via `FOXXYCODE_IDE_EXECUTOR_TOKEN` on each launch. Local observers without `handles` need no key. The nonce prevents a blind local process from forging an outcome. Bearer authentication is not bypassed for remote or proxied callers. Coddy hook credentials are passed to helper processes through a token file, not process arguments. Installers create it with mode `0600` and reset those permissions on every install where POSIX modes are supported; other filesystems use their inherited access controls.

## IntelliJ

On Windows, the plugin leaves calls such as `rm` with `\notes.txt` or `mv` with a drive-relative destination like `C:notes.txt` to the agent. This keeps path resolution consistent with the permission check. After a failed save, IntelliJ restores the previous text only if both the document version and the text still match the tool's edit.

For `read`, the plugin supplies the editor text when a UTF-8 document has unsaved changes. Otherwise the agent reads directly from disk so it sees changes made outside the IDE even before the editor refreshes.

The plugin also handles `write` / `edit` / `apply_patch`, `plan_write`, `mkdir` / `rm` / `mv` / `touch`. FoxxyCode keeps `run_command` in its native runner so it can hand timed-out commands to the background pool or terminate the process group if adoption fails. IDE terminal interception is available only through Coddy hooks.

The pre-send `window.foxxycodeBeforeSend(snapshotId)` hook pushes open-buffer text before a composer POST. The snapshot is bound to the canonical project and to `metadata.ideSnapshotId` on that exact submission, which atomically consumes it once. A background or concurrent turn cannot read it, and ordinary selection updates do not replace it. The snapshot is capped at 8 KiB per buffer / 8 buffers / 32 KiB total. Unsaved or diverged buffers are not overwritten, and non-UTF-8 files stay with native tools.

With **Coddy 1.4.60 or newer**, the same execution switches use Coddy's synchronous `ToolExecute` hook. Disabling execution removes the corresponding handlers. Open-file tracking controls `FirstPrompt` separately. The first IntelliJ window starts `coddy serve -d` on the configured port (12345 when the setting is 0). IntelliJ checks the running dispatcher and worker in `<home>/serve.json`, including the home, host and port. Closing a window leaves the daemon running. With unchanged launch settings, Restart in the original project runs `serve restart`.

With **Coddy 1.4.95 or newer**, a second IntelliJ project can share this server on localhost in the embedded panel. Both windows must use the same binary and plugin extension with no extra launch arguments. Each window passes its own folder to new chats. Restart in the second project reconnects that window. If the plugin cannot verify a shared launch, use a separate home and port.

The compatibility frontend is installed through `serve --add-extension` and synchronized without deleting the working package first or blocking attachment on an optional update failure. Its project controls apply only to pages with `embed=intellij`. `plan_write` stays local to Coddy.

New local Coddy chats in IntelliJ use the project directory, even when the embedded browser remembers another folder or the project is in a Git worktree. Existing sessions keep their own directory. In Coddy 1.4.95 the built-in file creation tool is `write`. Calls to `write_file` fail as an unknown tool.

When IntelliJ saves a Coddy `edit`, `write` or `apply_patch` that changes the text of a project file, it opens the file for inline review. Under **Settings → Tools → FoxxyCode**, enable both **Apply file edits through the editor** and **Show native inline diffs**. Edits that Coddy performs directly bypass this review.

## VS Code

With **Coddy 1.4.60 or newer**, select the Coddy binary in `foxxycode.binaryPath`. The extension installs `ToolExecute` handlers for `write` / `edit` / `apply_patch` and applies them through `TextDocument` and `WorkspaceEdit`. Calls are serialized, document versions are rechecked before mutation, and a failed save rolls back only while the document still has the tool-produced version and text. A changed buffer is preserved, and a failed new-file save can leave a created file or modified buffer for the user to inspect. Canonical workspace containment includes symlink targets. Non-UTF-8 files, subagents and outside-workspace paths decline. Backend switches dispose native registrations, and settings changes update or remove Coddy hooks for the running backend's launch-time home.

`coddy serve` also runs every gateway, scheduler and relay enabled in `config.yaml`; the extension warns that restarting the backend or shutting down the extension stops those shared services too.

The full design record is [`docs/plans/ide-tool-delegation.md`](../plans/ide-tool-delegation.md).
