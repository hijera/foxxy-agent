#!/usr/bin/env bash
# checks.sh — the project's commit-time gate. By default it runs the linter
# only (quick); tests are opt-in here - the express run belongs before the
# push, the per-combination tag matrix in CI. Invoked by .githooks/pre-commit;
# also runnable by hand. Exits non-zero when a requested check fails.
#
# Knobs (env vars) so the gate has one shared policy:
#
#   FOXXYCODE_HOOK_LINT   0|1              (default: 1)   run `make lint` (gofmt -s over every Go file, golangci-lint over every build, then the SPA type check)
#
#   FOXXYCODE_HOOK_TESTS  off|fast|full|matrix  (default: off) additionally run tests:
#       off     no tests (lint only — the quick default)
#       fast    go test ./...          quick base-tag unit tests (~seconds)
#       full    make test              express run: UI + every tag once (minutes)
#       matrix  make test-matrix       every build-tag combination (what CI runs)
#
#   FOXXYCODE_HOOK_DOCS   0|1              (default: 1)   when the commit touches the documentation
#                                      (docs/, README.md, README.en.md, AGENTS.md, DESIGN.md, CONTRIBUTING.md,
#                                      the config schema), check the generated pages, the
#                                      links and the assets with `go run ./cmd/docsgen -skip-cli -stale-translations warn`
#                                      (the CLI reference needs a full-tag build and stale translations
#                                      stay fatal in CI's `make docs-check`)
#
#   FOXXYCODE_HOOK_FORMAT 0|1            (default: 1)   when the commit stages SPA sources
#                                      (external/ui: .ts, .tsx, .js, .jsx, .mjs, .cjs, .css,
#                                      .json, .html; package-lock.json and build output aside),
#                                      check those files with Prettier (`prettier --check`).
#                                      Only the staged files: the tree is formatted file by file
#                                      as it is touched, never in one sweep
#
#   FOXXYCODE_HOOK_SKIP   1                bypass the whole gate (prints a warning)
#
# Exit code: 0 = everything requested passed (or skipped), non-zero = a failure.
set -uo pipefail

log() { printf 'checks: %s\n' "$*" >&2; }

# git exports repo-location vars (GIT_DIR, GIT_INDEX_FILE, GIT_PREFIX, ...) into
# the hooks it runs. When this gate is invoked from .githooks/pre-commit they
# leak into every `git` a test shells out to (e.g. internal/gitws's worktree
# tests) and point it at the wrong repo/index. Strip them so any test we run
# sees a pristine git environment, exactly as if run from a normal shell.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR \
      GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_INDEX_VERSION \
      GIT_NAMESPACE GIT_REFLOG_ACTION

if [ "${FOXXYCODE_HOOK_SKIP:-0}" = "1" ]; then
  log "FOXXYCODE_HOOK_SKIP=1 — gate bypassed, nothing run."
  exit 0
fi

# Resolve repo root so the gate works from any caller's cwd.
if root=$(git rev-parse --show-toplevel 2>/dev/null); then
  :
else
  root=$(cd "$(dirname "$0")/.." && pwd)
fi
cd "$root" || { log "cannot cd to repo root '$root'"; exit 1; }

if ! command -v go >/dev/null 2>&1; then
  log "Go toolchain not found on PATH — cannot run the gate."
  exit 127
fi

tests="${FOXXYCODE_HOOK_TESTS:-off}"
lint="${FOXXYCODE_HOOK_LINT:-1}"
status=0

# --- lint (the quick default check) ---
if [ "$lint" = "1" ]; then
  if command -v golangci-lint >/dev/null 2>&1; then
    log "lint: make lint" ; make lint || status=1
  else
    log "golangci-lint not installed — skipping lint (set FOXXYCODE_HOOK_LINT=0 to silence)."
  fi
fi

# --- format: Prettier over the SPA sources the commit stages ---
# Read each blob from the index so partial staging checks what will be
# committed. node_modules comes from `make ui-deps` when lint did not install it.
format="${FOXXYCODE_HOOK_FORMAT:-1}"
format_ran=0
if [ "$format" = "1" ]; then
  fmt_files=()
  while IFS= read -r -d '' f; do
    case "$f" in
      external/ui/package-lock.json | external/ui/src/styles.css | external/ui/src/ui/App.tsx | \
      external/ui/app.js | external/ui/styles.css | external/ui/events-worker.js | \
      external/ui/index.html | external/ui/chunks/*) continue ;;
      external/ui/*.ts | external/ui/*.tsx | external/ui/*.js | external/ui/*.jsx | \
      external/ui/*.mjs | external/ui/*.cjs | external/ui/*.css | external/ui/*.json | \
      external/ui/*.html)
        fmt_files+=("$f") ;;
    esac
  done < <(git diff --cached --name-only -z --diff-filter=ACMR 2>/dev/null)
  if [ "${#fmt_files[@]}" -gt 0 ]; then
    format_ran=1
    prettier="external/ui/node_modules/.bin/prettier"
    if [ ! -x "$prettier" ]; then
      make ui-deps >/dev/null || { status=1; log "format: make ui-deps failed"; }
    fi
    if [ -x "$prettier" ]; then
      log "format: prettier --check (${#fmt_files[@]} staged SPA file(s))"
      for f in "${fmt_files[@]}"; do
        if ! git show ":$f" | (cd external/ui && ./node_modules/.bin/prettier --check --stdin-filepath "${f#external/ui/}"); then
          status=1
          log "format: $f (staged content); format the file and stage the correction"
        fi
      done
    else
      status=1
      log "format: prettier not found in external/ui/node_modules"
    fi
  fi
fi

# --- tests (opt-in; off by default because even the express run takes minutes) ---
case "$tests" in
  off)  : ;;
  fast) log "tests: go test ./..." ; go test ./... || status=1 ;;
  full) log "tests: make test"     ; make test     || status=1 ;;
  matrix) log "tests: make test-matrix" ; make test-matrix || status=1 ;;
  *)    log "unknown FOXXYCODE_HOOK_TESTS='$tests' (want off|fast|full|matrix)" ; exit 2 ;;
esac

# --- documentation (when the commit touches it) ---
docs="${FOXXYCODE_HOOK_DOCS:-1}"
docs_ran=0
if [ "$docs" = "1" ]; then
  # grep without -q: under pipefail an early exit would fail the pipeline
  # through git's SIGPIPE and skip the check.
  if git diff --cached --name-only --diff-filter=ACMRD 2>/dev/null \
       | grep -E '^(docs/|README\.md$|README\.en\.md$|AGENTS\.md$|DESIGN\.md$|CONTRIBUTING\.md$|internal/config/config\.schema\.json$|internal/docsgen/|cmd/docsgen/)' >/dev/null; then
    docs_ran=1
    # A translation that exists but is behind its English page is a warning
    # here and an error in CI, so a commit of an English page may come before
    # its translation - a missing translation stays an error in both, and the
    # pull request may not come before its translations.
    log "docs: go run ./cmd/docsgen -skip-cli -stale-translations warn (nav, links, assets, generated pages, translations)"
    go run ./cmd/docsgen -skip-cli -stale-translations warn || { status=1; log "docs: carry the change into docs/ru/..., run 'make docs-stamp PAGES=...' (and 'make docs' for generated blocks), then re-stage"; }
  fi
fi

if [ "$status" -eq 0 ]; then
  log "PASS (lint=$lint, format=$format_ran, tests=$tests, docs=$docs_ran)"
else
  log "FAIL — fix the reported issues before committing (bypass once: git commit --no-verify)."
fi
exit "$status"
