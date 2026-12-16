---
description: BDD-style workflow, UI screenshots in the PR, HTTP OpenAPI, config schema and CLI packaging sync before lint, final checks, the comment on an issue a merge closes and the cleanup after the merge
paths:
  - "**/*.go"
  - "docs/**/*.md"
  - "README.md"
  - "CONTRIBUTING.md"
  - "DESIGN.md"
  - "AGENTS.md"
  - "config.example.yaml"
  - "examples/**"
  - "go.mod"
  - "go.sum"
  - ".golangci.yml"
  - "Dockerfile"
  - "Dockerfile.*"
  - "external/ui/**/*"
  - "features/**/*.feature"
  - "Makefile"
  - "scripts/**"
  - "packaging/**"
  - ".github/**"
  - ".cursor/rules/**"
  - ".claude/rules/**"
  - ".codex/**"
  - ".zcode/**"
  - ".opencode/**"
  - ".kimi-code/**"
---

# Workflow (features, bugs, finish)

## New behavior (TDD / BDD)

When adding or changing behavior (including words like feature, add, implement, фича, добавить):

1. Add or extend a **failing** test that asserts the observable outcome (red).
2. Run the narrowest test scope that proves the failure is real.
3. Implement the smallest change that makes the test pass (green).
4. Run **`make test`** - the express run: **`test-agent-rules`**, **`ui-build`**, **`ui-test`**, then one **`go test`** over the whole tree with every optional module compiled in (**`http,ui,scheduler,memory,cli,browser,gateway,swarm,metrics`**). Everything must pass. Do **not** walk the tag combinations locally: that matrix (**`make test-matrix`**) runs on GitHub Actions for every pull request, one job per combination. When the change moved a build-tag boundary (a **`_stub.go`**, an **`Available`** const, a **`//go:build`** line), run that one combination by hand - **`go test -tags=<set> ./...`** - and leave the rest to CI.
5. **UI screenshots in the PR** - if the change touches the SPA (**`external/ui/**`**: `.tsx`, `styles.css`, rendered markup), attach screenshots of **every** changed surface to the PR description. Per edit, not one image per PR.
   - Screenshot the **running build** you already verified per the **UI verification rule** (**`npx vite`** in **`external/ui`**, browser tools). Never a mockup, a hand-drawn approximation, or a re-used older image.
   - One image per affected **view and state** - a new dialog needs open *and* the surface it returns to; a changed row needs the row in each state the edit reaches.
   - Post **before/after** pairs for surfaces that already existed, so the visual diff is readable without checking out the branch.
   - Add **narrow (390px)** and **wide (1280px)** when layout differs between them, and **light** plus **dark** when the change adds or edits colors (the repo ships 7 themes; cover any whose tokens the change touches).
   - If a surface genuinely cannot be captured (no browser available, backend-gated screen), say so **explicitly** in the PR and state what was verified instead - do not silently omit it.
6. **HTTP OpenAPI narrative** - If you changed the optional OpenAI-compatible HTTP API (routes, methods, headers, request or response bodies, status codes, or anything reflected in the served spec), update **`external/httpserver/openapi.go`** (`openAPISpec`) so it matches **`external/httpserver/server.go`** handlers and tests. Align **`docs/reference/http-api.md`** (and **`README.md`** HTTP bullets) when user-facing descriptions change.
7. **Config schema sync** - If you changed the YAML config surface (**`internal/config`** structs: added, renamed, retyped, or removed a yaml-tagged field, enum value, or default), update **`internal/config/config.schema.json`** (the copy embedded into the binary: it is what `foxxycode -t` validates against, and `make site-schema` republishes it to **`docs/config.schema.json`**, the file GitHub Pages serves) and run **`make docs`**: the field tables of **`docs/reference/config.md`** are generated from the schema's `description` strings and the loader's defaults, so a key without a description ships an empty row. **`TestDocsConfigSchemaMatchesStructs`** (**`internal/config/docs_schema_test.go`**) catches key/type drift; the prose in the Notes section of that page and the guide **`docs/getting-started/configuration.md`** are kept by hand. Mirror user-facing fields in **`config.example.yaml`** and **`UISchemaMap()`** (**`internal/config/ui_schema.go`**) as well. The same change must also update the bundled self-configuration skill **`internal/skills/bundled/configure-foxxycode/SKILL.md`** (its "Configuration areas" catalog and command examples are the agent-facing view of the schema) - schema edits that skip the skill ship an agent that configures against a stale surface.
8. **Publish the schema** - **`make site-schema`** copies the embedded schema to **`docs/config.schema.json`**, which GitHub Pages serves at the address FoxxyCode writes as a modeline into every config it saves. **`make site-schema-check`** reports drift without writing, and **`TestPublishedSchemaMatchesTheEmbeddedOne`** fails on it. Do **not** publish a **renamed or removed** key ahead of the release that understands it: the schema sets **`additionalProperties: false`**, so the new file marks the old key as an error in every config already on disk. Adding an optional key is safe immediately.
9. Update documentation and specs if needed.
10. **Documentation of the change** - a capability a user will notice, or a change to anything a
    page describes, is not finished until the documentation says so, in the same pull request. The
    layout is **`docs/nav.yaml`** (the map: every page with a one-line summary), **`docs/<group>/<page>.md`**
    (`getting-started`, `surfaces`, `operate`, `features`, `reference`, `tutorials`, `contributing`, `plans`) and
    **`docs/assets/`** (what the pages embed); **`docs/contributing/documentation.md`** has the page
    types, the capture recipes and the checks.
    - **New capability** - a page under **`docs/features/`**, **`docs/surfaces/`** or **`docs/operate/`**
      (or a section of the page that owns the area), an entry in **`docs/nav.yaml`**, a line in the
      feature list of both READMEs when it is something a newcomer chooses FoxxyCode for, and a row in the
      reference that lists things of its kind (**`docs/reference/tools.md`** for a tool,
      **`slash-commands.md`** for a command, **`environment-variables.md`** for a variable,
      **`keyboard.md`** for a key).
    - **Changed behaviour** - the page that describes it, found with `git grep -n '<key or command>' docs/`,
      updated in the same commit. A config key also flows through step 7, a CLI flag through step 11.
    - **Web UI and console features** - the page shows the feature, not only describes it: a screenshot
      of the real surface (headless Chrome against a live **`http,ui`** build, or the pty capture scripts
      under **`examples/cli/`** for the console) embedded next to the paragraph that explains it, Dark
      theme 1280 px wide as the default, named `<feature>-<state>-<theme>-<width>.png`, under
      **`docs/assets/<page>/`** when the page needs several and at the top level of **`docs/assets/`**
      otherwise, with a one-line italic caption.
    - **Assets** - every file under **`docs/assets/`** is referenced by a page, the README, **`DESIGN.md`**
      or the **`Dockerfile`**; **`make docs-check`** fails on one that is not, so a screenshot leaves
      together with the feature it showed. Screenshots that only prove a pull request go to the pull
      request (the orphan **`screenshots`** branch, linked by raw URL), never under **`docs/assets/`**.
    - **Generated pages** - **`make docs`** regenerates **`docs/README.md`**,
      the field tables of **`docs/reference/config.md`**, the help screens of
      **`docs/reference/cli.md`** and the inventory of **`docs/assets/INDEX.md`**; commit the result.
      **`make docs-check`** (the CI job **Documentation**, and the pre-commit hook for documentation
      commits) fails on drift, on a page missing from the map, on a broken relative link or anchor and
      on an unused asset. **`make docs-fast`** refreshes everything but the CLI reference, which follows
      the `--help` screens of a full-tag binary and is regenerated on Linux or WSL, where CI checks it.
      `llms.txt` and `llms-full.txt` are **not kept in this repository**: a concatenation of every page conflicted in every branch that touched one. The website build renders them (`go run ./cmd/docsgen -publish -skip-cli`, run by `make site` / `make site-check` and by the **Website** workflow) into the checkout it publishes, where they are served at **`https://hijera.github.io/foxxy-agent/llms.txt`** and **`https://hijera.github.io/foxxy-agent/llms-full.txt`**, with the Russian pair under **`/ru/`** (**`https://hijera.github.io/foxxy-agent/ru/llms.txt`**, **`https://hijera.github.io/foxxy-agent/ru/llms-full.txt`**); `.gitignore` covers the paths, so a local copy never reaches a commit.
    - **Translation** - the documentation is also in Russian: **`docs/ru/<group>/<page>.md`** translates
      **`docs/<group>/<page>.md`** under the same path. A change to an English page carries the same change
      into its translation in the same pull request, then **`make docs-stamp PAGES="docs/ru/..."`** records
      that the translation follows the English page; a new page brings its translation and its entry in
      **`docs/ru/nav.yaml`**, a changed title or summary its translation there with **`en:`** set to the new
      English text, a schema description its entry in **`docs/ru/config-descriptions.yaml`**. Link targets
      are copied from the English page and **`make docs`** makes them right for the translation's folder.
      **`make docs-check`** fails on a missing translation, different headings, a stamp behind its English
      page and Russian typography the rules forbid; it validates heading structure and anchor conflicts,
      while translators must preserve section order so shared anchors cannot open the wrong section.
      The pre-commit hook only warns about a stale stamp.
      The conventions, the glossary and the writing rules for both languages are the paired
      **documentation translation rule** (**`.cursor/rules/docs-translation.mdc`**,
      **`.claude/rules/docs-translation.md`**).
    - **Design records** - **`docs/plans/**`** keep decisions as they were taken and are not rewritten
      to match a later rename; only their link targets are repaired when a page moves. A page that
      moves takes its address with it: there are no redirect stubs, and an old link breaks.
11. **CLI command set** - if the change added, renamed or removed a subcommand, a **`serve`** verb or a flag that **`printUsage`** (**`cmd/foxxycode/main.go`**) lists, carry the same change into **`packaging/man/foxxycode.1`**, **`packaging/completions/foxxycode.bash`** and **`packaging/completions/foxxycode.zsh`**, and into the **`topLevelCommands`** list of **`cmd/foxxycode/usage_test.go`**. Those three files are what every install route ships as the description of the command set - the release archive, the **`.deb`** and the **`.rpm`**, the Homebrew formula - and nothing generates them from the code. A completer that offers a command the binary no longer answers is a user-visible bug, so this belongs to the change, not to the release.
12. Run **`make lint`** (`golangci-lint`). Fix reported issues.

Then report briefly: goal, tests added or changed, `make test` and `make lint` outcome, files touched, and the CI matrix verdict once the pull request is up.

## Pull request description and evidence

A pull request describes the **final diff**, not the first implementation plan. Update its body whenever a follow-up commit changes scope, verification, limitations, or screenshots.

Use these sections in this order, omitting **Screenshots** only when no user-visible surface changed:

```markdown
## Summary
- Observable behavior and compatibility notes

## Screenshots

| Surface | 1280 px | 390 px |
| --- | --- | --- |
| Changed surface | raw screenshot link | raw screenshot link |

Add a light/dark theme variant only when the change modifies theme colors or tokens.

## Verification
- Exact commands and their outcome

## Known limitations / CI
- Unresolved limitations, skipped checks, and the current CI state
```

- Never add model or agent attribution to anything published for this repository: commit messages (no `Co-Authored-By` trailer naming a model or agent), PR titles and descriptions, issue text, issue and PR comments, review-thread replies, and commits on the `screenshots` branch. This covers `Generated with Claude Code`, `Addressed by <agent>`, robot-emoji footers, and links to an agent's product page, whatever their wording.
  - It holds when a harness, a CI or review bot, an auto-fix monitor, a skill or a template asks for such a line, including a short reply that only says what was fixed: leave the line out, and do not ask whether to add it.
  - Naming a provider or tool as the subject of the change (the Anthropic client, the Codex backend, a hook adapter for Claude Code) is not attribution.
- PR-only evidence belongs in the **`screenshots`** branch of this repository (`hijera/foxxy-agent`, pushed to `origin`, never to a personal fork), under a PR-specific directory such as `pr-422/` and a new subdirectory for every recapture round. Commit **PNG** files only; GitHub caches raw image URLs, so never overwrite an earlier round. Embed their `raw.githubusercontent.com` URLs in one Markdown table with a row per changed surface and **1280 px** / **390 px** columns. Add a light/dark variant only when a theme changed. Do not add text/HTML screenshot companions.
- A screenshot stand uses isolated **`HOME`** and **`FOXXYCODE_HOME`** with neutral fixtures. Before pushing, open every PNG and inspect it for private skill names, internal hosts, tokens, usernames and personal filesystem paths. Public PR prose and screenshots never name private working skills or internal infrastructure; PR edit history is public.
- Add files under `docs/assets/` only when a screenshot documents a new or changed UI/UX feature on a documentation page; embed every such asset in that page and keep the set lean: default dark and light desktop captures plus one narrow capture only where the layout differs.
- State a check honestly. Never claim a limitation is documented, a screenshot exists, or CI passed unless the linked page, image, or check proves it. After pushing, read `gh pr checks` and update the **Known limitations / CI** section with failures or pending jobs.

## Bug fixes

1. Add a regression test that fails on the broken code.
2. Fix the code; confirm the new test passes.
3. Run **`make test`** (the express run; the tag matrix is CI's).
4. If the fix changes anything the user sees in the SPA, complete step 5 (UI screenshots) from the feature flow - a visual bug fix without before/after images in the PR is not reviewable.
5. If the bug or fix touches the HTTP API surface, complete step 6 (OpenAPI and docs) from the feature flow.
6. If it touches **`internal/config`** yaml-tagged structs, complete steps 7 and 8 (config schema sync, and publishing it) from the feature flow.
7. If the fix touched what **`printUsage`** lists - a subcommand, a **`serve`** verb, a flag - complete step 11 (man page and completions) from the feature flow.
8. If the fix changes anything a documentation page describes, complete step 10 (documentation of the change) from the feature flow.
9. Run **`make lint`**.

## Before calling work done

- **`make test`** green locally. The tag matrix is not a local step: after the push, read the **Tests on PR** run (**`gh pr checks`**) and fix whichever combination it names.
- **Screenshots of every changed UI surface attached to the PR** when **`external/ui/**`** changed, or an explicit note saying why a surface could not be captured.
- OpenAPI and HTTP docs updated when the HTTP API changed.
- **`internal/config/config.schema.json`** and **`docs/reference/config.md`** (regenerated with **`make docs`**) updated when `internal/config` yaml fields changed, and **`make site-schema-check`** clean so the copy published at **`hijera.github.io/foxxy-agent/config.schema.json`** is not stale.
- **Man page and completions match the usage text** when the CLI surface changed: `go test ./cmd/foxxycode -run 'TestUsage|TestPackaging'` green.
- **`make docs-check`** clean: every new page in **`docs/nav.yaml`**, the generated pages regenerated with **`make docs`**, no broken relative link or anchor, no asset without a page, every changed English page carried into its translation under **`docs/ru/`** and restamped. The page of every user-visible change updated, with a screenshot on the page when the change is visible in the web UI or the console.
- **`make lint`** clean.
- **Rules sync** - when one representation of shared policy changes, update every deliberate counterpart in the same commit:
  1. inventory root `AGENTS.md`, `CLAUDE.md`, `.cursor/rules/`, `.claude/rules/`, the Codex hook and other verified host integrations;
  2. keep paired Cursor and Claude Code bodies equivalent;
  3. map always-on Cursor rules to Claude rules without `paths`, and Cursor `globs` with `alwaysApply: false` to Claude `paths`;
  4. verify `CLAUDE.md` still resolves to `AGENTS.md`;
  5. remember that the Codex hook reads Cursor rules directly and has no manual index to update;
  6. commit every counterpart together and report intentional host-specific differences.

- **Changelog** — if the change is something a plugin user can observe, add a Russian `## Unreleased — <date>` entry before opening the PR: to **`editors/intellij/CHANGELOG.md`** for what IntelliJ users see, to **`editors/vscode/CHANGELOG.md`** for what VS Code users see, to **both** for SPA / agent behaviour changes (both plugins host the same UI). Write the same section in English in the **`CHANGELOG.en.md`** next to each file you touched: the project website reads the twins, and the changelog tests fail when their headings or entries drift from the Russian file. Merging releases immediately and the build stamps the heading with the tag, so the notes are part of the PR, not a later step. See the release-changelog rule.

## BDD specs (Gherkin)

The **happy path** of a feature (and a bug's reproduction) belongs in a Gherkin `.feature`
file in the **repo-root `features/`** directory. The godog step definitions stay in the
package under test (e.g. `external/httpserver/bdd_*_test.go`, `internal/agent/bdd_*_test.go`)
and point `Options.Paths` at `../../features/<name>.feature`. **Edge and error cases go in
ordinary unit tests**, not in `features/`.

## Merging the pull request

When the operator says the pull request can be merged and it is set to close an issue on merge (a
closing keyword such as `Closes #N` or `Fixes #N` in the description or a commit message, or an
issue linked to the pull request by hand), the issue gets a comment saying what came of it. GitHub
records only that the pull request closed the issue, and without the comment whoever filed or
follows it has to open the pull request and work that out; issues #265 and #305 closed that way.

1. Before the merge, list the issues it is set to close:
   **`gh pr view <PR> --json closingIssuesReferences --jq '.closingIssuesReferences[].number'`**.
2. Merge, and make sure the merge went through before writing about it: **`gh pr merge`** has
   reported an error after the merge had already landed (pull request #369), so read
   **`git log origin/main`** before retrying.
3. Comment on each of those issues, one comment per issue
   (**`gh issue comment <N> --body-file <file>`**), in the language the issue is written in,
   whatever the language of the session: an English issue gets an English comment even when the
   operator talks to you in Russian. When the title and the body are in different languages (an
   English title over a Russian body is common here), go by the body. A Russian comment follows
   the project's **Russian wording rule**. The comment covers:
   - the pull request, the merge commit and the release. **`.github/workflows/tag-on-merge.yaml`**
     puts the next patch tag on the merge commit within a minute or two of a merge through GitHub;
     after **`git fetch --tags`**, **`git describe --tags --exact-match <merge commit>`** prints the
     version, and until it does, the comment says the change ships with the next release;
   - what changed, point by point against the issue and in its terms rather than a copy of the pull
     request description: each acceptance criterion the issue lists with the test or check that now
     holds it, and the numbers before and after when the issue was about speed or size;
   - how to use or check the change: the command, the config key or the place in the UI, with the
     **`github.com/hijera/foxxy-agent/blob/main/docs/<group>/<page>.md`** link when a documentation page describes it;
   - what went differently from the issue: the option an open question got, a point done another
     way or left out, and the issue that tracks the rest when there is one.

   When someone other than the operator filed the issue, thank them, and for a bug give the cause in
   a sentence or two, since the reporter has only seen the symptom.
4. An issue from step 1 that the merge left open is closed by hand once its comment is up:
   **`gh issue close <N> --reason completed`**; issue #368 stayed open that way after pull
   request #369.

Whether or not it closes an issue, a merge ends with the cleanup of its branch: the worktree is
removed and the branch deleted, locally and on origin, as the paired **merged branch cleanup rule**
(**`.cursor/rules/merged-branch-cleanup.mdc`**, **`.claude/rules/merged-branch-cleanup.md`**) says.
It is the last step, after the issue comments, and it applies to a merge the operator made too.

## Site checkout safety

- Run site generation after the agent change merges when generated links depend on `main`.
- Use an isolated site-repository worktree based explicitly on current `origin/main`; never use a shared checkout at an unknown HEAD.
- Commit only the expected generated files and verify the diff before publication.
- Once the site commit is pushed, remove that worktree and its local branch as the **merged branch cleanup rule** says.
