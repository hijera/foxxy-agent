# Upstream 1.2.89 port

## Scope

Port the complete net range
`1a295ccd2629da0f1bfa40ca8082a9171695d34c..8fd087c88f2c7c645a4db5b291dc42afb3cb08e7`
from coddy-project/coddy-agent through tag `1.2.89`, rebased onto `main`
`e4bd1499f6021d98e67978d08ddab64616b95640`, the merge of PR #179. The
implementation commit is `70bc3956f48d9f00de940e2dc4fd6b99a49831b6`.
The range contains ten commits: eight constituent changes (six adapted and two
reviewed with nothing to carry) and two redundant integration merges.

- Add the Russian documentation tree, its navigation and translated schema
  descriptions, source stamps and translation checks, and bilingual generated
  hubs and llms documents.
- Select the documentation language on the CLI, console, HTTP, remote, ACP,
  messenger and agent-tool surfaces through `metadata.lang`,
  `FOXXYCODE_LANG`, locale detection and `lang=` requests.
- Add language-specific documentation libraries, Russian Snowball stemming,
  positional cross-language heading anchors and the web documentation reader's
  language support.
- Carry the same range's web UI fixes, shared image viewer behavior, KaTeX and
  WebKit compatibility, gateway polling test, command reference, completions and
  man page. Retain the fork's existing newer dependency and toolchain versions
  rather than taking the upstream updates.

## Fork adaptations

Keep FoxxyCode branding and GitHub Pages addresses, `/foxxycode/*` routes,
`X-FoxxyCode-*` headers, `foxxycode_docs_*` tool names, the fork's prompt/task
language plumbing and the existing mode, tool, IDE and desktop capabilities.
The upstream-only site generator and the Russian changelog are not added: this
fork generates translations through the existing `-publish` path and has no
English `docs/getting-started/changelog.md` source.

The Russian tree also covers fork-only pages and the current English sources.
The config descriptions follow the embedded FoxxyCode schema. Link localization
keeps shared assets and repository files at the correct depth and maps English
anchors to the translated heading at the same position.

## Validation

- Focused Go tests pass for `internal/docs`, `internal/docsgen`,
  `internal/tools`, `internal/session`, `internal/agent` and `cmd/foxxycode`.
- `make test-agent-rules` passes all Python, Kimi Code and OpenCode adapter
  contracts. `internal/forkguard`, the upstream branding check and the existing
  ledger validation pass; the only branding notes are the intentional NeuralDeep
  hub client compatibility strings.
- The full UI build, embedded asset synchronization, Chromium 104 check and
  full-tag `build/foxxycode.exe` build pass. A stray closing brace in the
  ported `ui/docs/api.ts` was found by this build and removed.
- Full `make docs-check` passes after regenerating the CLI and config references
  and stamping all 83 Russian pages. `make lint` passes all three Go tag passes
  and TypeScript checking. `make site-check` passes the website suite and builds
  439 documentation files, including both Russian llms documents.
- The first full regression run found a missing `HideConsoleWindow` in the new
  docsgen Git helper; the focused platform guard passes after fixing it. Its
  two-second MCP cancellation timing test failed under the concurrent full-test
  load and passes ten isolated repetitions without changing that unrelated code.
- `make test` passes the complete full-tag Go tree and all 397 SPA test files.
  Before the rebase it covered 4,170 tests; on the final merged-1.2.88 base it
  covers 4,210 tests. The fixed Windows guard and the session timing test pass
  without concurrent load. Focused Go suites, `make docs-check` and `make lint`
  also pass on the rebased commits.
- The real binary reads the Russian modes page, finds it by a Russian query and
  resolves the English section anchor. The live HTTP contents, search and page
  routes return the same Russian text as valid UTF-8. The real web reader renders
  that page and returns Russian search results. The PR evidence capture is
  published on the `screenshots` branch as
  `upstream-1.2.89/docs-reader-ru-dark-1280.png`, outside `docs/assets/`.

The port is in `build/upstream-1.2.88` on `codex/upstream-1-2-89`. All ten
source commits are recorded in `ports.yaml`, and `upstream-state.yaml` advances
the full checkpoint to 1.2.89 with the rebased implementation as evidence.
