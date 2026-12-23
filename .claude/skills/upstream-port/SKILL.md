---
name: upstream-port
description: Plan and port coddy-agent changes into the FoxxyCode fork in reviewable waves, preserving intentional divergences and tracking partial ports. Use for upstream release syncs and selected upstream commit ports.
---

# Port coddy-agent into FoxxyCode

Run commands from the repository root. This skill supports the direction
`coddy-project/coddy-agent` -> `hijera/foxxy-agent`; resolve a different requested
direction before applying patches.

## Establish the range

Read `AGENTS.md`, `upstream-state.yaml`, `ports.yaml`, `UPSTREAM_SYNC.md` and
`.cursor/rules/upstream-divergences.mdc`. The state pins the full checkpoint and
target; the tracker holds the standing registry; use
`docs/plans/upstream-sync-history.md` only for historical context that the selected
wave needs. If the state and tracker are absent, use the operator's
explicit range and known port history; do not invent a synchronization checkpoint.

Inspect `git status --short` and `git remote` before an authorized sync.

Without state, use an agreed URL without passwords or tokens. Add a missing
remote with `git remote add upstream <agreed-url>`. Run
`python scripts/upstream.py check-remote <agreed-url>` to verify the effective
address without printing it. Stop if the check fails.
Run `git fetch --no-tags --no-prune --no-prune-tags --refmap= upstream <ref>` and pin the full SHA from
`git rev-parse --verify "FETCH_HEAD^{commit}"`. Use explicit SHAs for the range.

With state, the following commands use the pinned repository. The helper adds a
missing `upstream`, checks its effective URL after Git rewrites and stores tags
under `refs/upstream/tags/*` so same-named fork tags survive.

```bash
python scripts/upstream.py fetch
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py scan --from <upstream-base-sha> --to <target-sha> --fork-base HEAD
python scripts/upstream.py wave --from <upstream-base-sha> --to <target-sha> --fork-base HEAD --max-files 150 --max-changed-lines 12000
python scripts/upstream.py overlap --from <upstream-base-sha> --to <target-sha> --fork-base HEAD
```

`scan` inventories candidates, including merge commits, and annotates them from
`ports.yaml`. Missing records are `unreviewed`, not proof that a change is
unported. Cross-check the journal and fork history, especially partial and out-of-order
ports such as `deferred-351`. A merge's first-parent diff can overlap the branch
commits listed with it. Choose coherent changes, not every patch in the report.

For a range of many releases, plan with `wave` before selecting anything: it
cuts the range into waves ending at release tag boundaries, with commit, file,
divergence and unreviewed counts per wave. Both PR merges and squash commits ending in
`(#N)` are grouped as PRs. Use cost budgets to avoid oversized squash waves; conflict
budgets run normalized previews, and an indivisible oversized PR is flagged rather than
split unsafely. `overlap` reports the status of each changed path after branding
normalization and drops the files the fork already matches, so the review list is only
what actually differs. Check `mode_only` entries for file mode changes and review
binary, non-UTF-8 and special entries manually.

The script maps product branding in paths and checks both upstream and fork
paths for markers and registry sites. Inspect other renames and mapping
collisions manually. An empty divergence list is not a safety verdict.

## Choose how to carry each change

Follow [the source synchronization procedure](../../../UPSTREAM_SYNC.md#package-imports-and-source-synchronization).
Distinguish the ledger checkpoint from the upstream revision actually represented
by the committed fork sources. Selective ports and a wave under review can make
them differ. Resolve that source base and the reviewed wave target to full SHAs.

```bash
python scripts/upstream.py packages --upstream <source-base-sha> --fork-base HEAD --export build/<wave>-before
python scripts/upstream.py packages --upstream <target-sha> --fork-base HEAD
```

- **Direct imports.** Check the exact paths in `scripts/upstream_imports.py`.
  Preserve their Go module name during rebranding, including the versioned
  replacement and checksums. Subpackages such as `markup/xwindow` remain local.
  Review new public leaves for internal dependencies, build tags, assets and
  fork-specific behavior. Prefer a direct import when the package works
  unchanged. Update the import list, callers, audit and test coverage together.
- **Shared sources.** Use the three-way merge below for a reviewed source range.
  Keep local patches in the committed files. The exported `shared.diff` and
  `extensions.zip` are review artifacts. Do not apply them again after merging.
- **Dictionaries and schemas.** Merge entries by key, preserving local formatting,
  comments and order unless behavior requires a change. Reuse existing test
  fixtures. Compare parsed content before and after cleanup and check
  `git diff --stat <pr-base>...HEAD` after committing.
- **FoxxyCode extensions.** Keep dedicated files and packages separate, protect
  their paths in `upstream-policy.yaml` and register fork HTTP routes in
  `external/httpserver/foxxy_extensions.go`. Investigate collisions with new
  upstream files before moving or replacing any extension.
- **UI.** Review npm dependencies and the lockfile together. Build from sources
  with `make build TAGS="http ui"`. Keep generated files including
  `external/ui/chunks/` out of the index.

## Port a wave

Prepare a new worktree and review bundle when the wave is ready:

```bash
python scripts/upstream.py prepare --wave <name> --from <upstream-base> --to <target> --fork-base HEAD --worktree worktrees/<name> --dry-run
```

Remove `--dry-run` to create `codex/upstream-<name>`. The command preserves source
checkout edits and refuses existing branches/paths. Only the committed fork
base is included; commit required tooling separately or invoke it from the
original checkout with `--repo <worktree>`.

The printed bundle path contains the original and mechanically rebranded net
patches, scan reports and pinned SHAs. Patches are not applied. Inspect the
ledger before selecting hunks: the net patch includes already recorded ports.
Review binary/non-UTF-8 payloads separately; their contents are not rebranded.
For a hand-applied change, check the selected hunks with `git apply --check`
in the new worktree. Respect the same ownership and path policy as `apply`. Adapted text patches cannot use
`--3way` because their upstream blob IDs no longer describe the rebranded text.

In the prepared worktree preview the selected source range. Preview the module
update only when the whole revision is in scope.

```bash
python scripts/upstream.py sync-sources --from <source-base-sha> --to <target-sha>
python scripts/upstream.py pin-imports --to <target-sha>
```

After reviewing each report, repeat the applicable command with `--write`.
`sync-sources` writes clean Go and UI source merges. Inspect skipped paths,
conflicts and the outside-scope list separately. For a selective port, use
`preview` and `apply` with a narrow `--include` selection on `apply`.
Avoid applying the same change through both routes. `pin-imports` updates all
direct packages together. Keep the existing pin when a selective change would
pull in unreviewed changes and record any outstanding dependency work.
After a pin change run `go mod tidy -diff`, `go mod verify` and `make test-imports`.
Confirm the caller tests with the relevant build tags. Refresh `UPSTREAM_PACKAGES.md`
from committed sources after an ownership change or a complete wave.

`preview` runs the
normalized three-way merge and reports conflicts as divergence candidates;
`apply` writes only its clean dispositions into the working tree, never staging
or committing, and skips paths with uncommitted edits. Structural and conflicted
rows stay manual. `upstream-policy.yaml` also keeps manual/generated/skipped paths out
of application, and every matched `fork(...)` or registry site blocks even a clean merge.
Use `--include`/`--exclude` only to narrow this safe set. After the mechanical step, run
`rebrand-check` and the wave guards before recording.

Follow `.cursor/rules/workflow.mdc` and the scoped rules for touched files.
Keep substantive project rules there; this skill does not supersede them.

- Group related changes by dependency. Establish the fork base SHA before edits
  and use an isolated branch/worktree when needed to preserve existing work.
- Compare upstream intent, tests and implementation with the fork. Preserve
  deliberate fork behavior even when a patch applies without a conflict.
  Follow each registry entry's next-change instruction, including owner
  decisions where required. Do not retire an entry merely to make tests pass.
- Rebrand imported product names in **code and paths**, not only visible copy:
  `coddy` -> `foxxycode`, `Coddy` -> `FoxxyCode`, `CODDY` -> `FOXXYCODE`.
  This includes identifiers, package/import paths, string literals, environment
  variable prefixes, CLI names, routes, filenames and directories. For example,
  port `cmd/coddy/main.go` into `cmd/foxxycode/main.go`, and update its callers,
  tests, fixtures and documentation consistently. Use the existing fork's
  module/repository addresses; token replacement alone does not change owners
  such as `coddy-project` into `hijera`.
  Exempt the exact direct imports and their module metadata from these mappings.
  Keep upstream provenance URLs/SHAs and documented compatibility aliases or
  semantic values intact where the repository contract requires them (for
  example, an existing `engine: coddy` value). These are explicit exceptions,
  not a reason to leave upstream branding in new fork code. Record exceptions
  in the wave report. `scan` reports mappings. `sync-sources --write` applies them.
- For directly imported changes, record the reviewed module SHA and test evidence.
  File equivalence alone cannot establish what the pinned dependency provides.
- Carry tests with the behavior; add a failing reproduction before implementing
  changed behavior as required by the repository workflow. Review dependencies
  on earlier upstream changes instead of copying whole divergent files.
- When the fork already has a similar feature, run `equivalence --commit <source>`.
  For shared sources default to `adapt_upstream`. Take upstream's implementation with minimal intentional
  modifications and adapt its tests. `identical_upstream` requires every changed
  implementation and test file to match after normal normalization; never skip merely
  because the fork has an analogous feature. Keep `ported` for the strict identical case
  and `adapted` for an upstream-first adaptation, after the guards pass.

## Verify and report

```bash
python scripts/upstream.py check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha> --run
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run
python scripts/upstream.py --repo <fork-worktree> verify-wave --level full --run --format json --output verification.json
python scripts/upstream.py resume --worktree <fork-worktree>
python scripts/upstream.py ledger-check
go test ./internal/forkguard -count=1
```

`check` produces a review checklist, not a test verdict. It includes local
untracked paths and recovers registry sites/markers from the base revision.
Run the identified behavioral guards in their owning packages with appropriate
build tags; a successful Go invocation that runs zero matching tests is not
validation. Registry integrity alone does not prove behavior survived.
`verify` builds exactly those guard commands and, with `--run`, executes them.
`verify-wave` adds affected or full wave gates. Its explicit `upstream-guards.yaml`
entries can name argv, cwd, build tags, OS and timeout where inference is insufficient;
`failed`, `no_tests`, `unavailable` and `timeout` are not passes. A baseline report for
the same range classifies new versus pre-existing failures without hiding either.
`rebrand-check` is the mechanical gate for leftover upstream branding; it exits 1 on
structural errors, and `--strict` also gates review notes.

Complete the applicable workflow checks: HTTP/OpenAPI, configuration schema,
CLI packaging, UI rebuild/i18n/screenshots, documentation, Windows and build-tag
boundaries. Follow the existing schema publication rule for renamed/removed
keys. Finish with the required regression and lint gates and state unavailable
checks precisely.

Create the wave's decision draft with `close-wave --draft reviewed.json`, fill every
non-automatic decision, and commit the port before full verification. `resume` inspects
the existing manifest without recreating anything. Close only with a clean tracked tree
and a passed `full` report that verified the same `HEAD` and a clean tracked tree
before and after running its commands.

```bash
python scripts/upstream.py --repo <fork-worktree> close-wave --draft reviewed.json
python scripts/upstream.py --repo <fork-worktree> close-wave --decisions reviewed.json --verification verification.json --dry-run
python scripts/upstream.py --repo <fork-worktree> close-wave --decisions reviewed.json --verification verification.json
```

Closure rejects missing/open decisions and out-of-order ranges. It records a redundant
merge automatically when a clean merge of its two parents reproduces its exact tree
and every side commit has a completed decision in the range. After checking verification
evidence, it advances the state checkpoint. If the ledger write succeeds and the state
write fails, fix the reported state and rerun closure; do not advance the journal by hand.

Record each reviewed upstream commit in `ports.yaml` using a full upstream SHA,
status (`ported`, `adapted`, `partial`, `deferred` or `skipped`), `fork_commits`,
`reason` and `remaining`. Full fork commit SHAs are required for ported, adapted
and partial entries; keep uncommitted work in the wave report until those commits
exist. For example, from the checkout containing the helper:

```bash
python scripts/upstream.py --repo <fork-worktree> record --upstream-commit <source> --status adapted --fork-commit <result> --reason "Adapted to fork behavior" --dry-run
python scripts/upstream.py --repo <fork-worktree> record --batch reviewed.json --dry-run
```

`--batch` takes a JSON array of the same entries and records them in one atomic
write; a large range should be recorded that way rather than one invocation per
commit. The batch is all-or-nothing against the existing ledger.

Remove `--dry-run` to write the existing ledger. Repeat `--fork-commit` for
multiple commits, and `--remaining` for unfinished items. Updating a different
existing decision requires `--update`; supply the entire new decision. Recording
resolves refs and checks that fork commits belong to the worktree's HEAD history.
It does not commit, push or prove behavior. The write uses a lock and atomic
replacement; YAML formatting/comments are normalized, but notes and other
records are retained.

Partial/deferred entries require concrete remaining work. Completed and
skipped entries have an empty remaining list. Update an existing record rather
than adding a second entry for the same SHA. Validate with `ledger-check`.

Resolve and verify abbreviated SHAs from the archived journal — now
`docs/plans/upstream-sync-history.md` — before recording historical decisions. The
ledger contains migrated historical entries; absence still means unreviewed, not
unported. Schema validation alone does not verify that commits exist or that behavior
was ported. Inspect the scan report's open backlog, including entries outside the
selected range; these entries are not automatically filtered by ancestry. Never
silently close a deferred item when moving the range forward. Keep deferred entries
open until their remaining work is resolved.

- For a full sync, account for every commit after the current checkpoint through
  the target and resolve all remaining work in that range. Only then refresh the
  full-sync fields in `UPSTREAM_SYNC.md`: checkpoint, previous checkpoint, fork
  implementation and wave report reference — and the pinned checkpoint in
  `upstream-state.yaml` through `close-wave`.
- For a selective or out-of-order port, record the per-commit decisions in
  `ports.yaml` and update the selective ports section in `UPSTREAM_SYNC.md`.

Append the wave narrative, validation log and follow-ups to
`docs/plans/upstream-sync-history.md`. For a full sync, cite that section from the
current-state table. Pushing, publishing and merging follow the operator's scope.

For a requested port audit, use the repository's
[upstream-review](../upstream-review/SKILL.md) skill to compare original upstream
intent with the final fork behavior and ledger evidence.
