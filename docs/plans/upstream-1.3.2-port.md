# Upstream 1.3.2 port

## Scope

Port the complete range
`8fd087c88f2c7c645a4db5b291dc42afb3cb08e7..c63f30db86be9fbd929469fb01711ab08d9f1694`
from `coddy-project/coddy-agent` through tag `1.3.2`. The fork base is PR #183
(`759ddb1f1004ca4a6c27f266194090d5243fcaeb`), not `main`: this patch must merge
only after #183. The range contains 84 commits: 60 constituent changes and 24
integration merges. The merge commits are reviewed through the consolidated net
change and their constituent commits, not applied a second time.

The port adds the decisions safety check and its settings, persistent session
permission modes, session naming and immediate first-message behavior, print-run
origin and filtering, empty-session rules, Files source colouring and previews,
the installable PWA and notifications, scheduler/rail counters, ACP tool kinds
and announce deduplication, and the Stop, queue and opening-read fixes. The two
older partial mode-restoration records are completed by the opening-read,
admission, retry and 404-settlement work in this range.

## Fork adaptations

Keep FoxxyCode branding, routes, headers, tool names, configuration addresses and
both documentation languages. Preserve the fork's retry/continuation policies,
complete tool calls at a truncated answer, cumulative usage, single-flight
session loading, `PlanNoSelfRun`, autocomplete/title behavior, Windows config
mutex, loopback/proxy rules, custom live-status targets and existing mode/model
and reasoning defaults. The new-chat model and valid reasoning cookie remain
preferences rather than overwriting the session being opened.

Stop keeps the released reader's transcript together with its frame cursor: a
failed cancel cannot erase a partial answer or attach its continuation to an
earlier turn. A failed workspace application leaves the selected branch visible
and keeps the draft and pending pick for retry. The browser check opens a
collapsed diff explicitly before asserting its token colours.

Coddy-branded screenshots and videos are not copied. New documentation images
are captured from the real FoxxyCode binary with neutral fixtures. The PWA icons
are rendered from `docs/assets/foxxycode-favicon.svg`, including a separate
maskable safe-area variant. The six upstream demo-video replacements and the
general Coddy screenshot refresh are intentionally represented only by the new
FoxxyCode captures needed by the changed pages.

## Validation evidence

- `go test -tags=http ./external/httpserver -count=1` passes the complete HTTP
  package after the session-loader fixes.
- The full Vitest run passes 417 files and 4,441 tests. The decisions
  schema-overlay failures found during the port are fixed by the Russian schema
  translations; the Stop and workspace fixes pass their complete files (77
  tests together).
- The real Files/Edits browser stand passes all checks, including relayed media,
  SVG isolation, sandboxed HTML, PDF viewing, picture copy/save, syntax colouring
  and the collapsed-diff adaptation.
- Real FoxxyCode captures cover the Files renderers, the picture menu, Views,
  Worktree, Notifications, decisions, branch refresh, session naming, first-turn
  preparation and the sent-image thumbnail.
- `go test ./internal/forkguard -count=1`, the docsgen check and the upstream
  rebrand check pass. Rebrand notes are existing compatibility strings and the
  intentional upstream remote name, not structural leftovers.
- `make site-check`, `make lint` and `npm run test:layout` pass. The site run
  covers its typecheck, 56 tests, production build and bilingual publication.
- The first full regression run exposed a byte-versus-rune assumption in
  `TestDocMentionIsBoundedWithTheWayToReadTheRest`: the reader budget is in
  characters, so the test now uses `utf8.RuneCountInString`. The MCP reload test
  failed under concurrent load and passes five isolated repetitions; its code is
  unchanged.

The final `make docs-check && make test` passes on the deliverable: the embedded
UI build, 417 SPA files and 4,441 tests, and the full-tag Go tree. `make lint`,
`make check-windows`, `make lint-windows`, `make site-check` and
`npm run test:layout` also pass. The implementation commit is named in
`upstream-state.yaml` and used by the completed records in `ports.yaml`; this
report does not stand in for that commit reference.
