<!--
  English twin of CHANGELOG.md, for the project website. The IDE renders only the Russian
  CHANGELOG.md in its Change Notes tab. Keep the same `##` headings from the top down and the
  same `**Title.**` entries in each section; older releases may stay untranslated below the last
  section here. Rules: .claude/rules/release-changelog.md. Checks: changelog_twin_test.go.
-->

# FoxxyCode plugin changes

## Unreleased — 2026-12-28

**Chat attachments.**
Large screenshots reach the model as smaller copies. The chat keeps the originals. If an attachment cannot be sent, the message returns to the composer, including when you add it to the queue.

When a file name is too long or contains invalid characters, the session saves the copy under a safe name. The message keeps the original name. If the attachment cannot be saved, you see an error before the request reaches the model. If the preview fails, the saved original still goes through. Pictures attached to `/compact` or a rejected prompt no longer appear in the next message. A rejected attachment or an invalid chat title leaves your tool preset unchanged.

**Continuing a long task.**
When a single turn fills the model’s context window, the agent can summarize earlier steps and continue working. This also helps when the request still exceeds the limit after `/compact`. An empty reply no longer triggers another summary of the same step.

**Tools in Ask, Plan and Docs.**
Before running a tool, the agent checks whether the current mode allows it. A tool used in a previous mode can no longer bypass that check.

**Sending messages while the agent is busy.**
You can send a follow-up as soon as the Stop button appears. In Steer mode the agent can answer several follow-ups together. Choose After turn to run each message separately in the order you sent it. Press Tab to use the other mode for one message.

**Recovering drafts.**
If the server refuses a message or the queue is full, messages and attachments return to the original draft in order, ahead of any newer text. A new chat that reuses a deleted chat’s ID no longer inherits its draft or title. If a branch is unavailable, the start screen keeps your draft and branch selection for a retry.

**Checking files outside the open tabs.**
The agent keeps the current file list if a hook blocks a write or the write is cancelled before it starts.
The agent now gets a reminder that other files can exist in the project and should check the requested path before reporting a missing file.

**Reading files changed outside the IDE.**
The agent reads the current file from disk after an external edit. Unsaved changes in the editor still take priority.

## 0.3.79 — 2026-12-26

**Test the provider connection before saving.**
During setup, **Test connection** requests the provider’s model list using your current proxy settings. If the proxy is unreachable or the list is empty, the wizard explains the problem. Your settings are saved only when you choose **Save and continue**. If the recommended model is missing, choose a chat model even when the list has only one entry. You can also type a model ID and save it while the list loads in the background. Switching providers clears the previous API key and custom address. With a blank OpenAI-compatible address, you can use **Refresh** even if the key field is empty. The wizard checks the NeuralDeep domain before loading models or saving settings. Restarting setup keeps your other providers and models. Loading the catalog no longer changes a model ID you typed.

With a blank API address on the OpenAI-compatible card, only **Refresh** requests models from OpenAI. Refreshing the list keeps your chosen model ID. An invalid address blocks requests. The connection check can use an environment key on the default route or a saved endpoint with the same proxy.

The picker highlights the selected model even when two IDs look alike. Changing the proxy preserves image support. Closing the picker clears the typed key. NeuralDeep sign-in now finishes when the status check is slow, and saving waits for sign-out to complete.

**The first provider form stays open.**
In **Settings → LLM providers**, adding or importing the first provider now opens the form without a React #185 error.

## 0.3.78 — 2026-12-23

**Safer upstream checks for forks.**
If you maintain a FoxxyCode fork, `check-remote` verifies the upstream address without printing it. Reports hide passwords and tokens even when the URL separator is mistyped. Fetching upstream tags preserves fork tags with the same names.

## 0.3.77 — 2026-12-23

**FoxxyCode updates in OpenIDE.**
Each new FoxxyCode release automatically submits the same cross-platform ZIP to the OpenIDE marketplace that you can download from GitHub Releases. Once published, you can install the update in OpenIDE under Settings → Plugins.

## 0.3.76 — 2026-12-21

**FoxxyCode remembers when you skip provider setup.**
The provider picker stays closed after you choose “Skip for now” or if any model already has a configured provider. Each FoxxyCode profile remembers this choice even when the server port changes. If saving the choice fails, you can retry or close the picker for this launch. Setup checks the selected NeuralDeep domain and requires credentials for the official OpenAI and Anthropic API hosts. You can reopen it from Settings → Appearance → Restart onboarding.

## 0.3.75 — 2026-12-21

**Reopened chats.** Reloading settings no longer replaces the mode of a reopened chat with its old value. Quoted attachment examples in summaries stay as text.

**Plan cards.**
Plan changes now show the affected item in a card. You can still see removed and archived items in chat history.

**Resuming an interrupted answer.**
When a connection drops, the chat rejoins words split across attempts and keeps line breaks between list items. Files from an interrupted answer stay with that turn. If you send a clarification while the answer is being written, it still includes files prepared earlier in the turn. If the agent shares an updated file, both versions appear as separate cards. Reopening a chat preserves spaces between parts of an answer and shows filenames alongside pasted images.

**Shared sessions.**
When you change the toolset in another window, the next message in this window keeps your choice.

## 0.3.74 — 2026-12-20

**One installer for the Windows x64 desktop app and CLI.**
Download the MSI from GitHub Releases to install both programs without administrator rights. Open FoxxyCode from the Start menu or run `foxxycode` in a new terminal. The separate ZIP downloads are still available.

## 0.3.73 — 2026-12-19

**New contact email.**
For questions about the FoxxyCode plugin, write to hi-jera@yandex.ru. The plugin manifest now lists this address.

## 0.3.72 — 2026-12-19

**Downloads and installation on the FoxxyCode website.**
Choose the VS Code extension, JetBrains plugin, Windows app or console on the home page. Each download now has its own installation steps. The updated comparison covers 24 tools, with details on IDE support, memory and permissions.

## 0.3.71 — 2026-12-19

**Tool results.**
Claude keeps completed calls without arguments if the stream breaks. Settings now shows that older tool results are collapsed by default.

**Attachments and chat titles.**
Sent logs and documents show a file icon and their name. Turning off automatic titles also stops the chat from sending a separate model request for a name. If the model replies in Russian that the log is missing, the chat uses your message for the title.

**Chat replies and attachments.**
A gateway error no longer repeats text or reasoning you have already seen. The chat reads Windows-1251 logs and distinguishes setup errors and output limits from context overflow. Qwen3 Instruct-2507 and Qwen3-Coder Instruct no longer offer reasoning levels automatically. Chat preserves text logs with a single NUL byte and shows your own answer alongside the question’s options. Codex and OpenAI-compatible providers retry a 503 before the first reply even when the error mentions the context window.

**Browser tabs.**
After closing a tab, the browser tool waits until it disappears from the list. The next command sees the updated tab numbers.

**Streaming replies.**
Claude keeps the first words of each reply and reasoning block. Empty updates allow a retry if the connection drops before any text appears. Late token counts no longer make a finished reply look interrupted. Long Claude replies require less copying, and token counts survive incomplete usage reports. If a Claude reply stops mid-signature, the next request leaves out the unfinished thinking block.

**Reasoning and compaction settings.** A saved `off` default no longer blocks new chats on Claude models that always use thinking. Automatic compaction now has its own label in settings.

## 0.3.70 — 2026-12-17

**Building the plugin from source.**
The repository no longer includes a prebuilt chat interface. The standard build packages the interface, Mermaid renderer and math fonts together in the plugin ZIP.

## 0.3.69 — 2026-12-16

**Restoring several IntelliJ windows.** With Coddy 1.4.95 or later and the default launch settings, each restored window opens new local chats in its own project. A second window can reconnect to the Coddy server started by the same plugin.

**New Coddy chats.** After a restart or plugin update, new local chats open in the IntelliJ project, including when it is in a Git worktree. Fixed a startup error that could prevent the installed plugin from registering file edits with Coddy.

**Inline diffs with Coddy.** When the plugin saves a Coddy edit, IntelliJ opens the file and highlights the changes in the editor. To keep files from opening automatically, turn off native inline diffs in FoxxyCode settings.

**File edits and Coddy startup.** On Windows the agent handles paths such as `\notes.txt` directly so the operation targets the file you approved. Rollback preserves changes made during a failed save. The plugin recognizes Coddy in folders with spaces in their names. The chat also shows the plan card when session storage is disabled.

**Commands in the IntelliJ terminal.** With Coddy, you can enable terminal interception in FoxxyCode settings. This beta feature is off by default. The bundled FoxxyCode agent runs commands itself.

**Starting Coddy.** The first window starts `coddy serve -d` on the configured port (12345 by default). Closing the window leaves the server running. The plugin reports when another program occupies the port. Startup no longer opens a console window on Windows.

**Coddy panel.** The panel shows the selected agent’s name on startup and restart. The plugin updates its JCEF compatibility package without stopping the server. Theme cards and the composer now render correctly in older IntelliJ versions using Chromium 104.

**Wrapped Coddy hint in Settings.** The alternative-binary description under Settings | Tools | FoxxyCode wraps at word boundaries and follows the window width instead of being clipped to one line.

**Tool execution through the IDE.** IntelliJ applies `write`, `edit` and `apply_patch` in the editor with undo and diff support. You can enable reads from open documents and operations on files and folders. The bundled FoxxyCode agent can also delegate `plan_write` to IntelliJ. Coddy saves its own plans.

**Coddy connection.** The binary path accepts Coddy 1.4.60+: the plugin starts `coddy serve` and intercepts edits through `ToolExecute` while preserving user hooks. A frontend package with JCEF polyfills and legacy CSS is installed automatically through `--add-extension`.

**Context and notifications.** IntelliJ sends open buffers before the first message, including unsaved edits. `Question` and `TurnEnd` let hooks show questions and turn completion; `FirstPrompt` adds context to only the first turn without changing the cached system prompt.

**Protecting edits.** The plugin reports failed saves and preserves newer user edits. Cancelling a request or losing a response after dispatch to the editor no longer runs the tool twice. If you change Coddy launch settings, stop the old server before reconnecting.

## 0.3.68 — 2026-12-12

**Command safety, files and notifications.** An optional decisions check screens shell commands before asking for permission. The Files window now highlights source code and previews images, SVG, PDFs and sandboxed HTML. The web UI can be installed as an app and can send system notifications when background work finishes.

**Answer recovery.** After a failed Stop, the partial answer is kept and the live turn resumes; a new chat shows its first message immediately, with its title and tags added when ready.

**First-message and notification reliability.** A workspace application failure immediately restores the text and picks without deleting a chat another client has already started. A stream failure replaces the successful notification for the same turn, and refused plan or goal actions no longer become ordinary draft text. Legacy print-run continuation, idempotency-key retries and the Russian documentation are fixed too. Repeating a conditional delete for an absent session stops its background tasks without an error, and a refused delete no longer hides its History row. The scheduler's active-run count keeps refreshing slowly until the run actually settles, including after a malformed server response, while a disabled or permanently unreachable scheduler stops retrying. A recovered scheduler read clears stale errors and counts, and a disabled scheduler keeps its explanatory drawer available. Session cleanup preserves linked directories, rolls back a failed first save, and stops a child's parent-owned task. Concurrent creation admits only completed bundles, maximum-length session ids work without per-session lock residue, and non-regular prompt attachments are rejected before turn admission. Scheduler recovery preserves newer counts, job metadata, and Run or Cancel action errors. A workspace change during attachment hydration is rejected instead of mixing files and tools from different folders.

## 0.3.67 — 2026-12-10

**Documentation navigation and mentions.** The reader refetches an anchored page after a language change, scrolls to the selected heading, no longer gets stuck in pending or retry state, and rejects malformed server answers. Percent-encoded `@foxxycode:` mentions keep the page and section separate, and ordinary mention highlighting matches the server grammar.

**Russian help fixes.** Section links open the correct heading in the Russian documentation, and short Russian queries match words using the written query. The reader loads the selected result in the current language, never opens a superseded result from a previous query, lets you retry a failed load, and refreshes the active outline section immediately.

**The help in Russian, on every surface.** FoxxyCode's built-in documentation now has a Russian translation: the web UI, the console, `/docs` and the agent's tools read it. A link someone sent opens the matching section of the Russian help, `/docs` also accepts exact English titles in the Russian interface, and mention highlighting follows the interface language.

**The documentation reader's header lines up with the page.** The search box and the close button sit the same distance from the edge as the page text; the scrollbar no longer pushes them farther in on its side.

## 0.3.66 — 2026-12-04

**Fenced code blocks stay intact across reasoning channels.** When a model switches between reasoning and answer text inside a code fence, both parts stay code in the web UI and the editor panel — in both directions, including late reasoning that lands above its answer and continues the fence below. The fence survives tool calls, reconnects and a page reload.

**Long messages and quotes.** The message field grows with the draft and can expand into the space below the chat header. Its collapse button stays visible below the header. A selected answer passage can be added to the draft as a quote. The jump-to-latest control stands above the field's expand control, and another session opens at its newest message.

**Unsaved settings.** Save stands out while the form has unsaved edits. Closing Settings or navigating away with the sidebar offers to save the edits first. Edits made during a save or a server switch are preserved for the server they belong to.

**Permission mode on the start screen.** Before a session exists, the chip shows the mode from the server's current configuration. An explicit choice travels with the first message even if it matches the displayed default, and survives a retry after a connection failure.

## 0.3.65 — 2026-12-03

**Upstream synchronization.** Maintainers can plan synchronization in batches, preview and apply clean changes, and resume a batch from its saved state. Closing a batch requires a decision for every upstream commit and a full verification report for the current fork commit.

## 0.3.64 — 2026-12-02

**Session mode is restored when switching.** A session's Mode (Plan, Ask and the rest) now survives going away and coming back: it is restored from the stored profile when switching between running sessions and on browser Back/Forward navigation. If you return while a Mode, Model, or Reasoning change is still saving, the composer shows your choice for that chat.

## 0.3.63 — 2026-12-01

**Thinking no longer splits answer text.**
When reasoning arrives after an answer has started, the remaining text continues in the same message. Streaming no longer breaks a line or Markdown passage into separate bubbles, and the panel does not need a reload to repair the transcript.

**An answer no longer splits after a reconnect.**
When the stream drops or the panel reloads mid-answer, the continuation is appended to the same message instead of opening a new one. Frames the tail buffer flushes after a cut are no longer dropped.

**A tool row's duration no longer collapses to zero.**
Replayed argument frames and reconnects no longer move the start of the clock: the duration measures the call from its start to its completion.

**A goal turn's answer starts under its row.**
When the previous turn ended without text and the supervisor starts the next one, the answer no longer lands in the previous turn's leftover empty message: it starts under the goal row.

**Rows replayed after a reconnect keep the frame's time.**
A queued follow-up the agent reads, a goal row and a wake row are dated at the event's time, not at the reconnect: the row order and the live status line's turn clock no longer shift.

## 0.3.62 — 2026-11-30

**An interrupted goal and the message queue.**
If the operator pauses, changes or clears the goal while the supervisor is checking an interrupted turn, the message queue no longer waits for the next turn: the next queued message runs straight away. An explicit Stop still keeps the queue from continuing. Why the interrupted turn stopped is kept apart from how the following answer ended, and shows up in the notice and in the reply metadata. A queued `/goal` status command can pick up the active goal’s deferred check. When a background task is set to wake the session, the check waits for that wake. The editor's bundled server now starts a new turn when a notifying background task finishes.

**The editor backend.**
The panel picks up configuration file edits without a restart. The editor backend command also starts configured messenger gateways and supports joining Swarm in builds that include it.

**Directory drag and drop.**
Dragging a directory into the panel no longer creates an unreadable file attachment or a misleading attachment warning. It inserts `@directory/` so the model receives the folder listing. Dragging a selection inserts all selected files and folders. Dragging plain text into the message field inserts the text normally.

## 0.3.61 — 2026-11-29

**Upstream port tracker.** `UPSTREAM_SYNC.md` now holds the current checkpoint, the steps for the next port, and the rules for preserving FoxxyCode's differences from upstream. Detailed port reports and test results are in `docs/plans/upstream-sync-history.md`.

## 0.3.60 — 2026-11-29

**Closing Chrome.** FoxxyCode lets Chrome finish writing its profile before ending a browser session, so the profile is ready when you reopen it. Other sessions can continue during shutdown.

## 0.3.59 — 2026-11-29

**Session goals.**
Send `/goal <description>` to start work. After each turn, a checking model reviews the result against the goal, and the agent keeps working while tasks remain and the budget allows. In Ask mode, commands that require approval wait for you to confirm. Reference a file with `@file` in the description or attach an image when setting or resuming the goal. The goal button above the composer shows the status and the latest check. Use it to pause, resume, edit, or clear the goal.

Goal commands sent during a turn run once after it finishes. The budget tracks actual token use. With `/goal resume`, checker options can go before or after `resume`. The goal panel follows the composer when the layout shifts. Background work that can wake the session can extend the stall timer by one interval.

**Reasoning level for context compaction.**
Use `/compact --reasoning` to choose the model's reasoning level for the current compaction. You can combine it with `--model`.

**Installing skills and plugins.**
Install skill sources and marketplace plugins without a system Git installation or write access to the system temporary directory.

## 0.3.58 — 2026-11-28

**Browser actions and screenshots.** The agent can work with tabs, the keyboard, forms and dialogs. Screenshot settings let it keep the newest frame, replace older frames with descriptions, review a frame in a separate session or capture on demand. Each logical model has its own screenshot limit per request, and the browser selector shows the name of the chosen mode. New actions have localized names, the upload permission dialog lists every selected file, and waiting for a page state can be interrupted with Stop. If the provider rejects a request with too many images, the agent retries with fewer screenshots and continues. FoxxyCode can relaunch Chrome after a crash or open a temporary profile when the original profile is busy.

## 0.3.57 — 2026-11-27

**Composer caret at any zoom.** The caret and the input mirror no longer drift apart at fractional page zoom and high display density: the text under the cursor stays put through zooming and scrolling.

**Remote branches in the branch menu.** Opening the branch menu fetches every configured remote and lists branches that exist only there — picking one creates a local branch tracking the remote one. When the refresh fails, the list stays as it was with a warning that it may be out of date.

**Instruction files in the prompt.** Files from `instructions.files` are now named in the prompt and counted with the rules. A file a session cannot read is reported in the log, the console header and `--dry-run`.

## 0.3.56 — 2026-11-25

**Subagent token counts.** The subagent task row and the console footer no longer over-report spend on multi-call turns: the turn's cumulative totals are counted once.

**Remote environments on one computer.** The `cors.allow_loopback` setting lets a web UI on any loopback address and port call a remote FoxxyCode or relay. CORS guidance now names this toggle alongside exact origins, and configuration checks warn when open access has no credential.

**History menus and shared file cards.** On phones, History filter choices fold out inside the menu instead of leaving the screen. A file card's actions menu opens outside the clipped card, preserves keyboard focus, stays inside the window and closes when its trigger is covered. Downloads and action errors remain independent.

**Token accounting and Codex resilience.** Non-streaming OpenAI-compatible responses include usage, including cached tokens; Anthropic prompt totals include cache reads and writes. Codex keep-alive frames no longer look like truncated JSON, and streams without Content-Type remain protected by the idle guard.

## 0.3.55 — 2026-11-22

**Edits window actions.** Clicking a filename keeps you in the preview. The file's ⋮ menu offers Open in IDE and Copy path. The review opens without an IDE notification. The window starts with its previews folded and loads each diff when opened. Open Edits expanded in Appearance starts in the larger window and opens the first preview.

**Composer alignment.** Pasting long text no longer separates the caret from the last visible character when lines wrap.

**File preview and binary review fixes.** Short legacy-encoded text previews preserve their final characters. Git review retains original binary bytes, so changes to CRLF byte pairs are not hidden.

**Workspace files and edit review.** Open files from the chat, review Git and Subversion changes in the native diff viewer, and accept or reject individual files. Accept or reject individual changed blocks directly in the source editor. The rounded review buttons use colored outlines that follow the editor's light or dark color scheme. Moving the pointer over a button highlights it and shows a hand cursor. The working copy counts above the composer open Edits. Appearance can move the changes to a card below the transcript. The editor's project tree provides access to workspace files.

## 0.3.54 — 2026-11-20

**Coddy compaction.** The Coddy 1.2.72 engine replaces OpenCode and can also summarize short chats on demand. Existing OpenCode configurations switch automatically and show a migration notice at startup or in `--test-config`. Existing summaries and chat history are preserved.

## 0.3.52 — 2026-11-20

**Guidance for DeepSeek models.**
DeepSeek models get coding and tool-use guidance. If a mode has no DeepSeek prompt, FoxxyCode still uses the applicable OpenAI or NeuralDeep template, including templates from your custom prompt directory.

## 0.3.51 — 2026-11-19

**Safer message editing.** A pending edit keeps the original draft while it is being sent. Undo applies to the specific edit shown in the panel, including when two editor windows share a conversation.

**Editing sent messages.** While editing a sent message, the composer identifies the message being changed, and Escape cancels the edit and restores the previous draft. The last sent edit can be undone: the conversation returns to its state before the edit, while file changes remain.

## 0.3.50 — 2026-11-19

**Diagrams and formulas in answers.**
Mermaid and SVG fences render as pictures and LaTeX as formulas, including in the Telegram Mini App. View or download the MMD/SVG source and open pictures in the viewer. Diagrams follow the active theme, and Mermaid and KaTeX load only when needed. Code fences opened on a list item's first line keep literal LaTeX delimiters when displayed and copied.
Local compatibility functions keep Mermaid 12 working in Chromium 104, linked nodes render and save as valid SVG, and the renderer dependencies include the DOMPurify and KaTeX security fixes.
Inline formulas copy their LaTeX source in the editor panel even when its embedded browser denies the Clipboard API.

**Project jobs and memory.**
The scheduler reads jobs from `<workspace>/.foxxycode/scheduler`. With the Ask policy, jobs from the repository require approval and file changes require fresh approval. During an upgrade, jobs from the legacy `scheduler.dir` are copied to Global with their state. Job files with mixed-case Markdown extensions remain discoverable and editable. The `max_note_chars` memory setting limits note length in characters. A notice appears when text is truncated, including text in Cyrillic.

**History and notices.** Drag a pinned chat by its entire row to reorder it. UI log notices appear before the reply they belong to.

## 0.3.49 — 2026-11-15

**Telegram Mini App and Pachca.** The web UI opens from the Telegram bot menu or `/app`, follows the theme, Back button, on-screen keyboard and half-open window. Bot admins sign in with signed launch data. A Pachca bot supports direct chats, groups and threads with quoted replies, separate sessions and offline checks.

**Reasoning settings and group permissions.** Off appears in the reasoning selector only when explicitly enabled per model through `allow_reasoning_off`, rather than inferred from its name. Non-admin group members can only chat: model, mode, `/resume`, configuration and privileged tools are unavailable to them.

**Keep the agent home private.**
Messenger users without admin rights can search and read workspace files, while `grep`, `glob` and `print_tree` hide the agent home even when it is nested inside the project. Private contents and file names stay out of results and do not consume the search limit.

## 0.3.48 — 2026-11-14

- An answer the provider delivered in full no longer disappears in the chat: the `[DONE]` terminal marker arriving in the last SSE buffer now completes the answer instead of leaving it cut off.
- A provider stream cut - for example by a proxy losing the tail of the response - no longer kills the step outright: tool calls whose arguments arrived whole run, and the turn continues from their results. A call cut mid-JSON still does not run.
- Whole tool calls survive a cut without an automatic replay replacing them, even when the model has not written any answer text yet. This also covers a subsequent JSON event cut short on Anthropic-compatible providers.
- A cut answer keeps its completed last line. Closing Markdown alone no longer preserves an unfinished line, preventing duplicated prefixes when the model restarts it.

## 0.3.47 — 2026-11-12

**Guidance for Kimi models.**
Kimi and Moonshot models (kimi-k2.6 … kimi-k3.1-pro, moonshot-v1, and namespaced ids such as `moonshotai/Kimi-K2-Instruct`) get their own system prompt: own the task through to a verified result, make targeted edits without planning ceremony, use tools in a disciplined way, and report briefly. Works through both NeuralDeep and OpenAI-compatible providers. Non-thinking Kimi K2 Instruct checkpoints keep this prompt without showing unsupported reasoning levels.

## 0.3.46 — 2026-11-12

**Choose the compatible provider client identity.**
OpenAI-compatible and Anthropic-compatible provider settings offer the native SDK identity (OpenAI/Go or Anthropic/Go, the default) or Foxxycode with the running application version. The choice applies to completions and model listing, including unsaved provider previews.

## 0.3.45 — 2026-11-12

**MCP startup diagnostics.** Connection errors mask configured credentials in backend logs and session notices, including tokens echoed in another letter case. HTTP status codes remain readable, and timeout/retry handling is preserved.

**Configuration compatibility.** Migrating skill sources preserves environment values and escaped dollars; declaration files are readable only by their owner. A zero step limit remains unlimited when inherited through YAML merges and anchors. Aliases of the `skills` section preserve its sources; quoted `<<` keys do not activate nested servers or sources.

**Settings follow the chosen project.** Skills, suggestions and subagents immediately follow a new chat's selected folder. Four standard directories are always read; custom paths add to them. Skill sources and MCP servers live in separate JSON files, with automatic migration and a backup of old settings. Project marketplaces require approval. On Windows, Settings saves work alongside automatic configuration reloads.

**History and Tasks.** Selecting another chat in History keeps the desktop Tasks panel open. The folder browser fits a phone better, with New folder and Show hidden in its footer.

**Agent loop protection.** Turns default to 165 steps; explicit `max_turns: 0` disables the cap. Repeated calls are detected sooner while identical calls within one response still execute. AGENTS.md and DESIGN.md from the agent home, project and nested folders are read independently of template settings.

**Review fixes.** MCP servers and skill sources inherited through YAML merges and anchors now migrate to JSON instead of being dropped. The project MCP TLS control preserves secrets and checks the declaration shown. Installed skills stay scoped to the chat while its folder loads, and project sources cannot be approved or removed against the wrong workspace before a session exists.

## 0.3.44 — 2026-11-10

**Notices fit narrow panels.**
Long errors and model or mode change notices no longer overflow the chat: collapsed previews end in an ellipsis, and expanded messages wrap within the card.

## 0.3.43 — 2026-11-07

- Added **Stop the process when the FoxxyCode tab is closed** in Settings → Tools → FoxxyCode. When enabled, closing or hiding the panel stops the backend and its running tasks; reopening starts it again. Saved sessions remain. The option is off by default.
- **Add to FoxxyCode** preserves the file mention when reopening a stopped panel and waits for the composer to become ready.

## 0.3.41 — 2026-11-01

**File actions and filters.** Reveal on server uses the Windows Shell API instead of launching a hidden Explorer process, including paths with spaces and Unicode. Copying names and paths also works when the embedded browser denies Clipboard API access. File-card actions are no longer clipped by the card and close with Escape or a second click. The project-only choice and collapsed groups survive IDE restarts that change the panel's port. Reopening a loaded chat also recovers a removed worktree without restarting the IDE.

**Chat history.** A saved archive filter is visible above the list and can be reset with Show active chats. An empty archive no longer looks like lost history. The filter button stays beside search in a narrow panel again. A temporary metadata lock on Windows reports a read error and preserves the previous rows.

**Shared files and chat state.** The agent can publish completed files inline with its answer, with downloads, image previews and source-file actions. History distinguishes unseen errors, acknowledged errors and waits for user input; collapsed groups retain their state. Internal file placement markers stay out of exported text.

**Workspaces and independent review.** MCP Settings follows the selected chat's workspace, connections start in the background when the chat opens, and sessions from removed worktrees recover to the main checkout. Folder and branch search, subagent cards and Tasks are improved. Crossreview 2.0 supports independent reviewers and trusted project rosters. Provider proxy authentication, Anthropic history and permission-resumed tool-call pairing are fixed.

## 0.3.39 — 2026-10-30

- Centered the empty-chat title and composer; project links and the server version keep their own space below the input, including short editor panels.

- Ported coddy-agent 1.2.36–1.2.45: `/crossreview`, feature worktrees, shared MCP servers and relay settings.
- Added manual compaction and its automatic threshold control to the Context popover; estimates now include tool schemas, reasoning and images and retain provider token anchors.
- Remote environments switch in place, accept configured tokens and show connection diagnostics; the start footer includes GitHub, API docs and the active server version.
- User-requested settings changes update controls without duplicate transcript notices; agent-initiated changes still appear in the conversation.
- Fixed standalone HTTP MCP shutdown, `cwd` permission checks through symlinks and junctions, and duplicate OpenAI tool-argument previews after stream truncation.

## 0.3.38 — 2026-10-26

**Android and Termux.**
Native builds are available for Android arm64 and x86_64. The console and web UI run in Termux, with command execution, certificates and temporary files adapted to Android.

**Pictures in exports from the download button.** HTML, PDF and DOCX retain uploaded images and pictures returned by tools while keeping tool arguments and output text hidden. JSON retains picture paths.

**Images read directly from project files.**
The agent can read a picture with the read tool and show a preview beneath its call. The picture stays with the chat, survives a restart and appears in exports that include tools.

**Continuing background subagents.**
Subagents and scheduled jobs have a separate connection recovery budget: five continuations with increasing pauses. A finished subagent can resume with its existing transcript.

**Faster startup with MCP.**
Servers connect concurrently in the background. The interface stays available, a prompt shows when it is waiting for tools, and an initialization timeout gets one retry.

**HTTP headers, skill marketplaces and Codex models.**
HTTP request settings can provide default headers. Adding a marketplace no longer installs all its skills: choose the plugin to install separately. The Codex catalog supplies available models and their context windows. Composer suggestions and the environment menu work more reliably in a narrow panel.

**Export, skill installation and remote environment fixes.**
HTML, PDF and DOCX files created by /export retain pictures from tool results. Installing a selected plugin respects its skills list, including plugins sharing a repository root. Brief Windows directory locks no longer immediately abort installation. Working remote servers are no longer marked unreachable in older IntelliJ browsers.

## 0.3.36 — 2026-10-25

**Safer preparation of Coddy updates.**
Maintainers can preview upstream changes against FoxxyCode, split the port into consecutive waves and apply changes that merge cleanly. The helper preserves local edits and ignored files, checks for leftover Coddy naming and runs guards for retained FoxxyCode behavior on explicit request. Reviewed porting decisions can be recorded in one batch.

## 0.3.35 — 2026-10-25

**Preparing the interface for Coddy updates.**
Styles for SVN cards, onboarding, provider import and export, and the IntelliJ panel now live in separate files. This makes future Coddy ports easier while preserving the interface's appearance.

## 0.3.34 — 2026-10-23

**Attachments returned by the remote console.**
Taking a queued message back with /queue drop restores the attachment contents together with its text, so sending it again keeps the files.

**Reading position when resizing the panel.**
Narrowing or widening the panel keeps the running command visible when following output and preserves the visible row when reading history.

**Safe repeated settings saves.**
Edits typed while saving are carried onto the merged server result. Saving again preserves changes from another window, even if the background refresh fails.

**Separate clocks in a narrow panel.**
The command timer stays beside the status phrase, and the turn time and token count appear on the next line. Long-running commands no longer show two joined durations.

**Deferred prompts continue after the output cap.**
When a model reaches its answer token limit, unread Steer messages are delivered first in their original order, followed by After turn prompts. The cut answer and its notice remain visible. Provider errors, context overflow and Stop keep deferred prompts waiting.

**Stop closes a pending permission request.**
Stopping a turn dismisses its tool approval card, including after reloading the chat. The tool is persisted as cancelled; if Stop fails, the permission request remains available.

**Two queue modes and images.**
While a reply is running, steer that turn or queue a separate prompt after it. Choose the default on first use; Tab switches the mode for one submission. Queued images stay attached and return with a recovered draft.

**MCP controls in chat.**
Manage servers and individual tools in web settings, the console and Telegram. Project overrides live outside the checkout, and local servers pass the trust check before connecting.

**Stable context and preserved settings.**
Project rules use the first populated root, and standing prompt content stays stable between steps. Settings account for concurrent edits and preserve unchanged YAML values and comments. Open session settings from chat and dismiss panels with Escape.

## 0.3.33 — 2026-10-20

**Sign in to NeuralDeep right from onboarding.**
The first-run NeuralDeep card offers signing in to the hub account instead of pasting a key: the hub issues a personal key and the saved configuration stays keyless. The default model is qwen3.6-35b-a3b (available on the free tier) with a 46,112-token context cap, so chatting works right after saving. The domain selector comes first: choose neuraldeep.ru or neuraldeep.tech, and sign-in, the model catalog and saved settings use that domain.

## 0.3.32 — 2026-10-20

**Keep whole characters in IDE context.**
Long code selections and terminal output are shortened at character boundaries before being sent to chat. Cyrillic text, CJK characters and emoji are no longer corrupted at the beginning of the retained fragment.

## 0.3.31 — 2026-10-16

**The model catalog sits with its provider.**
Models load in provider settings, including before a new row is saved. Add them to the configuration from the list; catalog context windows and image support seed editable defaults. Multiple profiles of one provider keep separate sign-ins. Initial setup also keeps another profile off the shared CLI login.

**Long chats open faster.**
The newest messages load first and earlier messages arrive as you scroll up. The rendered history stays bounded; message editing and returning to the current answer preserve positions in the full conversation.

**Clearer tool results and settings.**
HTTP requests, model changes, documents and structured MCP responses appear as cards. Settings are grouped by purpose, field descriptions open beside their labels, and provider or model rows support direct links. Narrow layouts fit their controls more reliably.

**Continue after background work.**
Background commands and subagents wake their parent by default when finished; explicit `notify_on_finish: false` disables the continuation. The agent changes its own model, reasoning level and compaction model only at the user's request; it may choose a subagent's model independently.

## 0.3.30 — 2026-10-14

**Edit the conversation in the same chat.**
An edited message is sent in the same session: that message and the conversation after it are replaced by a new continuation. Workspace files are not rolled back.

**Keep the draft when a send fails.**
If the server rejects a request, the connection fails or an attachment cannot be read, the text and files return to the composer. The error includes its cause so the problem can be corrected before retrying.

**Archived chats open without a composer.**
The conversation remains readable; select Unarchive to continue it. The archive state survives reopening the chat.

**Remember the selected model.**
A new chat uses the last model selected on its surface; opening an existing chat restores that chat's own model. With no previous selection, the first configured model alphabetically is used. The `agent.model` configuration field is now optional.

**Save settings cleanly and set step limits explicitly.**
Saving configuration retains the other fields and omits `null` for unset values. An omitted or zero `agent.max_turns` allows unlimited steps; a positive value sets a cap. The `agent.max_tokens_per_turn` field has been removed and must be deleted from older configuration files that still contain it.

**Clearer provider errors and file reads.**
The HTTP API distinguishes provider rejection, rate limits, unavailability and timeouts. Devin usage reporting and text handling are corrected. The read tool reports a binary file's type and size instead of returning its bytes; support for text encodings is preserved.

**MCP follows the workspace folder.**
Changing the folder refreshes MCP connections and resource catalogs. Project settings still pass through the trust checks, and servers connect in the background.

## 0.3.29 — 2026-10-09

**Question answer options recover automatically.**
A missed question event is recovered from server activity with the original answer options. Failed submissions keep the selection and show an error for retry; an old question no longer claims to await an answer after the backend stops.

**Mention lists fit short windows.**
The file and folder list shrinks to the space above the input and below the navigation. Long paths wrap within the list; extra rows scroll inside it, and its height updates when you resize the window, including in IntelliJ's embedded browser.

**File and folder mentions work before the first request.**
In narrow panels the picker stays above the input instead of covering the new chat's draft. A click selects a file or folder; after picking a folder, Escape closes the list while keeping its mention.

**Command cards keep their output readable.**
Short commands no longer overlap the first output line or sit inside an extra panel. Long and multiline commands wrap within the card and offer internal scrolling through More; Less returns the text to its beginning.

## 0.3.28 — 2026-10-09

**A project preview can start from chat.**
The `preview_server` tool starts a local server for project files. Its link and request log appear in Tasks; the server keeps running after the agent answers and can be stopped from the panel.

**Context compaction can use a separate model.**
The `/compact --model` command offers the available models, and Settings can save a compaction model. The selection works with both coddy and opencode engines.

**Tool progress appears earlier.**
The panel shows arguments as they arrive and distinguishes the MCP server and tool. Long labels ellipsize in narrow panels, with the complete name in a tooltip and the duration still visible. Background tasks keep updating after the answer.

**Images can be inspected at a larger size.**
Attachments have preview cards and a shared viewer with zoom and pan. Escape closes it; saved images remain available after reloading the session.

**Retries share a limit and preserve steps for useful work.**
Network errors and silent-model recovery spend one `agent.llm_retry_max` allowance, including reissues after a wait. The default allows 10 retries: with standard timeouts, a completely silent model gets about 55 minutes 30 seconds to recover. Explicit limits still apply. These retries do not spend `max_turns`; an interrupted answer uses the separate `llm_continue_max` budget. Stop interrupts the wait.

**Codex and Devin quotas are available in the panel.**
Provider limits appear in the UI and console through the shared usage cache. Credentials remain on the server.

**Phone input and navigation are easier to use.**
Phone mode follows input capabilities. Configurable send shortcuts and editor panel behavior are preserved; command completion works correctly with IME input.

**The CLI accepts prompts from files or standard input.**
The `-i` option reads files through the shared decoder, including Windows-1251. Standard input accepts UTF-8 and UTF-16 with a BOM; piped input and input watching are available.

## 0.3.27 — 2026-10-06

**Settings section names no longer get cut.**
On a narrow panel the sections are named short — "Context compaction", "Session title", "Git and SVN"; the long wording remains only as the forms' headings. The names come from translations, the way coddy-agent does it.

**A network failure while sending no longer doubles the answer.**
A retry returns the saved response instead of starting a new model call; an unfinished turn can be continued by sending the message again. A failure before saving the request no longer blocks its retry, and distinct request keys remain distinct even when they look like JSON.

**After a crash or a restart the agent carries on without repeating itself.**
It receives an internal hint to use the results it already has and take the next step; fruitless repeats are cut off. A new task starts with a fresh repetition count, and disabling the loop guard also disables its recovery corrections and stops.

**Panel startup is logged stage by stage in idea.log.**
`[foxxycode]` lines show how long the backend took to start and to answer; what to collect for diagnostics is in the connection diagnostics document.

## 0.3.25 — 2026-09-30

**Project directories can be dropped into chat.**
A directory is inserted as `@path/` with the trailing slash; **Add to FoxxyCode** in the Project menu now does the same.

**Code suggestions can be requested before opening the panel.**
**Suggest Code at Caret** starts FoxxyCode on demand and is available in the editor menu. When Autocomplete is off, the action explains where to enable it; `Alt+\` can be reassigned in Keymap for your keyboard layout.

**Memory runs as a background agent.**
It gathers context for the current turn in a separate task, with progress visible in Tasks. Existing notes and memory settings continue to work.

**A provider can bypass the proxy.**
Provider and Telegram settings offer inherited proxy, no proxy, or a custom URL. The Windows system proxy and saved URLs with passwords still work.

**Background tasks are visible during a reply.**
The chat shows turn duration, token use, and task status. When a task with notifications finishes, the agent can continue with its result; a busy session waits for its current turn to finish.

**Mentions and documentation are available in chat.**
Use `@` to attach a file, directory, line range, session, rule, or documentation page. `/docs` opens the built-in reader; select documentation mode through Mode or `/mode docs`.

**Session settings stay in sync across windows.**
Mode and permission changes appear in other connected clients. A permission mode selected for an ordinary session lasts until restart, when the configured mode takes effect again.

**Devin is available as a provider.**
Sign in through a browser or Devin CLI to use its models and streaming replies.

## 0.3.24 — 2026-09-29

**Background subagent permissions remain available after the turn ends.**
If a subagent asks for access after the main agent has answered, the request appears in the chat
and Tasks, where it can be approved or denied without starting another turn. Subagent settings
show the definitions for the current project and their limits; project definitions can be
approved or revoked there.

**Scheduled jobs have a separate run history.**
Each run is saved as a child session of its job. The scheduler panel shows its status, lets you
stop it, and opens a read-only transcript. Existing `sched_` runs remain in the history, and
existing jobs continue to work.

## 0.3.23 — 2026-09-28

**A cut answer is carried on instead of lost.**
When the provider goes silent in the middle of an answer, cuts it with a 5xx error or the
connection drops, the text already shown is kept, the turn waits a pause and asks the model to
continue from where it stopped, instead of ending. A line cut halfway does not appear twice: the
model writes it again once. The switch, the number of continuations per turn and the pauses are
in **Settings → ReAct agent** (`llm_continue`, `llm_continue_max`,
`llm_continue_stall_delays_ms`, `llm_continue_error_delays_ms`,
`llm_continue_retry_after_max_ms`); turn the switch off to have the turn end at the cut as
before. The stalled-stream guard is now named `llm_stream_idle_timeout_ms`, as in coddy-agent
(the old name `llm_stall_timeout_ms` is still read and is replaced when the settings are
saved), no longer takes a gateway's keep-alive comments for a sign of life, and also guards
context compaction, the session title, memory and direct model calls.

**A turn stopped by its step limit says so.**
When a turn stops at `agent.max_turns`, the answer ends with a notice naming the limit and how
to go on - as it already did for the model's token limit.

**One session in the panel and in Telegram.**
The Telegram bot learned `/resume`: it brings a chat back to any session the server keeps,
including one open in the IDE panel. When two processes work on one session, each turn re-reads
the other's messages and settings, and saving a plan no longer overwrites the other's turn.
In admin-isolated groups, other members cannot use `/resume` buttons.

## 0.3.22 — 2026-09-27

**A turn behind a proxy no longer hangs on "Provider is not responding".**
Requests to a provider share one HTTP/2 connection. When a proxy lost a tunnel without closing
it, every later request, retries included, went out on that same dead connection, and a turn could
wait for hours. Now a connection that has received nothing for 15 seconds is pinged and closed
when the ping goes unanswered for another 15; the request cut with it is repeated on a new
connection, and the turn carries on within about half a minute.

## 0.3.21 — 2026-09-27

**Proxy with a password: the password is hidden and the address is built in a dialog.**
The proxy field (on a provider, on the Telegram gateway and in the first-run dialog) now shows
the password as dots, both while it is typed and in a saved value; the character just typed stays
readable for three seconds. The **…** button at the end of the field opens a dialog where the
protocol, host, port, login and password are entered separately: the password may contain
`@ : / # %`, spaces and Cyrillic, and the address is encoded for you. An address such a password
would cut short is no longer accepted in silence (`user:3128/password@host` used to go to the
"host" `user:3128` with no credentials), and proxy errors no longer show the password.

**The Windows system proxy, PAC included.**
With no proxy set on the provider or in the environment, FoxxyCode takes it from the Windows
settings: a manual proxy with its exceptions, a setup script (PAC) or automatic detection (WPAD)
- Windows runs the script itself. This covers the FoxxyCode window for Windows and VS Code with an
empty `http.proxy`; IntelliJ still passes the IDE's proxy. `FOXXYCODE_SYSTEM_PROXY=off` turns it
off.

## 0.3.20 — 2026-09-24

**A detailed network log in debug mode.**
With `debug.enable` on, the FoxxyCode log now spells out every request to the model step by
step: whether it goes through a proxy or direct, how the connection to the proxy went, the
`CONNECT` or SOCKS tunnel and TLS, whether an already open connection was reused, when the
first byte arrived and how the request ended. While a request is silent the log says every
15 seconds which step it is stuck in, and when the agent cut it itself (no first token, or an
answer that went quiet halfway) the log says which guard did. That is what a turn hanging for
hours on "Provider is not responding, retrying" can be read from. Messages about retried model
requests now reach the log file: they used to go to stderr and were lost.

## 0.3.19 — 2026-09-24

**The IDE no longer slows down while a turn runs in the panel.**
In 2023.x IDEs the panel renders off-screen, and every frame of the page is copied into the
IDE window. The bouncing "model is working" dots repainted the panel for the whole turn, and
the shimmering start-screen title in the dark theme did so for as long as the panel was open.
Without a GPU (in a virtual machine, for example) that slowed the whole IDE down and bloated
its memory. In the IntelliJ panel the turn dots no longer bounce: they take turns glowing in
the accent colour, slowly and in a few steps. The title, and the dots for an active session, a
pending question and a background task, stand still; the seconds counter in the status line
still shows that the turn is running. Measured in PyCharm 2023.3 with the GPU off, the
load on the IDE's UI thread dropped 2.5 to 5 times during a turn, and about twentyfold with the
panel open and idle.

**Panels without the blur, and an "Animations and translucency" switch.**
The chat header, the plan card, the top bar and the other "glass" panels in the IDE panel no
longer blur what lies under them: that blur was recomputed on every repaint of whatever scrolls
beneath, by the CPU when there is no GPU. The panels are now opaque in the same colour they
had, so the transcript no longer shows through them, and the page keeps its gradient. One
switch brings the animations and the translucency back: **Settings →
Appearance → Animations and translucency**. It is one setting for the whole interface: the
choice applies at once, is saved to `config.yaml` as `ui.effects` and holds wherever the same
FoxxyCode is open - other IDE windows, the browser and VS Code. In the IntelliJ panel the
switch starts off.

## 0.3.18 — 2026-09-23

**A Codex answer cut short by a limit is no longer passed off as complete.**
ChatGPT-subscription models (the `codex` provider) now count as finished only on the
server's terminal event. When an answer hits the length limit or the content filter, the
text written so far stays and the stop is reported as a limit, not as a normal end of the
turn; a stream cut midway is an error and is retried only while nothing has reached the
screen yet, so no text is shown twice.

**A network failure before the model answers is retried instead of ending the turn.**
When the connection to the provider never came up — a TLS handshake that hung, an address
that did not answer for a moment, a link cut by a reconnecting VPN or a large download on
the same machine — the request never reached the server, so FoxxyCode repeats it with the
usual backoff instead of failing the turn with `TLS handshake timeout`. What to do when the
error still arrives is in the Troubleshooting guide.

## 0.3.16 — 2026-09-21

**A steadier transcript: a jump-to-bottom button, paths relative to the project, honest question cards.**
Scroll the transcript up and a round button appears above the composer; it glides back
to the newest message. Tool rows spell paths relative to the session's folder, so the file
name shows instead of the start of a long path, and a row appears as soon as the model
names the call. Scrolling up a long transcript no longer jumps: rows no longer skip their
own layout, which made the height move under the reader (the IntelliJ panel's workaround
for it is gone too). A question card sits under its own row, an answered question shows
the option letters and marks the chosen ones, and Enter answers the question. The model
and the reasoning level are no longer reset when the settings are reloaded, and the
Russian reasoning rows speak in the first person.

**Reloading a tab mid-turn no longer repeats steps, and the live line stays.**
A tab opened again while the agent works asks the server only for what its loaded
transcript lacks, so the turn's finished steps no longer appear twice, and nothing is lost
when it re-attaches. Replayed events keep the time they happened, so a reasoning block and a
call's duration read correctly after a reload. The status line under the transcript stands
for the whole turn instead of vanishing once the model starts writing. Scheduler calls
render as cards - a job as its fields, a run or a resume as its outcome - and a web search
shows its parameters and how each engine answered. The activity dot in History lights for
every running chat, and a message taken back from the queue returns to the composer.

**Many open tabs no longer block each other, and Stop takes effect at once.**
A browser keeps only six connections to one server for all of its tabs, and each tab used
to hold one for its events stream - past six tabs, no request went out at all. The tabs of
one environment now share a single connection. Stop releases the turn's stream right after
sending the cancel instead of waiting for the answer, so the cancel never waits for a free
connection. The IntelliJ and VS Code panels, which are a single tab, keep a stream of their
own.

## 0.3.15 — 2026-09-21

**Ready-made workflows in the box: `/rpa-init`, `/rpa-feat`, `/rpa-bugfix`, `/rpa-gen-rules`.**
The binary now carries a whole delivery of skills rather than one, and writes it into
`${FOXXYCODE_HOME}/skills` the first time it sees them missing: getting to know an
unfamiliar repository, a feature by BDD, a bug fixed from a reproduction, and rules
generated for the agents. They are ordinary skills - editable, disable-able, deletable -
a deleted one is not written again, and a release with a newer version replaces an
unedited copy on disk. The old built-in `/generate-rules` is replaced by
`/rpa-gen-rules`. The marketplace they are published from
(`EvilFreelancer/rpa-skills`) shows up in Settings → Skills as a system source: it can be
synced, but not edited away or removed.

**Web search finds things again: Brave and Bing by default, your own SearXNG if you want one.**
The `websearch` tool now asks several engines at once and merges what they return, with
each engine's own outcome beside the results: "ok", "empty", or "blocked" with a reason.
An anti-bot page used to read as "the web has nothing". DuckDuckGo and Google are still
on the list but are not asked by default - from a server they answer with a decoy. The
engine set, the timeouts, the snippet length, the cache, the address of your own SearXNG
and a Brave API key are all in Settings → Tools → Web search (`tools.websearch`).

**The agent has `http_request`, a curl of its own, and saving settings no longer eats `${VAR}`.**
The new tool sends any HTTP request - methods, headers, a body, uploaded files, a proxy,
the response saved to a file - and returns the status line, the headers and the body. It is
offered in agent and debug mode only, and asks before it goes out unless the address is in
`tools.http_request.allowlist` or was approved in this session; the card shows the whole
request - address, headers, files, proxy - and offers to remember either that exact address
or the whole origin. Saving settings is fixed along the way: a `${BRAVE_API_KEY}` reference
in `config.yaml` is no longer replaced by its resolved value when you save from the UI, and
`ssh_connect_timeout` and the web-search section are no longer dropped.

## 0.3.13 — 2026-09-21

**A chat names and files itself.**
The pass that used to name a new chat now proposes one to three labels in the same
answer - one model call for both, and labels a session already carries are left
alone. During a long conversation the model can also rename the session and fix
its labels itself: the `session_describe` tool reads the current title and tags
and changes the parts a call names. It is offered in every mode, docs and ask
included, because it writes the session's own card and nothing in the working
copy.

**History: tags, an archive, pinned chats, grouping and a filter.**
A chat now carries short labels, an archived flag and a place at the top of the
list. History groups by folder (or by date, by tag, or not at all), searches the
title, the first message, the folder and the labels, and a filter menu gathers
four questions in one place: what to show (active, archived, everything), which
environment, how to group and how to sort. Pinned conversations lead the list as
one group and are dragged into the order you want; every row has a menu with
pinning, renaming, tags, archiving and deletion. An archived chat opens read-only
and says so, and neither archiving nor labelling moves a chat up the list as if
something had just happened in it.

## 0.3.12 — 2026-09-20

**Stop and the queue follow the session's turn, not this tab.**
When someone else started the turn in a chat - a second tab, the console, the
scheduler - or the tab lost its stream and has not re-attached yet, the composer
still shows Stop, and what you type is queued for that turn. Such a tab used to
offer a plain send and get a "chat is busy" refusal.

**A Stop that failed is visible and can be retried.**
Stop now waits for the server's answer and only then drops the local stream. If the
request did not get through, the transcript says "Could not stop generation. Try
again.", the turn keeps rendering and the button stays available. The tab used to
detach silently while the turn went on.

**A draft never lands in another chat or over what you typed.**
Text the server refused to queue or send returns to the composer of the chat it was
written in only, and only if nothing new has been typed there.

**Long turns are faster and cheaper: the provider's prompt cache no longer resets on every step.**
The system message is now built once per turn and sent back without a single byte
changed. It used to carry a clock with seconds and the todo checklist, so the provider
reprocessed the whole conversation on every step. The time, the checklist and the rules
a tool activated now travel in a separate block after the history. Eviction of old
`read`/`grep` results starts only once the context is half full (the
`compaction.result_eviction.start_percent` setting): until then the history is not
rewritten and the cache holds. The share of a request served from the cache shows in
the debug log, on the `llm call usage` line.

**A plan handed over for execution survives a permission prompt.**
When a turn started from the plan card stopped on a permission prompt, the agent went
on without the plan text after the answer. The plan now stays with the turn until it
is really over.

**The context ring and automatic compaction measure against the same window.**
When a model has no window size in the settings, it is now read from the provider's
model listing instead of borrowing the default model's window. The ring in the
composer could show 40% while the session was already at its limit, and compaction
never fired. A window that arrives late is picked up too - the ring is redrawn
without a reload.

**Compaction copes with a history that does not fit one request.**
A history that is too long is folded in several passes, each carrying the summary of
the ones before; while it runs, the transcript shows a row with the pass number. When
the summarizer model is unavailable the fallbacks are tried
(`compaction.fallback_models`, and `memory.fallback_models` for memory), with the
session's own model last.

**The model can compact the context itself.**
There is a new `compact_context` tool: the agent folds the history when it sees the
window filling up, without waiting for the threshold. Compaction from the button or
`/compact` now runs as a turn of the session, so every open tab and the console see it.

**The `/compact` command works on both compaction engines.**
On the `opencode` engine the command used to answer with a refusal, and compaction
over the API did not shrink the context. Both engines can now do the same things;
also, a second compaction on `opencode` no longer loses the first one's summary.

## 0.3.10 — 2026-09-19

**Agent edit highlights are readable in a light theme.**
Lines the agent changed were painted with one dark green background, which left black
code unreadable in a light theme. The colors now come from the editor's color scheme,
the same ones the diff viewer uses: inserted, modified and removed lines each get their
own color. Switching the theme recolors the highlights at once, without another edit.

**Highlights sit on the lines the agent changed.**
When the file was open in the editor during the edit, the highlight was placed on line
numbers of the new version while the editor still held the old text, and after the file
reloaded it drifted below the insertion, onto lines the agent never touched. The plugin
now reloads the file from disk first and matches the changed lines against the text in
the editor. A line the editor does not contain (because of unsaved changes, say) is not
highlighted at all, rather than painting its neighbour.

## 0.3.9 — 2026-09-19

**Config switches are now called `enable`, the way coddy-agent spells them.**
FoxxyCode used to call them `enabled`, so a `config.yaml` did not travel between the
two agents: a file carried over loaded without complaint, yet every switch stayed at
its default. `enable` is now the name everywhere - in the file, in the schema your
editor validates against, in the settings form and in the JSON API. The old `enabled`
keeps working: it is read as `enable`, `foxxycode -t` only warns about it, and the
next save from the settings screen rewrites the key together with the comment above
it. When a section sets both, `enable` wins.

## 0.3.8 — 2026-09-19

**A permission answer is no longer lost.**
Rarely, but it happened: Allow or Reject could come to nothing when the answer
arrived in the fraction of a second while the prompt was already visible but not
yet ready to take it. The chat reported the answer as delivered while the turn
went on waiting for its timeout. That gap is gone. A session also stops carrying
the "waiting for permission" mark when the prompt itself could not be shown
because the connection had dropped.

## 0.3.7 — 2026-09-18

**The fox mark replaces a faceless icon.**
The tool window stripe showed a pair of `</>` chevrons, and the card in
`Settings | Plugins` and on the JetBrains Marketplace was a grey placeholder
with no logo at all. Both now carry the orange FoxxyCode fox, the same one the
application icon uses. The tool window icon gained a separate dark variant, so
it reads equally well in Light and in Darcula.

## 0.3.6 — 2026-09-18

**The reasoning level in the composer follows the interface language.**
The reasoning level button next to the model picker showed "Minimal", "Low", "Medium" and
"High" even in a Russian interface. The button and its menu now read «Минимальный»,
«Низкий», «Средний» and «Высокий». A level the interface has no name for is still shown the
way it is written in the model settings.

## 0.3.4 — 2026-09-17

**The settings link to the FoxxyCode website.**
At the bottom of the settings, next to "API docs", there is now a "Website" link. The site has
the downloads of the plugins and the desktop app, a comparison with other agents, and the
changes of recent releases in English and Russian.

**Links from the panel open in your browser.**
"API docs" and the other links the panel opens in a new tab used to open an empty window on top
of the IDE. They now open in the default browser.

## 0.3.1 — 2026-09-17

**The FoxxyCode panel opens again in IDE 2026.2.**
Starting with 2026.2 (IntelliJ IDEA, PhpStorm, PyCharm, OpenIDE and other IDEs on build 262), the
JCEF embedded browser moved out of the platform core into a separate bundled plugin, "Web Browser
(JCEF)", and its classes are visible only to plugins that declare a dependency on it. FoxxyCode did
not declare one, so its tool window stayed empty in these IDEs and the IDE log showed
`NoClassDefFoundError: com/intellij/ui/jcef/JBCefBrowser`. The dependency is now declared and the
panel works; nothing changes in IDEs older than 2025.3. If the "Web Browser (JCEF)" plugin is
disabled, FoxxyCode shows a message asking to enable it instead of an empty window.

## 0.3.0 — 2026-09-17

**Versions now follow the 0.3.x line.**
Everything the roadmap assigned to 0.3.x has shipped: Subversion support on a par with git, the
IntelliJ plugin's own repository, fixes to the Windows build and to session rendering, the Debug
mode, background commands and subagents. So 0.2.95 is followed by 0.3.0, then 0.3.1, 0.3.2 and so
on. Updates arrive as usual; nothing needs to be reinstalled. What is planned for 0.4.x and later,
and what of it is already done, is marked in `ROADMAP.md` in the repository.

**The `.svn` service folder no longer shows up in the project.**
In a Subversion working copy the client keeps a `.svn` folder with a copy of every file. It used to
appear in the project tree the agent sees and in the file list for `@` mentions, and its contents
ended up in the turn's change snapshot. `.svn` is now skipped wherever `.git` is: after an
`svn update` or `svn commit` run by the agent, editing a message with a file rollback no longer
tries to "restore" the insides of the working copy.

**A session export names the SVN branch.**
`/export` and `foxxycode sessions export` wrote only the git branch into the document header. For a
session in a Subversion working copy the header now shows **SVN branch** (`trunk`,
`branches/feature-x`), and the JSON gets an `svn_branch` field. The branch is read from the local
working copy, without contacting the server.

## 0.2.95 — 2026-09-14

**You can send a follow-up while the agent is working.**
The composer is no longer locked during a turn. A message sent with the usual key or with the round
button (while the field has text, the button queues the message instead of stopping the turn)
appears above the composer, and the agent reads it at its next step - between tool calls, not after
the reply. Until the agent has read it, you can remove it with the cross. With an empty field the
button stops the turn as before, together with everything waiting in the queue. If this chat's turn
is running in another IDE window, the message returns to the composer with an explanation.

**Tool rows say what the agent is doing.**
A collapsed call row names the action in words ("reading a file", "running a command", "loading a
skill") and shows what it acts on next to it: the path, the command, the skill name or the page
address. A failed call is marked "(error)" right in the row, with no need to expand it. In the
expanded card the command sits in its own block after `$` with a copy button, and the header names
the shell the server runs it with. A loaded skill is shown as formatted text, a call with no
arguments shows a line with its state instead of `{}`, and the copy buttons became icons. The Copy
button and the time stay only under the reply that ends the turn.

**Branch working copies are created inside the project.**
When the agent opens a branch in a separate git worktree, the copy goes to
`.foxxycode/worktrees/<branch>` inside the project, not to the agent's home directory.
The folder excludes itself from `git status`, and the IDE does not index it, so search and
navigation no longer show every class of the project a second time.

**A renamed conversation moves up in History.**
A pinned title, a change of mode or model now move the conversation to the top of History, just like
a new message. Long conversations are saved faster: another message no longer makes the whole
transcript get encoded again.

## 0.2.94 — 2026-09-14

**A Sessions table in Settings → Sessions.**
A new settings section gathers the saved conversations in a table: model, number of messages,
tokens spent, dates created and last changed. You can search it, select single rows or the whole
page, and delete the selection with one button. The conversation open right now is marked and
protected from deletion. In the IDE panel the table, like History, respects the "This project
only" checkbox: while it is on, only the conversations of the open project are shown and deleted.

**Your own `AGENTS.md`, `DESIGN.md` and rules in every project.**
`AGENTS.md` and `DESIGN.md` from the agent's home directory (`~/.foxxycode` or the directory set in
`FOXXYCODE_HOME`) and the rules from its `rules` directory now load in any project, above the
project's own files. `instructions.files` accepts `${FOXXYCODE_HOME}`, `${CWD}` and `~`, and lists
`AGENTS.md` and `DESIGN.md` by default: both project files still reach the model once each.

**Settings → MCP servers shows the real path to `mcp.json`.**
The hints on the servers named the global file `~/.foxxycode/mcp.json` even when the agent's home
directory is somewhere else. They now show the file the server was actually read from, and the
add-server form shows the real path of the global `mcp.json` when it already holds servers.

**Password sign-in for the `foxxycode serve` web UI.**
A server open to the network can be closed with a password: `foxxycode serve set-password` writes
the account to `config.yaml`, and the browser shows a sign-in form first. The IntelliJ and VS Code
panels and the `foxxycode desktop` window talk to the server on `127.0.0.1` and do not show the
form, even when a password is set.

## 0.2.93 — 2026-09-14

**A `config.yaml` saved in Notepad reads like any other.**
A settings file with Windows line endings and the byte order mark Notepad adds no longer
confuses validation: the `# yaml-language-server:` header is found, and an error points at the
line the editor shows. Saving from the settings keeps the file's existing line endings and no
longer adds a blank line under every comment. A YAML parse error names the line where the file
stopped parsing, not the start of some block further up.

**Project "History" finds its sessions however the path is spelled.**
The panel lists the sessions of the open project. When the project was opened through a
symbolic link and a session was started on the real path (or the other way round), that
session was missing from the list. Paths are now compared as folders: links are resolved, and
letter case does not matter on Windows and macOS.

**The Copy button and time under your own message are indented.**
Under agent replies and system messages this row sits away from the card edge, but under a
user message it was pressed against the edge. The spacing is now the same everywhere.

**The plan exit card uses the right word for agent mode in Russian.**
In the Russian interface, the card that switches from a plan to work now reads «Агентный режим»
and «Переход в агентный режим…», the correct wording for agent mode.

## 0.2.89 — 2026-09-14

**The plugin updates itself through a plugin repository.**
You no longer need to download a zip from GitHub and install it with "Install Plugin from Disk"
every time. Add `https://hijera.github.io/foxxy-agent/updatePlugins.xml` once under
**Settings → Plugins → ⚙ → Manage Plugin Repositories**, and the IDE finds FoxxyCode on the
Marketplace tab, installs it and offers updates like for any marketplace plugin. The address
always points at the latest release: it is updated automatically as soon as a new plugin is
built.

## 0.2.88 — 2026-09-14

**Scheduler job editor errors are readable in the light theme.**
Error messages in the job editor ("Required field" under an empty field, the hint under the
schedule when a cron expression cannot be parsed, and the reason a job could not be saved)
were pale pink: that color was picked for a dark background and almost disappeared on a light
one. In the light theme they are now dark red and easy to read. Dark themes are unchanged.

## 0.2.86 — 2026-09-14

**Delete buttons in the settings are clearly visible in the light theme.**
The trash buttons on providers, models, skills and MCP servers, and the "Sign out" button after
signing in with ChatGPT or NeuralDeep, were pale pink on white in the light theme and looked
disabled even though they worked. They are now red and easy to read, while a button that really
is disabled stays noticeably paler. Dark themes are unchanged.

## 0.2.85 — 2026-09-14

**The root `AGENTS.md` goes to the model once, not twice.**
The project's root `AGENTS.md` landed in the system prompt twice: among the project rules and
again under "Project instructions", because the same file is listed in `instructions.files` by
default. It now enters the prompt once, and every request to the model, at every step of a
turn, gets shorter by the size of that file: for a 24 KB `AGENTS.md` that is about 6 thousand
tokens by the context window estimate. The "System prompt" segment of the window shrinks by the
same amount, and the "Rules" segment stays the same. `DESIGN.md` is also included only once now
when it is listed in `instructions.files`.

## 0.2.84 — 2026-09-14

**Search in Settings → Skills explains where skills come from.**
The search box above the installed skills searches the marketplaces from the "Remote skill
sources" section. While that section is empty, it no longer silently answers "No matching
skills found"; it says that you first need to add a source, such as `owner/repo`, and save the
settings.

**Skills from a source you just saved are found right away.**
If you looked at the search before the source was saved, it kept showing the old empty list
after "Save" until the settings were reopened. The list is now re-read after sources are saved
and after a sync.

**Skill install and update messages are translated into Russian.**
Under the search, the Russian interface now shows translated messages instead of the English
"Installed …" and "Updated …".

## 0.2.83 — 2026-09-14

**The connection relay label on the swarm map is no longer cut off.**
On the left of the swarm map, each row of nodes is labeled with its level. The Russian label of
the first row did not fit its field and was cut off at the start. The field is wider now and the
label shows in full. The swarm map opens when a relay is selected as the environment.

**The disabled scheduler hint suggests `foxxycode serve --scheduler`.**
Instead of the `-scheduler-enabled` flag, the scheduler panel now suggests enabling
`scheduler.enable` or running `foxxycode serve --scheduler`. For the agent the plugin starts,
the simplest way is to enable `scheduler.enable` in the settings.

## 0.2.81 — 2026-09-13

**The agent no longer sees swarm pairing tokens.**
When the agent reads the settings with the `config_get` tool, values from
`swarm.pairing_tokens` now come back masked, just like provider keys. Before, the agent received
them in plain text, and a token could end up in a model reply and in the chat history.

**`config.yaml` can be checked without starting the agent.**
The program the plugin starts can now validate the settings file: `foxxycode http -t` checks it
against the schema and prints every error with its line and a hint on how to fix it, such as a
typo in a key that the agent would silently skip at startup. `foxxycode http --dry-run` also
checks what the file points to: whether the provider answers and accepts the key, whether MCP
commands are found, whether the port is free. Nothing is started or created, and the file itself
is not changed. `foxxycode`, `foxxycode acp` and `foxxycode serve` understand the same flags.

## 0.2.79 — 2026-09-13

**Rules from nested `AGENTS.md` files load when the agent enters a folder.**
Before, at the start of every chat the agent walked the whole project looking for nested
`AGENTS.md` files. Now a folder's `AGENTS.md`, together with every `AGENTS.md` on the way to it
from the project root, loads when the agent opens a file from that folder with a tool or you
attach a file from there to a message, and stays until the end of the chat. Folders the agent
never entered are not read at all, and an `AGENTS.md` created mid-chat is picked up as soon as
the agent goes there. The root `AGENTS.md` still loads every time.

**A new chat in a large project starts without a pause.**
The agent no longer needs to walk the project tree before the first call to the model. On a
workspace of about 700 thousand files this pause reached more than 20 seconds; now it takes a
fraction of a second.

## 0.2.78 — 2026-09-12

**A model error now names the provider and the address.**
When a request to the model fails, the chat message starts with the name of the `providers`
entry and the address the request actually went to: `provider "neuraldeep"
(https://api.neuraldeep.ru/v1): … 401 Unauthorized`. Before, a bare `401` arrived, and with
several providers there was no telling whose key it was. This is especially visible when a
provider with `type: openai` has no `api_base`: requests then go to `api.openai.com`, and now
that shows right in the error text.

**A model that went silent is asked again at once, without a minute of waiting.**
A hub usually runs several servers behind one model name, and a broken one answers every
attempt with silence. Before, such a call immediately showed the provider wait banner with a
one-minute pause; now the same request is first resent immediately and may reach another server
of the group. The banner appears only if the retry is silent too. It is turned off together with
the wait: `agent.llm_stall_retry: false`.

**A reply made only of reasoning is asked again first.**
When the model finishes a step with no text and no tool call, the agent first resends the same
request once and only then asks the model to continue. So the history sometimes shows two
"thinking" bubbles in a row, after which the turn goes on as usual. This is most often seen on
`gpt-oss-120b`.
