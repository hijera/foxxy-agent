# GitHub release setup

How to publish FoxxyCode builds to `github.com/hijera/foxxy-agent`. Each new Windows x64 release includes separate CLI and desktop ZIPs and a single MSI that installs both.

> The fork has published releases. List their actual tags and assets with `gh release list -R hijera/foxxy-agent` and `gh release view <tag> -R hijera/foxxy-agent`. Always name the repository: without `-R`, `gh` may resolve to upstream `coddy-project/coddy-agent` instead.

## 1. Release pipeline

```
merge PR into main
      |
      v
Tag release on merge (.github/workflows/tag-on-merge.yaml)
  * reads the latest SemVer tag on origin and bumps the patch (X.Y.Z+1),
    but never goes below the MIN_VERSION line floor (currently 0.3.0)
  * pushes the new tag
  * invokes child builds through workflow_call:
      |- Release binaries   -> CLI binaries + desktop ZIP + MSI + SHA256SUMS -> GitHub Release
      |- Docker build&push  -> image in ghcr.io/hijera/foxxy-agent
      |- IntelliJ plugin    -> plugin zip -> GitHub Release
      |                      + same zip -> OpenIDE when OPENIDE_PUBLISH_TOKEN is set
      |                      + updatePlugins.xml -> docs/ on main and a release asset (section 5)
      |- VS Code extension  -> universal .vsix -> GitHub Release
      |- Release notes      -> "What's Changed" in the release description - after Release binaries,
      |                       IntelliJ plugin and VS Code extension, even if one fails
      `- Website            -> GitHub Pages: website + all of docs/ from main (including
                               updatePlugins.xml) - after the same builds, even if one fails
```

The release description is written by a **separate job** (`.github/workflows/release-notes.yaml`), which runs last rather than inside the builds. Three builds attach assets to the same release concurrently: `softprops/action-gh-release` creates a draft in each and keeps the earliest. Notes generated inside one build were lost when another build's draft won, which left 0.2.87 and 0.2.91 empty. For the first few minutes after a merge, the release can therefore have assets but no description; this is normal. The job does not replace a description that is already populated.

`Release binaries`, `Docker build and push`, `IntelliJ plugin` and `VS Code extension` also independently listen for a **manually pushed tag** `X.Y.Z` (`on: push: tags`) and `workflow_dispatch`. `Release notes` and `Website` remain separate dispatches for this path.

## 2. One-time repository setup

1. **Workflow token permissions.** No repository-wide read/write setting is required: each release job declares the write scopes it needs - `contents: write` where tags or assets are written, `packages: write` for the Docker image, and `pages: write` for Pages publication.

2. **Actions are enabled** - already done (check with `gh api repos/hijera/foxxy-agent/actions/permissions`).

   **GitHub Pages** is published by the **Website** workflow (`.github/workflows/site.yaml`), with **GitHub Actions** as its source (check with `gh api repos/hijera/foxxy-agent/pages --jq .build_type`, which returns `workflow`). The artifact is the entire `docs/` directory from `main`, with the website built from `site/` laid over it. All existing addresses therefore remain live: `updatePlugins.xml` for IntelliJ (section 5), `config.schema.json`, and the documentation pages. See [website.md](website.md) for details.

   **One-time migration from branch publishing to Actions** (after merging the PR containing `site.yaml`):
   1. wait for the `Website` job in the `Tag release on merge` run: while the source is a branch, it builds and uploads the artifact but skips deployment with a notice;
   2. select **Settings -> Pages -> Build and deployment -> Source -> GitHub Actions**;
   3. immediately run **Actions -> Website -> Run workflow** on `main` and verify `curl -fsSI https://hijera.github.io/foxxy-agent/updatePlugins.xml`.

   **Rollback**: restore **Source -> Deploy from a branch -> `main` / `/docs`**. The `docs/` directory on `main` has not changed, so the rollback is immediate and lossless.

3. **Version line.** Auto-bump increments only the patch number, so `0.2.95` does not become `0.3.0` by itself. The line is set by `MIN_VERSION` in the "Get latest SemVer tag and bump patch" step of `tag-on-merge.yaml`: while "latest tag + 1" is below the floor, the release gets the floor itself (`0.2.95` -> `0.3.0`), followed by `0.3.1`, `0.3.2`, and so on. To start the next line from the [roadmap](../../ROADMAP.md), raise `MIN_VERSION` (and `releaseLineFloor` in `internal/update/tag_on_merge_workflow_test.go`) in an ordinary PR; merging it releases `0.4.0`. Do not push a tag manually for this: release notes and the Pages publication remain separate dispatches on that path. Fork numbering is independent of upstream's numbering.

4. **OpenIDE (optional).** Generate a publishing token for `dev.foxxycode.intellij` in [OpenIDE](https://plugins.openide.ru). In the GitHub repository, open **Settings → Secrets and variables → Actions → New repository secret** and save the token as `OPENIDE_PUBLISH_TOKEN`.

   For each new `X.Y.Z` tag, **IntelliJ plugin** sends the same cross-platform ZIP attached to GitHub Releases to OpenIDE. The workflow sets the token in the environment of the final **Publish plugin to OpenIDE** step only. Gradle can read it while configuring the project and uploads the existing ZIP without rebuilding it.

   Before building a new release, **Verify release commit** compares the checked-out commit with the commit that triggered the workflow. If the tag moved before checkout, the IntelliJ job stops before running Gradle. An explicit `release_tag` rebuild from `main` skips this check and the OpenIDE upload.

   Without the secret, the upload step logs a notice and exits successfully. A failed upload leaves the GitHub assets and the update manifest in place. Moving an existing tag does not trigger a new OpenIDE upload. Before retrying a failed job, check whether OpenIDE already received the version.

## 3. Three ways to publish a release

### A. Through a PR (the normal path)

```bash
git switch -c my-change
# ...edits and commits...
git push -u origin my-change
```

Open a PR into `main` on GitHub and select **Merge**. The resulting push to `main` starts `Tag release on merge`. The workflow checks that GitHub records the pushed commit as a PR merge, then tags that commit and publishes the artifacts. A direct push without a matching merged PR skips the release.

> A direct `git push` to `main` does **not** create a release: it must be a PR merge or method B/C.

### B. A manual tag (the fastest way to publish immediately)

The commit must already be on `origin/main` (the "tag must be on main" gate). Fetch the remote tags and choose an unused version rather than reusing an existing tag:

```bash
git fetch origin main --tags
git ls-remote --tags --sort=-version:refname --refs origin "0.*" | head -20  # inspect real fork versions and choose an unused one
version=X.Y.Z                                     # replace with that unused version
git tag "$version" origin/main                    # tag the intended commit explicitly
git push origin "$version"                       # push only the tag, not main
```

This starts all four tag-triggered builds: `Release binaries`, `Docker build and push`, `IntelliJ plugin` and `VS Code extension`. Wait for the release to exist, for **Release binaries** and the other applicable asset builds to finish, and for the IntelliJ job to commit `docs/updatePlugins.xml` to `main`, then run **Actions -> Release notes -> Run workflow** with the tag and **Actions -> Website -> Run workflow**; an earlier Website dispatch can publish the previous download data and plugin manifest.

### C. Manually from the UI (`workflow_dispatch`)

GitHub -> **Actions -> Tag release on merge -> Run workflow**, selecting the **`main`** ref:
- empty input bumps the tag at the current `HEAD` of `main` and creates a release;
- `release_tag = X.Y.Z` rebuilds an existing tag without bumping.

You can also run **Release binaries** separately with its `tag` field.

To add a missing description (a manual tag from method B, or a rebuilt release), run **Actions -> Release notes -> Run workflow** with the `tag` field. It does not overwrite an existing description.

## 4. Resulting artifacts

A GitHub Release at `hijera/foxxy-agent/releases` contains:

| Asset | Contents |
|---|---|
| `foxxycode_<ver>_linux_amd64.tar.gz` / `_linux_arm64.tar.gz` | Linux CLI |
| `foxxycode_<ver>_android_amd64.tar.gz` / `_android_arm64.tar.gz` | Android (Termux) CLI |
| `foxxycode_<ver>_darwin_amd64.tar.gz` / `_darwin_arm64.tar.gz` | macOS CLI |
| `foxxycode_<ver>_windows_amd64.zip` | Windows CLI |
| `foxxycode_<ver>_linux_amd64.deb` / `_linux_arm64.deb`, and the corresponding `.rpm` files | Linux packages |
| `foxxycode-desktop_<ver>_windows_amd64.zip` | **Desktop application (WebView2)** |
| `foxxycode-desktop_<ver>_windows_amd64.msi` | Per-user installer for the CLI and desktop app on Windows x64 |
| `foxxycode.rb` | Rendered Homebrew cask |
| `SHA256SUMS` | Checksums for the CLI and desktop archives, MSI and Linux packages |
| `*.vsix` | VS Code extension (universal) |
| `*.zip` (IntelliJ) | JetBrains plugin |
| `updatePlugins.xml` | Plugin repository document (see section 5) |

There is also a Docker image in `ghcr.io/hijera/foxxy-agent` with tags `X.Y.Z`, `X.Y`, `X`, and `latest`.

## 5. IntelliJ plugin repository (automatic updates)

A JetBrains plugin repository is **one URL serving `updatePlugins.xml`**. The zip can live anywhere, so no separate mirror server is needed: the document points directly to a GitHub Release asset, and this repository's GitHub Pages site (the `docs/` directory from `main`, published by the `Website` workflow) acts as the update server.

The address a user adds once under **Settings -> Plugins -> gear icon -> Manage Plugin Repositories -> +**:

```text
https://hijera.github.io/foxxy-agent/updatePlugins.xml
```

The fallback address is the same document attached to the latest release:

```text
https://github.com/hijera/foxxy-agent/releases/latest/download/updatePlugins.xml
```

FoxxyCode then appears on the **Marketplace** tab and updates through the IDE's normal mechanism, like any marketplace plugin.

### What the pipeline does

On every release tag, `intellij-plugin.yaml` runs the following **after** the zip has been attached to the release (so a failure here makes the job red but does not leave the release without the plugin):

1. reads `META-INF/plugin.xml` **from the built archive**, not from the sources: `id`, `name`, `version`, `vendor`, `since-build`, and `until-build`;
2. verifies that the id is `dev.foxxycode.intellij`, the name is `FoxxyCode`, and the plugin version matches the tag; on a mismatch the job fails and the document does not move;
3. attaches `updatePlugins.xml` to the release only beside the already-published zip, never advertising an asset that does not exist yet;
4. commits `docs/updatePlugins.xml` to `main`, retrying the push up to three times if another PR lands meanwhile;
5. after all builds, `Tag release on merge` invokes `Website`, which publishes Pages from the new `main`. Step 4 commits with `GITHUB_TOKEN`, and such a push triggers no workflows, so without this invocation Pages would keep serving the old document.

The document always describes **one** version: JetBrains permits a plugin id only once in `updatePlugins.xml`. Older versions remain assets of their releases and can be installed with **Install Plugin from Disk**.

The version only moves forward automatically: rebuilding an old tag (`workflow_dispatch` in `tag-on-merge.yaml`) does not roll the document back.

### Manual rollback and resynchronization

Run **Actions -> IntelliJ plugin repository -> Run workflow** with `version` set to tag `X.Y.Z`. The plugin is not rebuilt: the workflow uses the zip already attached to that release. This is the only way to point the document to an **older** version, for example to move everyone back from a bad release. The workflow republishes Pages itself (the `Website` job after publishing the document).

### If the IDE does not see an update

```bash
curl -fsS https://hijera.github.io/foxxy-agent/updatePlugins.xml
```

- **The version did not move**: compare it with `main`. If `docs/updatePlugins.xml` has the new version but Pages serves the old one, inspect the `Website` job in the `Tag release on merge` run (or `IntelliJ plugin repository`). If `main` also has the old version, inspect the `Publish updatePlugins.xml to GitHub Pages` step in `IntelliJ plugin`. Deployment takes about another minute after the job.
- **`plugin ID mismatch` / `plugin version mismatch` in the log**: the built archive has the wrong `id` or its version differs from the tag. Check `editors/intellij/src/main/resources/META-INF/plugin.xml` and how `PLUGIN_VERSION` reaches Gradle.
- **The version moved but the IDE is silent**: verify that the document's `url=` downloads (`curl -I -L <url>`) and that `since-build` is not newer than your IDE build.

## 6. Diagnostics

```bash
gh run list     -R hijera/foxxy-agent --limit 10   # workflow runs
gh release list -R hijera/foxxy-agent              # created releases
gh run view <run-id> -R hijera/foxxy-agent         # details and job logs
```

- **The "tag must be on main" gate**: if the tagged commit is not an ancestor of `origin/main`, the binary build is skipped (`skipping binary release` in the log).
- **A release without "What's Changed"** (the page contains only `Release X.Y.Z (auto-tag on PR merge)`): this is expected immediately after a merge while the builds run. If the description is still absent after they finish, inspect `Release notes / Write the release notes` in the `Tag release on merge` run, then add it manually through **Actions -> Release notes** with the `tag` field. The `Upload assets to GitHub Release` / `Attach ... to GitHub Release` step shows the builds racing to create the release as `Using release ... instead of duplicate draft ...`; this is normal, and `Release notes` still writes the description.
- **"Node.js 20 is deprecated"** warnings in the logs are harmless.
- If `gh` shows the wrong repository, add `-R hijera/foxxy-agent` (by default it may resolve to upstream `coddy-project/coddy-agent`).
