# Upstream 1.2.86–1.2.88 port

## Scope

Port the complete net range
`f573a2bbb5ee15fa4f06361aa8232b500c2c289e..1a295ccd2629da0f1bfa40ca8082a9171695d34c`
from coddy-project/coddy-agent through tag `1.2.88`, onto PR #174 head
`40e308487ae806001089befd4398c0c8110750b9` (the 1.2.85 port merged with current
main). The range contains 21 commits: 18 constituent changes and three redundant
PR integration merges.

- Build every published Docker platform with a binary of that platform, check the
  ELF headers in PR and release CI, and expose the same check as `make check-image`.
- Grow the composer with its draft, expand the docked field under the chat header,
  quote a transcript selection, keep pickers inside the expanded field, and open
  another session at its newest message. Start-screen permission chips follow the
  live configured mode and carry a first-turn pick safely.
- Mark unsaved settings, confirm closing over them, preserve edits made during a
  save, and refuse to save a form after its environment changed. Carry the HTTP
  `permissionMode` field, OpenAPI, tests, browser checks and documentation.

## Fork adaptations

Keep the `browser` build tag in Docker and release builds, FoxxyCode repository
addresses, localized dictionaries, editor integrations and every registered
behavioral divergence. Upstream-branded screenshots are not copied; the document
captures come from the real FoxxyCode UI.

The existing queue draft de-duplication, local command dispatch and shared
`handleSend` stay in place; expansion folds through those paths. The workspace
error/recovery path and the fork's `onModeChange` handler remain intact. Picker
placement retains the fork's visual-viewport and top-rail bounds while adding the
expanded-field bounds. An expanded field is measured from its stable bottom edge
to the target below the header, rather than feeding the dock's changing height
back into the calculation; the ordinary auto-growing field keeps its dock-based
ceiling. Expanded sheets end above the composer bar instead of covering it.

Settings keep the server response's preserved concurrent edits and the fork's
`rebaseSettings` flow. The dirty/save-and-close state wraps that flow rather than
replacing it with upstream's sent-document-only update. Existing translation keys
remain, with the new save-state and close-dialog keys added in English and Russian.

Chromium 104 does not support `:has()`: `ChatScreen` marks the docked block with
`chat-bottom-inner--expandable` and `chat-bottom-inner--usage`, and the expand and
jump controls use those markers. Dynamic viewport rules keep `vh` fallbacks, and
the new unsaved-save animation stops for both reduced-motion preferences and the
fork's reduced-effects host setting. Tests that instrument the reserve observer
now distinguish its `onResize` callback from the new quote/field observers.

The generated asset inventory is rebuilt only from assets present in this fork.
All 21 reviewed upstream commits are recorded in `ports.yaml`: 18 adapted
constituent changes reference implementation commit
`599bf95ce8c42d52b570a57c4371874591525f0a`; three integration merges are skipped
as redundant.

## Validation

- The focused Docker and HTTP Go tests pass, including the new permission-mode
  reload and OpenAPI contract tests.
- TypeScript checking and the focused port regression pass: 147 tests covering
  permissions, unsaved settings, composer height/expansion, quotes, session
  opening, message rendering, CSS contracts and i18n.
- The complete SPA suite passes: 397 files / 3,998 tests after the merge with current
  main. Its initial run exposed
  two contract failures (reduced effects and the docked-block source shape); both
  were corrected and covered by focused reruns.
- The embedded UI builds and the Chromium 104 compatibility check passes.
- Real-Chromium checks pass for long prompts, expansion, quotes, session opening,
  both shrinking and overlaying keyboards, and unsaved settings in both locales
  at desktop, phone and landscape sizes. The long-transcript scenario passes,
  including resizing, editing, two browsers and a swarm relay.
- Rebranding and registry-integrity checks pass. This wave touches no registered
  behavioral divergence. The real Docker image build was not run: Docker is not
  installed on the Windows host; the Dockerfile/BDD platform tests pass.
- The final native-Windows `make test` passes every full-tag Go package and the
  complete SPA suite. `make lint`, `make check-windows`, `make lint-windows`,
  `make docs-check`, `make site-schema-check` and the 94 upstream-helper tests
  pass on the resulting tree.

The port is delivered by PR #179 on `codex/upstream-1-2-88`; its final review includes
the merge with current main.
