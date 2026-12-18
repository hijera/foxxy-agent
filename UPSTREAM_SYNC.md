# Upstream sync tracker

Operational index for reviewed ports from `https://github.com/coddy-project/coddy-agent`
(remote `upstream`) into FoxxyCode. A direct `git merge upstream/main` is not used.

- **Per-commit decisions:** `ports.yaml` is the authoritative ledger.
- **Current state and standing divergences:** this file.
- **Detailed wave reports, validation logs and old follow-ups:**
  `docs/plans/upstream-sync-history.md`; read them on demand, not for every sync.

## Package imports and source synchronization

[Package audit](UPSTREAM_PACKAGES.md) covers the Go directories across build tags
and the npm manifests. The module still declares `github.com/EvilFreelancer/coddy-agent`.
A versioned `replace` resolves that name from `github.com/coddy-project/coddy-agent`.
Preserve the exact imports, module identity and checksums during rebranding.
Use `go install ./cmd/foxxycode` from a checkout. Installation with `@latest`
does not support this replacement.

The packages in `scripts/upstream_imports.py` share one revision. Run their tests
with `make test-imports`. Go downloads the whole module into its cache.
Prefer a direct import for each new independent package that works unchanged.
The fork keeps its branded X11 window and the Xvfb helper using local platform code.
Go's internal visibility and distinct types at the session and configuration
boundaries keep the other integrations local.

The UI imports npm dependencies from `external/ui/package.json`. Build with
`make ui-build` before using the Go UI tag. Keep the emitted entry points, workers,
styles and lazy chunks out of Git. The production binary embeds these files.

Use a clean checkout with committed fork changes. Install the helper requirements
from `scripts/requirements-upstream.txt`. Fetch both upstream revisions first.
`BASE` is the actual source revision already ported on this branch. `NEXT` is
the chosen newer commit on the same line of history. Use the full hashes when
tag names overlap with fork releases.

```bash
git fetch upstream main
python scripts/upstream.py packages --upstream "$BASE" --export build/overlay-before
python scripts/upstream.py sync-sources --from "$BASE" --to "$NEXT" --with-imports
```

The export directory must be new. It contains a file inventory, `extensions.zip`
with fork-only Go and UI sources, and `shared.diff` against a path- and
brand-normalized base. The committed fork sources remain authoritative.
Changes outside Go and `external/ui/src` (including assets, test data, manifests
and build scripts) need their own review. The export is a review aid and covers
only the source set listed in the inventory.

The combined command previews by default. It resolves the target once and runs
the same checks as `pin-imports` before writing sources. An invalid pin stops
the sync. Conflicts and protected paths still need review after a successful
pin update. For a selective change omit `--with-imports` to keep the current pin.
Use `pin-imports --to "$NEXT"` on its own for a dependency-only preview. A pin update moves all direct packages
at once. For a selective port review the full dependency change before updating
the pin and record any deferred changes. Source sync uses a three-way merge
between the normalized upstream base, fork HEAD and upstream target. Check the
outside-scope list and each skipped path. Policy protects local extensions,
direct imports, generated files and registered divergences. Keep new HTTP
registrations in `external/httpserver/foxxy_extensions.go`. Place new independent
features in their own packages or files and register dedicated paths in
`upstream-policy.yaml`. The pin command asks Go for the exact revision and sums,
and stops for a changed module name, missing package or new in-module coupling.

```bash
python scripts/upstream.py sync-sources --from "$BASE" --to "$NEXT" --with-imports --write
go mod tidy -diff
go mod verify
git diff --check
make test
make lint
make docs-check
```

Merge dictionary and schema changes by key. Keep local formatting, comments and
key order unless the change requires a different order. Check parsed values and
ordered arrays. Reuse the UI schema fixture for settings and translation tests.
Keep the published and embedded configuration schemas byte-identical with
`make site-schema-check`. Review `git diff --stat <pr-base>...HEAD` after committing.

Resolve skipped items by hand, format changed Go sources and review the diff.
After committing the source changes, refresh the audit from HEAD with
`python scripts/upstream.py packages --upstream "$NEXT"` and compare the new
inventory with the original export. Follow the wave verification and ledger
steps below. Source synchronization never updates the checkpoint or ledger.

## Current synchronization campaign

The machine-readable `upstream-state.yaml` pins the last full checkpoint and the requested
target; `ports.yaml` remains the per-commit decision ledger. Selective ports never advance
the full checkpoint. The pinned checkpoint is upstream `1.3.2`
(`c63f30db86be9fbd929469fb01711ab08d9f1694`). PR #198 provides sources through `1.3.22`. The wave under review targets `1.3.30`
(`5ced4ddcffd0b929359aee8579e603a3ed40959d`). The checkpoint advances when the reviewed
implementation is committed and the wave is closed with its verification evidence.

```bash
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py wave --from <checkpoint> --to 5ced4ddcffd0b929359aee8579e603a3ed40959d \
  --fork-base HEAD --max-files 150 --max-divergences 4
```

Use `upstream-policy.yaml` for guarded application, `equivalence` for upstream-first
adaptation decisions, and `verify-wave` plus `close-wave` for evidence-based checkpoint
closure. The complete operational contract is in `docs/contributing/build.md` and
`.claude/skills/upstream-port/SKILL.md`.

The completed 1.2.89 wave is recorded in `ports.yaml` and
`docs/plans/upstream-1.2.89-port.md`; its rebased implementation is
`70bc3956f48d9f00de940e2dc4fd6b99a49831b6`. The 1.3.2 wave is recorded in
`docs/plans/upstream-1.3.2-port.md`; its implementation is `6be3197a2e470e2206f2a85f79a7149c6f02e06e`.

## Current state

| Field | Value |
| --- | --- |
| Last full sync | Upstream `1.3.2`, 2026-12-04 |
| Upstream checkpoint | `c63f30db86be9fbd929469fb01711ab08d9f1694` |
| Previous checkpoint | `8fd087c88f2c7c645a4db5b291dc42afb3cb08e7` (`1.2.89`) |
| Fork implementation | `6be3197a2e470e2206f2a85f79a7149c6f02e06e` |
| Ledger backlog | None through 1.3.2; the two session-mode partials are completed |
| Wave report | `docs/plans/upstream-1.3.2-port.md` |

Selective and out-of-order ports do **not** move the full-sync checkpoint. An upstream
revision named as the comparison base of such a port is not itself a synchronization
checkpoint.

## Selective ports after the last full sync

### Mode restoration when switching sessions — completed by the 1.3.2 wave

Sources: upstream `2dda4dbf12e215cebfcab23511e536250ecc78ce` (`fix(ui): keep mode and model per session`) and `3c495d7a126c4757da6ba71bc76a1fd450c99637` (`fix(ui): settle the opened session's settings by the server's answer, not by History`). Selected against `upstream/main` at `aa36eb3fbaa53546461c6bb5348565b34ff7652b`; this is not a full sync through that revision.

- Ported the settings-only read used when a running session's transcript is restored from its stream shadow, and the shared settings mirror used by transcript and settings-only reads. Settings follow the viewed session independently of the transcript paint fence.
- Kept FoxxyCode's top-level `mode` snapshot and once-per-open selection guards. Added the fork-specific reset of those guards for Back/Forward hash navigation, which does not pass through `pickSession`, and per-session write guards for Mode, Model and Reasoning picks.
- Added regressions for reopening hand-picked and simultaneously running sessions, racing reads and writes, refused writes, quick Back navigation, and Gherkin coverage in `features/web_ui_mode_restoration.feature`.
- Both sources were originally `partial`. The 1.3.2 wave carries their remaining loading/admission, retry, failed-read settlement and latest-render fallback work, preserves the fork's new-chat model/reasoning preferences, and closes their `remaining` lists in `ports.yaml`.

## Next sync

Fetch upstream and pin the target SHA. Copy the SHA from the **Upstream checkpoint**
row in the current-state table into `base` for ledger planning. For source merges
use the actual source base described in [Package imports and source synchronization](#package-imports-and-source-synchronization).
Verify both revisions when a pending wave has already changed the fork.

```bash
git fetch upstream --prune
base='<SHA from the Upstream checkpoint row>'
target=$(git rev-parse upstream/main)
python scripts/upstream.py scan --from "$base" --to "$target"
python scripts/upstream.py wave --from "$base" --to "$target"
python scripts/upstream.py overlap --from "$base" --to "$target" --fork-base HEAD
```

1. Cross-check `unreviewed` candidates against the selective ports above and the fork
   history. Absence from `ports.yaml` means unreviewed, not necessarily unported.
   Use `scan` to account for commits and `overlap` to inspect the status of each
   changed path after branding normalization. Check `mode_only` entries for file
   mode changes even when they appear under **Already ported**. Review binary,
   non-UTF-8 and special entries manually.
2. Follow `.claude/skills/upstream-port/SKILL.md`. For every affected file, inspect
   `fork(...)` markers and the matching registry entry before taking an upstream hunk.
3. Run the relevant behavioral guards and the required project gates. Record every
   reviewed upstream commit in `ports.yaml`, including skips and partial ports.
4. Advance the full-sync checkpoint once all commits after the current
   checkpoint through the new target are accounted for and their remaining work
   is resolved. Record selective and out-of-order work in the selective ports
   section.
5. Keep this file operational. Put long narratives, test logs and superseded reports in
   `docs/plans/upstream-sync-history.md` instead of growing this file with each wave.

## Permanent divergence registry

The English source of truth, including code sites and guard tests, is
`.claude/rules/upstream-divergences.md` (mirrored as
`.cursor/rules/upstream-divergences.mdc`). Every code site has a `// fork(<id>)`
marker. `internal/forkguard` checks the markers, guard tests and the IDs in both
registry copies.

Before taking an upstream change, run `git grep -n 'fork(' -- <file>` and follow the
“Next upstream change” instruction. A new owner decision needs a row in both registries,
code markers and a guard test in the same change. Older per-wave decisions are archived
in `docs/plans/upstream-sync-history.md`; promote one here when a later port touches it.

<!-- divergence-registry:start -->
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
<!-- divergence-registry:end -->

## Fork origin

FoxxyCode shares Git history with coddy-agent at `9370936` (`0.9.26-4-g9370936`). The
first fork commit is `b74dc21`; the first fork tag containing the shared base is `0.2.2`.
Fork and upstream release numbers are independent.

```bash
git merge-base HEAD upstream/main
git describe --tags "$(git merge-base HEAD upstream/main)"
```

Everything after the shared base arrives through the waves recorded in `ports.yaml` and
the archived journal; fork commits do not flow back to upstream.
