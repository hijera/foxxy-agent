---
name: upstream-review
description: Review a coddy-agent port into FoxxyCode against the original upstream changes, the fork divergence registry and the port ledger. Use to audit a prepared or implemented upstream wave for omissions, regressions and incorrect port status.
---

# Review an upstream port

Review the requested wave rather than importing additional upstream work. Read
`AGENTS.md`, `.cursor/rules/upstream-divergences.mdc`, `ports.yaml` and the
applicable scoped Cursor rules. Use `upstream-state.yaml` for the pinned checkpoint,
`UPSTREAM_SYNC.md` for the current checkpoint's history and standing registry, and
`status`/`resume` to expose the campaign and prepared-wave evidence without modifying
anything. Consult `docs/plans/upstream-sync-history.md` only when the review needs an
older wave's detailed context.

## Establish the comparison

Identify full upstream base/target SHAs and the fork base/result. A prepared
worktree has its bundle under its private Git directory in `upstream-port/`:
`manifest.json`, `scan.json`, `scan.md`, `original.patch` and `adapted.patch`.
Use `git rev-parse --absolute-git-dir` in that worktree to locate it. The manifest
pins the fork base and upstream endpoints. If there is no bundle, obtain the
range from the request or wave record rather than guessing from release names.

Run these using the helper from a checkout that contains it:

```bash
python scripts/upstream.py scan --from <upstream-base> --to <upstream-target>
python scripts/upstream.py check --base <fork-base>
python scripts/upstream.py ledger-check
```

Pass `--repo <fork-worktree>` before the subcommand when needed. These reports
are evidence for review, not a passed test suite. Inspect the original diff and
commit dependencies as well as the net range: changes later reverted, merge
commits, partial ports and earlier out-of-order ports need separate accounting.

## Check package ownership

Compare `python scripts/upstream.py packages --upstream <source-base-sha> --fork-base <fork-base>`
with the same report for the reviewed upstream target and committed fork result.
Use the actual source revision for the first report, even when the ledger
checkpoint trails a pending wave. Inspect local edits separately.

- Match direct imports against `scripts/upstream_imports.py` by exact path.
  Missing local copies are expected. Check nested packages separately. Verify
  the reviewed module SHA, replacement and sums with the read-only preview
  `python scripts/upstream.py pin-imports --to <reviewed-pin-sha>` and the
  results of `go mod tidy -diff`, `go mod verify` and `make test-imports`.
  Flag unrelated module updates in selective ports. Check whether newly copied
  public packages can be used unchanged through a direct import.
- Check the `sync-sources` report for skipped paths, unresolved conflicts and
  outside-scope files. Compare changes to shared patches and fork-only sources.
  Pay particular attention to extension paths in `upstream-policy.yaml` and
  HTTP registrations in `external/httpserver/foxxy_extensions.go`.
- Inspect the final diff against the PR base for reordered keys, wholesale
  formatting changes and duplicate fixtures. Check parsed values, significant
  ordering and required published copies before accepting a smaller diff.
- Check npm manifest and lockfile changes together. Require a rebuilt UI for
  UI changes and flag any tracked generated output, including `external/ui/chunks/`.
  The exports, package pin and successful source merge do not close a wave.

## Compare behavior, not just matching hunks

- Account for each selected upstream change as implemented, deliberately
  adapted, deferred or skipped. Check that an omission has a reason and that
  partial/deferred work remains visible in the ledger backlog. For a similar fork
  feature, expect upstream-first adaptation with adapted tests; `identical_upstream`
  requires the complete changed implementation and test set to match after normalization.
- Inspect each affected registry entry and its guard tests. A cleanly applied
  patch can still undo fork behavior; retained `fork(...)` comments alone do
  not prove preservation. Follow the registry's owner-decision requirements
  before proposing that a divergence be retired.
- Verify rebranding in code and paths: `coddy` -> `foxxycode`, `Coddy` ->
  `FoxxyCode`, `CODDY` -> `FOXXYCODE`. Check callers, imports, package/module
  owners, routes, environment names, fixtures and docs together. Preserve exact
  direct imports and their Go module metadata during this check. Keep explicit
  compatibility contracts and provenance. Mechanical patches can rename
  semantic values such as `engine: coddy` incorrectly; review those hunks.
- Check binary and non-UTF-8 files against the original patch; preparation keeps
  their payloads unchanged. Adapted text patches lack original blob IDs and are
  not suitable for `git apply --3way`. Never infer correctness from apply success.
- Follow the workflow obligations for changed behavior: tests, HTTP/OpenAPI,
  schema publication, CLI packaging, text encoding, trust gates, build tags,
  localization, rebuilt UI assets, screenshots and documentation as applicable.

Run `verify-wave` with the relevant behavioral guards, real packages and build tags,
and verify that tests actually execute. A full close report must belong to the current
`HEAD`, contain no failed/no-tests/unavailable/timeout command and match the manifest
range. Baseline comparison distinguishes failures introduced by the port from existing
ones, but does not make either green. Do not claim the whole suite is green from registry
validation or a targeted test.

## Report findings

Lead with actionable findings: severity, current file/line, concrete regression
or omission, and supporting upstream/fork evidence. Separate questions requiring
an owner decision from confirmed defects. If no actionable findings remain,
say so and name material validation limits.

Review ledger evidence: source SHA, fork commits, reason and remaining work.
`record` verifies commit existence and fork ancestry, not semantic equivalence;
do not accept its success as proof of a completed port. Review is read-only
unless the operator also requested fixes or journal updates. Do not close
partial work or rewrite divergence decisions merely to make the report clean.
