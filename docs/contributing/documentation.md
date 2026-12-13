# Writing documentation

How the documentation under `docs/` is organised, what a change to FoxxyCode must carry into it, how screenshots get onto a page, and which checks guard all of that. The rule in one sentence: a capability a user will notice, or a change to anything a page describes, is finished when the page says so, in the same pull request.

## Layout

| Folder | What lives there | Page type |
|--------|------------------|-----------|
| `docs/getting-started/` | Install, configure, update, troubleshoot, how FoxxyCode relates to foxxy-agent | Guides, read once in order |
| `docs/surfaces/` | One page per way of talking to the agent: console, web UI, editors, Telegram | Surface pages |
| `docs/operate/` | Running it as a service, remote mode, swarm, scheduler, security | Operator guides |
| `docs/features/` | One page per capability: modes, sessions, rules, skills, subagents, hooks, MCP, background tasks, compaction, memory, export, the built-in documentation | Feature pages |
| `docs/reference/` | Complete lists: CLI, `config.yaml`, environment variables, slash commands, keyboard, tools, HTTP API, ACP | Reference pages, generated where the code is the source of truth |
| `docs/tutorials/` | Task-shaped guides, one page per tutorial | Tutorials |
| `docs/contributing/` | How FoxxyCode is built, tested, designed and documented | Contributor pages |
| `docs/plans/` | Design records, decisions as they were taken | Internal: not in the map, frozen, not rewritten to match a later rename |
| `docs/assets/` | What the pages embed: screenshots and brand files | See [the assets index](../assets/INDEX.md) |
| `docs/ru/` | The Russian translation: the same pages at the same paths, the translated map and schema descriptions | See [Translations](#translations) |

The map of all of it is [`docs/nav.yaml`](../nav.yaml): every page with its group, title and a one-line summary. [`docs/README.md`](../README.md) (the hub) is generated from it, and so are the `llms.txt` and `llms-full.txt` the website publishes. A page that is not in the map does not exist as far as readers and agents are concerned, and `make docs-check` says so. The design records of `docs/plans/` are the one exception: they are internal and stay out of the map.

A page that moves takes its address with it: there are no redirect stubs, so an old link breaks. Links that leave the repository - the binary, the schema descriptions, the bundled skill - use the public GitHub Pages copy at `https://hijera.github.io/foxxy-agent/<group>/<page>.md`.
The pages of the map ship inside the binary ([Built-in documentation](../features/built-in-docs.md)): `docs/embed.go` embeds `nav.yaml` and the Markdown of the group folders of both trees, and the web UI's reader, the console's F1 help, `foxxycode docs` and the agent's `foxxycode_docs_*` tools all read that copy. Two things follow for a writer. A new group folder under `docs/` - and its twin under `docs/ru/` - has to be added to the pattern in `docs/embed.go`, or `TestDefaultCarriesEveryPageOfTheMap` or `TestRussianLibraryCarriesEveryPageOfTheMap` in `internal/docs` fails. And a page is read outside the repository: relative links to other pages work everywhere (they become `foxxycode:<slug>#<anchor>`), images and links to files of the repository resolve to GitHub at the release tag, so an image needs a caption that stands on its own, which is what a reader offline and the console see instead of it.

## Page types

Every page starts with `# <title>` - the title from `nav.yaml`, or the longer H1 the page already uses (the translation check follows the English page) - then one lead paragraph that says what the page covers and for whom, then H2 sections. English (its translation under `docs/ru/` in Russian, see [Translations](#translations)), the voice of the existing pages, a plain hyphen with spaces where a dash would go, fenced code blocks with a language, relative links (`../features/hooks.md`, `#anchor` for a heading of the same page). No YAML frontmatter: GitHub renders it as a table.

**Feature page** (`docs/features/`): what it is and when the agent uses it; how it looks on each surface, with a screenshot of the web UI or the console next to the paragraph that explains it; how to configure it, linking the field rows of [config.yaml reference](../reference/config.md#field-reference) rather than repeating them; the tools, commands or files involved, linking the reference rows; limits and what is deliberately absent; where the tests live.

**Surface page** (`docs/surfaces/`): how to start it; the layout with a screenshot; what the surface offers (modes, models, permissions, commands, keys) and where it differs from the others; remote use; captures and tests.

**Operator guide** (`docs/operate/`): the command, the configuration keys, what happens on reload and restart, security notes, troubleshooting pointers.

**Reference page** (`docs/reference/`): a lead paragraph and tables. Generated blocks sit between `<!-- docsgen:NAME:start -->` and `<!-- docsgen:NAME:end -->` markers; the prose around them is hand-written and survives regeneration. Never edit inside the markers.

**Tutorial** (`docs/tutorials/<name>.md`): one task from the goal to a working result. The page states the goal and the environment it assumes, numbers the steps with the exact commands and YAML to copy, ends with a check that proves the result, and lists what tends to go wrong; it links to the feature pages for the reasons and the reference for the details.

## What a change must carry

- **A new capability** gets a page under `features/`, `surfaces/` or `operate/` (or a section of the page that owns the area), an entry in `nav.yaml`, a row in the reference that lists things of its kind (`tools.md` for a tool, `slash-commands.md` for a command, `environment-variables.md` for a variable, `keyboard.md` for a key, the generated `config.md` for a key through the schema description), and a line in the README "What it does" list when it is something a newcomer chooses FoxxyCode for.
- **A changed behaviour** updates the page that describes it. Find it with `git grep -n '<key or command>' docs/`; the old text keeps teaching itself to the next reader, human or agent, until it is gone.
- **A web UI or console feature** is shown, not only described: a screenshot embedded next to the explaining paragraph, following the capture recipes below. A change that alters what a screenshot shows re-captures it.
- **A removed feature** takes its page, its `nav.yaml` entry and its assets with it; no redirect stub remains.
- **A renamed key, command or flag** is swept through the whole tree, docs included, as step 9 of the paired workflow rule ([Cursor](../../.cursor/rules/workflow.mdc), [Claude Code](../../.claude/rules/workflow.md)) describes.

The paired workflow rule carries the same contract as step 10. Cursor and Claude Code read their native representations; the Codex, OpenCode, ZCode and Kimi Code project adapters attach the Cursor representation and are verified by `make test-agent-rules`.

## Translations

The documentation is translated into Russian. `docs/ru/<group>/<page>.md` is the translation of `docs/<group>/<page>.md`, under the same name and path, and `docs/ru/README.md` translates the hub. `docs/ru/nav.yaml` holds the translated title and summary of every group and page, and `docs/ru/config-descriptions.yaml` the translated descriptions of the configuration schema that the Russian field tables print; each entry of both keeps the English text it translates under `en:`. The design records, the assets and the pages the map keeps at the root of the repository are not translated: a Russian page embeds the same screenshots. Every surface shows the language it knows the reader uses ([Built-in documentation](../features/built-in-docs.md#languages)), so a translation that lags behind its English page is a bug somebody reads.

A change to an English page carries the same change into its translation, in the same pull request:

- the translation keeps the headings of its source, the same number in the same order at the same levels, because one address names a section in both languages through its position;
- code blocks, inline code, commands, keys, paths and program output stay as they are, and a control of the web UI is named by its label in the Russian dictionary (`external/ui/src/ui/i18n/messages/ru.ts`);
- links are copied as the English page writes them: `make docs` makes them right for the translation's folder, adding the extra `../` of an asset or a repository file and turning the anchor of an English heading into the anchor of the translated one;
- once the translation says what the English page says, `make docs-stamp PAGES="docs/ru/<group>/<page>.md"` records the digest of the English page in the translation's last line, `<!-- docsgen:source sha256=... -->`. The stamp refuses a translation that did not change since `HEAD`; `UNCHANGED=1` accepts one when the English change needs no translation, a fixed typo for instance.

A new page brings its translation and its entry in `docs/ru/nav.yaml`; a new or changed schema description brings its entry in `docs/ru/config-descriptions.yaml`. `make docs-check` fails on a missing translation, a file in `docs/ru/` that translates nothing, a translated title, summary or description behind its English text, headings that differ from the source, a stamp behind the English page (with the command that shows what changed in it since), and Russian typography the rules forbid: an em or en dash, guillemets, curly quotes, a horizontal rule, a word the Russian wording rule bans. The pre-commit hook reports a translation behind its English page as a warning and CI as an error, so a commit of an English page may come before its translation and the pull request may not.

The writing rules for both languages, the glossary of Russian terms and the commands are in the paired documentation translation rule ([Cursor](../../.cursor/rules/docs-translation.mdc), [Claude Code](../../.claude/rules/docs-translation.md)).

## Screenshots

Capture the real surface, never a mockup and never a re-used older image that no longer matches.

- **Web UI**: `make build TAGS="http ui scheduler memory cli browser gateway swarm metrics"`, `foxxycode http` (or `foxxycode serve`) on a disposable `FOXXYCODE_HOME` at a presentable path, a headless Chrome driven by chromedp or Playwright at 1280x800 in the Dark theme as the default, browser locale `en-US`, 390 wide when the page discusses the narrow layout, Light when the page discusses themes. Hash navigation does not reload the bundle, so reload after switching routes. Never capture the provider detail pane: it renders `api_key` values in full. The `examples/` harnesses and `.cursor/rules/ui-verification.mdc` describe the stand.
- **Console**: the pty capture scripts under `examples/cli/` drive `foxxycode cli` in a pseudo-terminal, emulate the screen with **pyte** and render the cell grid to PNG through headless Chromium, standing their own HTTP endpoint so they need neither a provider nor a key (`examples/cli/capture_usage.py` for the usage footer, `examples/cli/capture_subagent.py` for a delegated run with a loaded skill). They need a Unix pty: on Windows, run them in WSL.
- **Naming and placement**: `docs/assets/<page-or-feature>/<state>-<theme>-<width>.png` when a page needs more than a couple of images, otherwise `docs/assets/<feature>-<state>-<theme>-<width>.png` at the top level. Kebab-case, no issue or pull request numbers, under 1 MB.
- **On the page**: an image line followed by a one-line caption in italics, placed next to the paragraph that explains what the image shows. One image per view and state; a table with two images side by side when the page compares them.

  ```markdown
  ![The Tasks panel with a subagent run in progress](../assets/subagents/tasks-panel-agent-running-dark.png)

  *The Tasks panel with a subagent run in progress*
  ```

Screenshots taken as evidence for a pull request (before and after pairs, every theme, every width) belong to the pull request: push them to the orphan `screenshots` branch and link the raw file, or drag them into the description on GitHub. They never go under `docs/assets/`.

## The website

GitHub Pages publishes this `docs/` tree as it is, with [the website](website.md) laid over it, so a page's address never changes because of the site and `updatePlugins.xml` and `config.schema.json` stay where IDEs and configs look for them. Screenshots for the website live in `site/public/screenshots/`, never under `docs/assets/`, and the site may not add a path that `docs/` already has.

GitHub renders an inline player only for a file uploaded as a GitHub attachment: a file committed to the repository stays a link on its file page, and a `<video>` tag is dropped by the sanitizer. So a page carries two things: the attachment URL (`https://github.com/user-attachments/assets/<uuid>`) on a line of its own, which GitHub turns into the player, and under it an italic caption with a link to the copy in `docs/assets/video/`, which is what the assets check counts and what the documentation site will embed. To get the URL, drag the file into the comment box of any issue or pull request of this repository, wait for the upload to finish, copy the URL it inserts, and post the comment: an attachment stays private until the comment it was uploaded for is public, so an unposted upload plays for its uploader and for nobody else. The attachment may be a narrated cut of the same take (a voiceover and a music bed); the copy in `docs/assets/video/` stays silent and is what the size limit applies to.

## Assets index

[`docs/assets/INDEX.md`](../assets/INDEX.md) states what belongs in the folder, the capture recipes and the brand files, and carries a generated inventory: every asset with its size and the files that reference it. `make docs-check` fails on an asset nothing references, so a file is either used by a page, the README, `DESIGN.md`, the `Dockerfile` or a capture script, or it is deleted.

## Generated pages

`internal/docsgen` (run through `cmd/docsgen`) generates, from `nav.yaml`, the embedded config schema and the `--help` screens of a full-tag binary:

| File | Block | Source |
|------|-------|--------|
| `docs/README.md` | `docsgen:nav` | `nav.yaml`: groups, pages, summaries |
| `llms.txt`, `llms-full.txt`, `docs/ru/llms.txt`, `docs/ru/llms-full.txt` (published by the website, **not** kept in this repository) | whole file | `nav.yaml` and the pages themselves of each tree; `docs/plans/` is outside the map, so none of the four files carries a design record |
| `docs/reference/config.md` | `docsgen:config` | `internal/config/config.schema.json` descriptions and the loader's defaults (`config.DocDefaults`) |
| `docs/reference/cli.md` | `docsgen:cli` | `foxxycode --help` and the `--help` of every command with a flag set |
| `docs/assets/INDEX.md` | `docsgen:assets` | the files under `docs/assets` and their references |
| `docs/ru/README.md`, `docs/ru/reference/config.md`, `docs/ru/reference/cli.md` | the same blocks | `docs/ru/nav.yaml`, the schema with `docs/ru/config-descriptions.yaml`, the same `--help` screens |
| the links of every page under `docs/ru/` | targets only | the English page's links made right for the translation's folder |

```bash
make docs            # regenerate everything (builds the full-tag binary first, which needs Node for the ui tag)
make docs-fast       # everything but the CLI reference, no binary and no Node needed
make docs-check      # regenerate into memory and fail on drift, missing pages, broken links, unused assets
make docs-stamp PAGES="docs/ru/features/mcp.md"  # record that a translation follows its English page
```

`make docs-check` runs in CI as the job **Documentation** and in the pre-commit hook for commits that touch `docs/`, the README, `AGENTS.md`, `DESIGN.md`, `CONTRIBUTING.md` or the config schema (there without the CLI build: `go run ./cmd/docsgen -skip-cli -stale-translations warn`). The link check resolves every relative link and image and every `#anchor` against the headings of the target page (and explicit `<a id>` anchors), GitHub style; fenced code blocks are ignored.

`llms.txt` and `llms-full.txt` are **not kept in this repository**: a concatenation of every page conflicted in every branch that touched one. The website build renders them (`go run ./cmd/docsgen -publish -skip-cli`, run by `make site` / `make site-check` and by the **Website** workflow) into the checkout it publishes, where they are served at **`https://hijera.github.io/foxxy-agent/llms.txt`** and **`https://hijera.github.io/foxxy-agent/llms-full.txt`**; `.gitignore` covers the paths, so a local copy never reaches a commit.

The walk over `docs/` asks git what it excludes and skips it, so a folder `.gitignore` keeps out of the repository is neither a page missing from the map nor a source of broken links - local scratch under `docs/` costs nothing. Only untracked files count, so a tracked page an exclude rule happens to match stays a page, and `docs/plans/` keeps leaving the map through its own rule rather than this one. Without git, or outside a repository, nothing is filtered and the whole tree is walked as before.

Every read normalises CRLF to LF, so a Windows checkout under `core.autocrlf` checks the same as the Linux runner. The CLI reference is the one block that depends on the machine: it follows the `--help` screens of a full-tag binary, and although the generator replaces the binary path and the temporary home it ran with, regenerate it on Linux or in WSL (`make docs`) and use `make docs-fast` on Windows.

## Design records

`docs/plans/` holds the plans and decisions behind the larger features as they were written, dates and all. They are read for the why, not for the how, and are not rewritten when the code moves on: a rename elsewhere leaves them alone, and only a link target is repaired when a page moves. A new plan is a new file named after the feature; when a plan carries a date, the date is the day the decision was taken.

They are internal, and the one part of `docs/` outside `nav.yaml`: the hub does not offer them, and neither `llms.txt` nor `llms-full.txt` carries them. A page that points at a record links it directly (`../plans/hooks.md`), and those links are checked like any other.

## The web UI design contract

[`DESIGN.md`](../../DESIGN.md) at the repository root is the visual and behavioural contract of the embedded SPA: tokens, layout, component behaviour, localisation, the dev workflow. A change to `external/ui/src/` that alters what a component looks like or does updates `DESIGN.md` in the same change, and the surface page [Web UI](../surfaces/web-ui.md) when the user sees the difference. The brand files (logos, favicons, the social preview) are described in the assets index.
