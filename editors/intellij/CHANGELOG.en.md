## Unreleased — 2026-11-29

**Upstream port tracker.** `UPSTREAM_SYNC.md` now holds the current checkpoint, the steps for the next port, and the rules for preserving FoxxyCode's differences from upstream. Detailed port reports and test results are in `docs/plans/upstream-sync-history.md`.


**Clearer tool cards.**
File reads, search results, directory trees, file operations and checklist changes now have dedicated cards with their results and parameters. Documents show rendered Markdown and edit diffs, while SSH commands show the destination host and port. Long results can be expanded and copied.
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
