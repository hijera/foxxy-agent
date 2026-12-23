# Building FoxxyCode from source

This page is the detailed reference for local builds. For a short version, see [Installation](../../README.en.md#install) in the root **README**.

## Prerequisites

- **Go** - **1.26** or newer, the `go` line of [`go.mod`](../../go.mod). The `toolchain` line next to it (currently **`go1.26.11`**) is the oldest release any build links: CI and the release archives build with exactly that one, and with the default `GOTOOLCHAIN=auto` an older local `go` downloads it on first use. A newer local Go, or a newer patch in the `golang:1.26` image the Dockerfile starts from, builds with itself, which only adds fixes. Raise it when a Go patch release fixes a vulnerability the code reaches: `go mod edit -toolchain=go1.26.N` (see [AppSec scanning](security-scanning.md#the-go-toolchain)).
- **Git** - the Makefile embeds a version string from tags or `git describe` when available.
- **Node.js and npm** - required when you build with both **`http`** and **`ui`**, because the Makefile runs **`ui-build`** (see [`Makefile`](../../Makefile)) to produce the assets that **`go:embed`** picks up, and by **`make test`** and **`make lint`**, which run the SPA's vitest suite and its TypeScript check.

Optional:

- **`golangci-lint` v2.x** (built with Go **1.26** or newer) - for **`make lint`**, which runs untagged, all non-UI full tags and full-tag passes, then **`ui-typecheck`**; **`make lint-ui`** runs the full embedded-SPA pass and **`make lint-windows`** repeats the three passes for Windows, adding **`desktop`**. CI installs the pinned version with **`go install`** and calls the same targets, so local and CI coverage cannot drift.
- **Python 3.8+** - only for the interactive build wizard ([`scripts/build.py`](../../scripts/build.py)); stdlib only, no `pip` packages.

## Interactive build wizard

On **Windows** (and anywhere without GNU Make on `PATH`), use the Russian-language console wizard
[`scripts/build.py`](../../scripts/build.py). It wraps the same steps as **`make build`**, Gradle
**`buildPlugin`**, and VS Code **`vsce package`** without duplicating Go compile logic.

**Interactive** (no arguments — step-by-step menus for target, platform, tags, IDE plugins):

```bash
python scripts/build.py
```

**Non-interactive** (CI or scripts):

```bash
# Full-feature CLI for the current host (same as make build TAGS="http ui scheduler memory cli browser gateway swarm")
python scripts/build.py --target cli --preset full

# Lean ACP-only binary (no npm step)
python scripts/build.py --target cli --preset lean

# Cross-compile one release target
python scripts/build.py --target cli --goos linux --goarch arm64 --preset full --dry-run

# All five release platforms + dist/*.tar.gz|zip + SHA256SUMS
python scripts/build.py --target cli --all-release --preset full --ldflags-strip

# IntelliJ plugin zip (JDK 17+, Go, npm). The wizard auto-detects every JDK 17+
# available: $JAVA_HOME, then java on PATH, then the bundled JBR of any
# installed JetBrains IDE (IntelliJ IDEA, PyCharm, WebStorm, ...). When several
# IDEs are found it prints them all and, in interactive mode, asks which one to
# use as JAVA_HOME for Gradle — handy on Windows boxes that ship Java 8 on PATH
# but have PyCharm + PhpStorm + ... installed.
python scripts/build.py --target intellij --plugin-version 1.2.3 --production

# VS Code VSIX for one platform (scaffold extension)
python scripts/build.py --target vscode --vscode-target darwin-arm64

# CLI release matrix + IntelliJ + VS Code
python scripts/build.py --target all --preset full
```

| Wizard choice | Output |
|---------------|--------|
| CLI (single platform) | **`build/foxxycode`** or **`build/foxxycode.exe`** |
| CLI (all release) | **`dist/foxxycode_<version>_<os>_<arch>.{tar.gz,zip}`** + **`dist/SHA256SUMS`** |
| IntelliJ | **`editors/intellij/build/distributions/*.zip`** |
| VS Code | **`editors/vscode/*.vsix`** (one per **`--vscode-target`**) |

**Tag presets:** **`lean`** (no tags), **`full`** (`http ui scheduler memory cli browser gateway swarm` - the
set the release CLI archives ship, matching the **`Makefile`**'s **`FULL_TAGS`**), **`gateway`**
(like full, but only the Telegram adapter via **`gateway.telegram`**), **`desktop`** (swaps in **`desktop`**). Custom tags: **`--tags http,scheduler`** (comma-separated; **`ui`**
requires **`http`**).

Run **`python scripts/build.py --help`** for the full flag list (Russian descriptions).


Build with **`memory`** to link long-term memory (`external/memory`). Enable behavior at runtime with **`memory.enable`** in config (see [`external/memory/README.md`](../../external/memory/README.md)).

The **HTTP gateway**, **embedded SPA**, **scheduler**, and **memory** are controlled by Go build tags. For a single binary that matches the default **Docker** image and includes every optional feature:

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
```

Output: **`build/foxxycode`**.

Equivalent **`go build`** (after `ui-build` when you use **`ui`**, or use **`make build`**, which runs **`ui-build`** automatically when **`TAGS`** contains both **`http`** and **`ui`**):

```bash
make ui-build   # only when using -tags=...,ui,... with http; Makefile runs this for you on `make build`
VERSION="$(make -s print-version)"
go build -tags=http,ui,scheduler,memory,cli,browser,gateway,swarm \
  -ldflags "-X github.com/hijera/foxxycode-agent/internal/version.Version=${VERSION}" \
  -o build/foxxycode \
  ./cmd/foxxycode/
```

The [**Dockerfile**](../../Dockerfile) uses the same idea: comma-separated tags via **`BUILD_TAGS`** (default **`http,scheduler,ui,memory,gateway,cli,browser,swarm`**) and strips debug symbols with **`-ldflags "-s -w ..."`** in addition to the version **`X`** flag.

## Fork-owned SPA styles

The common stylesheet stays at `external/ui/src/styles.css`, matching the
upstream path. FoxxyCode's SVN cards, provider onboarding and guided tour,
provider import/export controls and IDE embed chrome live in
`external/ui/src/styles/fork/`.

A top-level comment such as `/* foxxycode:styles svn */` marks the original
cascade position: `foxxycode:styles` plus exactly one name, the file
`styles/fork/<name>.css`. `external/ui/postcss-fork-styles.mjs` expands that
feature's CSS before `postcss-resolve-color-mix.mjs` runs. Keep the marker in
place when porting upstream CSS; edit the feature file for fork-specific
styling. Move its media queries and state rules together. A longer comment that
only names the mechanism is documentation and stays in the composed stylesheet
untouched. Feature files cannot include one another and cannot use `@import`.
An unknown name, an unreadable file, a nested include and an `@import` all fail
the build.

The same composition runs in Vite development and production. Included files
are registered as dependencies for hot reload. The browser receives one
stylesheet with no include markers or runtime imports, and `scripts-sync-to-go.mjs`
continues publishing the same embedded `styles.css`. All theme variables remain
visible to the Chromium 104 color transform. CSS contract tests read the
composed source through `readStyleSource()` from the same module — fork rules
count for the phone layout and reduced-effects contracts like for any other —
and `forkStyles.test.ts` pins that every file under `styles/fork/` has its
marker in `styles.css`, every marker its file, and every feature the rules its
surface renders with.

For a mechanical extraction, compare the built CSS before and after the move:
the bytes and SHA-256 must match. Run `make ui-test`, `npm run test:layout` in
`external/ui`, the Chromium 104 compatibility guard and the browser checks for
the affected surfaces. Capture before/after views in narrow/wide and dark/light
layouts, then rebuild the binary as described above.

## Install on your PATH

**`make install`** copies **`build/foxxycode`** onto your **`PATH`**:

- If **`build/foxxycode`** already exists (for example after **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`**), it is installed as-is without rebuilding.
- If the binary is missing, **`make install`** runs **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`** first.

- **root** - **`/usr/local/bin/foxxycode`**
- **non-root** - **`~/.local/bin/foxxycode`** (ensure that directory is on **`PATH`**)

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
make install
```

## Update from GitHub Releases

See **[docs/getting-started/update.md](../getting-started/update.md)** for **`foxxycode update`**, release asset names, and how that differs from **`make install`**.

## Lean build (ACP-focused, smaller binary)

Plain **`make build`** (empty **`TAGS`**) omits **`external/httpserver`**, the embedded UI, **`external/scheduler`**, and **`external/memory`**. You still get **`foxxycode acp`**, core tools, and MCP.

```bash
make build
```

Use this when you only need stdio ACP and want fewer dependencies and no **`npm`** step.

## Version string (`LDFLAGS`, `print-version`)

The Makefile sets:

```text
LDFLAGS := -X github.com/hijera/foxxycode-agent/internal/version.Version=$(VERSION)
```

**`VERSION`** is resolved from git (tag at **HEAD**, else **`git describe`**, else **`dev`**). Print the same value the next **`make build`** would embed:

```bash
make -s print-version
```

Manual one-liner aligned with **`make build`**:

```bash
go build \
  -tags=http,ui,scheduler,memory,cli \
  -ldflags "-X github.com/hijera/foxxycode-agent/internal/version.Version=$(make -s print-version)" \
  -o build/foxxycode \
  ./cmd/foxxycode/
```

## **`TAGS` vs `go build -tags`**

In **`Makefile`**, **`TAGS`** is **space-separated**:

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
```

**`go build`** expects a **comma-separated** list (no spaces):

```bash
go build -tags=http,ui,scheduler,memory,cli ...
```

Order does not matter for these tags.

## Android (Termux)

```bash
make android TAGS="http ui scheduler memory cli gateway swarm"   # build/foxxycode-android-arm64, -amd64
make check-android                                              # go vet with GOOS=android, test files included
```

The Android build is the same sources with **`GOOS=android`** and cgo, linked by the Android NDK
against Bionic for arm64 and x86_64: a position-independent executable that names
**`/system/bin/linker64`** as its interpreter and needs only **`libc`**, **`libdl`** and
**`liblog`**. That is the one shape Termux can start where it runs every program through Android's
linker, which turns the static **`GOOS=linux`** binary away with **`has unexpected e_type: 2`**, and
Bionic gives the binary what libc gives any program: its own arguments under the linker and
Android's resolver. **`GOOS=android`** also keeps Go off the system calls Android's seccomp filter
forbids. Go links android/amd64 only through a C toolchain anyway, and a build without cgo would
ask **`127.0.0.1:53`** for every host, so **`internal/platform/android_nocgo.go`** stops it at
compile time. What users see is on [Android (Termux)](../getting-started/android.md).

**`scripts/android-cc.sh arm64|amd64`** prints the NDK clang both targets use, for API 24 (Android
7.0, the oldest Termux runs on): it takes the NDK from **`ANDROID_NDK_HOME`**, **`ANDROID_NDK_ROOT`**
or **`ANDROID_NDK`**, which the GitHub runners set, and otherwise the newest one under the SDK
(**`sdkmanager "ndk;27.3.13750724"`** installs the version the runners carry).

A binary built outside Termux carries none of the patches Termux applies to its own Go, so
**`internal/platform`** makes the remaining adjustments at run time. **`android_init.go`** keeps the
path of the binary when the linker started it, since **`/proc/self/exe`** names the linker then,
and points **`SSL_CERT_FILE`** and **`TMPDIR`** at the Termux prefix; **`platform.AdaptCommand`**
starts a child process the way **`termux-exec`** would, through the linker when FoxxyCode itself came up
that way, with **`/usr/bin/env`** and **`/bin/sh`** in a shebang taken from the prefix. Every place
that builds an **`exec.Cmd`** calls **`AdaptCommand`** before **`Start`**, and
**`TestEverySpawnSiteAdaptsTheCommand`** fails on one that does not.

The decisions are plain functions in **`internal/platform/android.go`**, held on any Unix host by
**`features/android_termux.feature`** and **`internal/platform/android_test.go`**. The files behind
**`//go:build android`** are compiled only by **`make check-android`** and by the **Android
cross-build** job of the pull request checks, which also builds both release binaries, checks that
each is position-independent, names the Android linker and needs no library Android does not ship,
and uploads them as the **`foxxycode-android-arm64`** and **`foxxycode-android-amd64`** artifacts to try on
a device before the release.


## Build tags reference

| Tag | Enables | Documentation |
|-----|---------|----------------|
| **`memory`** | Long-term memory copilot; with **`http`**, **`/foxxycode/sessions/{id}/memory/*`** REST; toggle runtime behavior with **`memory.enable`** | [`external/memory/README.md`](../../external/memory/README.md) |
| **`http`** | **`foxxycode http`**, OpenAI-shaped REST gateway, **`/docs`**, **`/openapi.yaml`** | [`docs/reference/http-api.md`](../reference/http-api.md) · [`external/httpserver/`](../../external/httpserver) |
| **`ui`** | Embedded SPA on **`/`** (requires **`http`**; **`/`** returns **404** with **`http`** only) | [`docs/surfaces/web-ui.md`](../surfaces/web-ui.md) · [`DESIGN.md`](../../DESIGN.md) |
| **`scheduler`** | Scheduler daemon hooks, **`foxxycode_scheduler_*`** tools; with **`http`**, **`/foxxycode/scheduler`** REST | [`docs/operate/scheduler.md`](../operate/scheduler.md) · [`external/scheduler/README.md`](../../external/scheduler/README.md) |
| **`gateway.telegram`** | **`foxxycode gateway`** subcommand with Telegram bot adapter; per-user/group sessions, access control | [`docs/surfaces/gateway.md`](../surfaces/gateway.md) · [`external/gateway/`](../../external/gateway) |
| **`gateway`** | All messenger adapters (superset of **`gateway.telegram`**; includes future Discord, Slack adapters) | [`docs/surfaces/gateway.md`](../surfaces/gateway.md) |
| **`desktop`** | Windows WebView2 desktop app (**`foxxycode desktop`**); combine with **`http`**, **`ui`** | [`docs/contributing/build.md`](build.md#desktop-windows-webview2) |
| **`cli`** | Interactive console TUI (bare **`foxxycode`**, **`foxxycode cli`**) | [`docs/surfaces/console.md`](../surfaces/console.md) · [`external/cli/`](../../external/cli) |
| **`browser`** | Interactive browser tool (**`browser_action`**, chromedp) | [`docs/features/browser-tool.md`](../features/browser-tool.md) |
| **`swarm`** | Swarm relay served by **`foxxycode serve`**; agents register into it and relays chain | [`docs/operate/swarm.md`](../operate/swarm.md) · [`external/swarm/`](../../external/swarm) |

Tests come at two speeds. **`make test`** is the express run: the SPA assets and suite, then one
**`go test`** over the whole tree with every optional module compiled in — what the shipped binary
contains. The combinations themselves live in **`TEST_TAG_SETS`** ([`Makefile`](../../Makefile)):
**`make test-matrix`** walks them in sequence, and CI runs one job per combination —
**`.github/workflows/tests-on-pr.yaml`** reads the list through **`make print-test-tag-sets`**, so
it cannot drift from the Makefile. Locally, reach for a single combination instead:
**`go test -tags=<set> ./...`**. Two of those jobs also start the built binary: `cli` drives the
console through a real pty (`examples/cli/cli_e2e_startup.py`), `gateway` runs the Telegram bot
against the pinned release of tgfake (`examples/gateway/tg_e2e_offline.sh`; see [Integration tests with tgfake](tgfake.md)).

A draft pull request runs Go tests for each tag combination. After building any embedded
UI, `scripts/ci_go_tests.py` selects buildable packages with changed Go sources or
`go:embed` inputs and follows their importers, including test imports. It also
tests importers when a dependency disappears after a deletion or build tag change.
If a test uses `go:embed`, any change under its package directory selects that
package's tests. This also covers external tests and deleted resources.
CI tests all Go packages for that tag combination when a change touches `go.mod`,
`go.sum`, `go.work`, `go.work.sum`, `testdata/`, a `.feature` scenario or native
sources and headers. The same applies to shared build inputs, including
`Dockerfile`, `Makefile`, files under `packaging/` or `.github/workflows/`, shell and
PowerShell scripts under `scripts/` and non-Go files under `editors/`.

For files read directly by specific Go tests, `TEST_INPUTS` in `scripts/ci_go_tests.py`
maps paths to the packages that read them. For example, changing `.dockerignore`
selects `internal/update`, and changing `docs/config.schema.json` selects
`internal/config`. Changes to login handlers select the proxy check in `internal/llm`
even without the `http` build tag. Changes under `docs/assets/` or
`external/ui/public/` select the asset check in `internal/brand`.
These test inputs alone do not trigger tests of the packages'
importers. Add a mapping when a test starts reading another repository file directly.

Drafts also run the SPA, website, formatting, documentation, VS Code extension unit
and upstream-helper checks where applicable. The `ready_for_review` event starts the
full suite, including integration, platform, race, packaging, Docker, lint and plugin
builds. New pushes cancel stale PR test and plugin runs. Release builds of the two
plugins run independently. Only scans for the same PR can cancel each other.
Security scans on `main`, scheduled scans and manual runs each have their own group.

The **Docker image** job builds the `linux/amd64` and `linux/arm64` release variants.
It checks each variant's binary with **`make check-image`**. See
[Checking the platforms of the image](../getting-started/docker.md#checking-the-platforms-of-the-image).

**`make test-race`** runs the race detector over the non-UI Go tag set in one pass. CI runs it on non-draft pull requests; the UI tag only embeds the already built SPA. The browser package's unit tests run under the detector. Tests that launch Chrome are skipped in this target because browser startup and profile cleanup can time out on a CI runner. The matrix runs the Chrome integration tests without the detector, and `go test -race -tags=browser ./internal/tools/browser` still covers it on a machine with a working Chrome.

The Linux CI jobs with the **`browser`** tag, including the race detector, verify
that the runner's packaged Google Chrome starts with its sandbox. They then
select that binary for the Go browser tests using **`FOXXYCODE_UI_BROWSER`**.
Set this variable to a Chrome executable to select it in a local test run.
An unset variable uses chromedp's browser auto-detection.

## Desktop (Windows WebView2)

Build a GUI **`foxxycode-desktop.exe`** that embeds the SPA in an Edge WebView2 window (no separate browser, no console window):

```bash
make build-desktop
# -> build/foxxycode-desktop.exe
```

Or cross-compile from Linux/macOS (pure Go, **`CGO_ENABLED=0`**):

```bash
python scripts/build.py --target cli --preset desktop
```

**Requirements:** Windows 10+, [WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) (preinstalled on most Win10/11 images). Logs go to **`~/.foxxycode/desktop.log`** because **`-H=windowsgui`** hides stdout/stderr. Owning no console also means every console tool a turn runs (git, ripgrep, the shell behind **`run_command`**) would be given a console window of its own, so they are all started windowless through **`platform.HideConsoleWindow`**; see **`docs/contributing/architecture.md`**.

**First run:** double-click opens **`/#/chat`** with a provider picker modal (pattern inspired by NeuralDeskApp). Save writes **`config.yaml`** via **`PUT /foxxycode/config`**.

**Licensing note:** desktop builds link [`github.com/jchv/go-webview2`](https://github.com/jchv/go-webview2) (license **`Other/NOASSERTION`** in **`go.mod`**). Review before redistribution.

**Manual smoke:** use a fresh temporary home for both launches, leaving the real configuration and sessions untouched:

```powershell
$smokeHome = Join-Path $env:TEMP ("foxxycode-desktop-smoke-" + [guid]::NewGuid().ToString("N"))
$env:FOXXYCODE_HOME = $smokeHome
& build\foxxycode-desktop.exe
# Complete onboarding, close the app, then run it once more in this same shell.
& build\foxxycode-desktop.exe
# The onboarding modal stays closed. Remove only $smokeHome afterwards.
```

### Desktop MSI

On Windows, **`make msi`** builds the WebView2 desktop app and the full CLI, then creates
**`dist/foxxycode-desktop_<version>_windows_amd64.msi`**. The per-user package installs
**`foxxycode.exe`** and **`foxxycode-desktop.exe`** under **`%LOCALAPPDATA%\Programs\foxxycode`**, adds that directory
to the user's **`Path`**, and creates a Start menu shortcut for the desktop binary. No administrator rights are
required, and uninstall leaves **`~/.foxxycode`** intact.
Run GNU Make from Git Bash or MSYS2 with **`env`** and Windows PowerShell on **`PATH`**.

```bash
make msi
make msi DIST_DIR=dist VERSION=0.2.63
```

**`packaging/windows/product.wxs`** defines the package. Concurrent **`make msi`** commands in one checkout
take turns building the UI and embedding it into both executables. Each build passes its own private
copies to WiX v3. If another build is already writing the same MSI, **`scripts/build-msi.ps1`** stops
with an error. A leftover lock file alone does not block a rebuild. Choose a different **`DIST_DIR`**
to keep both packages.

WiX writes the MSI to a temporary directory inside **`DIST_DIR`**. The script publishes it only after
WiX validation and SHA-256 calculation succeed. If either step fails, the previous MSI stays in place.

After creating the MSI, the script updates the standalone executables in **`BUILD_DIR`**. If one is
in use, the script warns you and keeps the previous pair. The new MSI is ready to use.

Set **`WIX`** to the installation root or the directory containing
**`candle.exe`** and **`light.exe`**. With **`WIX`** unset, the script searches **`PATH`** for both tools.
If it cannot find them there, the script downloads portable WiX 3.14.1, verifies the archive's pinned
SHA-256 and caches the tools in **`build/tools/wix-3.14.1`**. Concurrent builds share one download.
If an executable or a required runtime file is missing or empty, the script prepares a verified replacement and
saves the old directory as **`build/tools/wix-3.14.1.incomplete-<id>`**.

The MSI version is the leading **`X.Y.Z`** of **`VERSION`** (or **`0.0.0`** for a non-SemVer development build).
The artifact name keeps the full version string. Windows Installer accepts replacements with the same three numbers.
For example, installing **`1.2.3-rc1`** over **`1.2.3`** replaces the release with the preview.

## Distribution packages

**`make deb`** and **`make rpm`** build the Linux packages a release publishes; **`make brew`**
renders the Homebrew cask for one.

```bash
make deb
make rpm
```

Output: **`dist/foxxycode_<version>_linux_<arch>.deb`** and **`.rpm`**. Knobs:

| Variable | Default | What |
|----------|---------|------|
| **`PKG_ARCHS`** | host **`GOARCH`** | architectures to package, e.g. **`"amd64 arm64"`** |
| **`PKG_TAGS`** | **`FULL_TAGS`** (**`http ui scheduler memory cli browser gateway swarm`**) | build tags for the packaged binary |
| **`DIST_DIR`** | **`dist`** | where the packages land |

```bash
make deb PKG_ARCHS="amd64 arm64"
make rpm PKG_TAGS="http cli"      # lean binary, no npm step
```

The recipe is **`packaging/nfpm.yaml`**, driven by **`scripts/build-packages.sh`**, which stages the
man page (**`packaging/man/foxxycode.1`**), the shell completions (**`packaging/completions/`**),
the systemd user unit (**`packaging/systemd/foxxycode.service`**), the maintainer scripts
(**`packaging/scripts/postinstall.sh`**, **`preremove.sh`**),
**`config.example.yaml`** and **`LICENSE`** into one directory and runs
[nfpm](https://nfpm.goreleaser.com/) over it. nfpm is not a module dependency: the script uses the
**`nfpm`** on **`PATH`** when there is one and otherwise fetches the pinned version with
**`go run`**, so there is nothing to install first.

The user unit is installed but not enabled, and the post-install message says so; each user who
wants the service runs **`foxxycode serve install`**. No system service, system account or files under
**`/etc`** are created, because each user keeps state under **`~/.foxxycode`**. The unit is not
written by hand: **`serve.PackagedUnitFile()`** (**`internal/serve/systemd.go`**) renders it, the
same function that writes the unit for a script install, and **`TestPackagedUnitIsTheRenderedOne`**
fails until **`packaging/systemd/foxxycode.service`** matches it byte for byte. The **Distribution
packages** CI job then checks that both package formats carry that file and the maintainer
scripts.

The packages suggest **`tmux`** and require nothing. FoxxyCode runs without it, and its console runs
well inside it, where a session outlives a closed terminal or a dropped SSH connection. A
suggestion is named and never installed - **`apt`** and **`zypper`** list it during the install,
**`dnf`** keeps it in the metadata (**`rpm -q --suggests`**) - so the choice stays with the user.
The **Distribution packages** CI job checks that the deb and the rpm suggest it and neither
requires nor recommends it.

Version strings are normalised for the two formats by **`scripts/package-version.sh`** - rpm forbids
**`-`** in a version and dpkg reads the last one as the start of the Debian revision, so
**`0.2.59-5-gb6b7d31-dirty`** is packaged as **`0.2.59+5.gb6b7d31.dirty`**, which both accept and both
sort after **`0.2.59`**.

### Homebrew cask

```bash
make brew VERSION=0.2.63
```

**`scripts/build-homebrew-cask.sh`** fills **`packaging/homebrew/foxxycode.rb.tmpl`** with the version
and the SHA-256 of both macOS archives, writing **`dist/foxxycode.rb`**. It hashes local archives in **`DIST_DIR`** or reads
**`SHA256SUMS`** from the release.

On macOS, test the installation through a temporary tap. The check removes the cask and tap afterwards.

```bash
make brew-cask-check
```

The cask links **`foxxycode`**, **`foxxycode.1`** and both completion scripts, which is why the release
**`darwin`** and **`linux`** archives carry those files beside the binary. It recommends **`tmux`**
in its **`caveats`** rather than declaring it: a cask's **`depends_on`** has no optional form, and
FoxxyCode runs without tmux, so the cask names it and installs nothing. Each release publishes
**`foxxycode.rb`** as an asset. See [Homebrew](../getting-started/homebrew.md) for tap publication settings.

### Homebrew formula

```bash
make brew-formula VERSION=0.2.63
make brew-check VERSION=0.2.63
```

**`scripts/build-homebrew-formula.sh`** fills **`packaging/homebrew/foxxycode-formula.rb.tmpl`** with the
version and the SHA-256 of that tag's **source** archive, writing **`dist/formula/foxxycode.rb`**. It
downloads the archive to hash it, so the version has to be a published tag.

That file is the artefact a [homebrew/core](https://github.com/Homebrew/homebrew-core) pull request
carries. Homebrew routes open-source command-line software there as a formula built from source and
keeps homebrew/cask for native applications and binary-only software, so the cask above is our own
channel and the formula is the submission. The formula builds the release tag set, which is why
**`node`** joins **`go`** as a build dependency: the embedded SPA is generated rather than committed.

**`scripts/check-homebrew-submission.sh`** (**`make brew-check`**) is the preflight - token
availability, notability thresholds, the release, and the rendered formula. It exits non-zero when
something blocks the submission. The full path, including the notability arithmetic that blocks a
self-submission today, is in [homebrew.md](../getting-started/homebrew.md).

What the packages install, and how they interact with **`foxxycode update`**, is documented in
[install.md](../getting-started/install.md#linux-packages-deb-rpm) and
[update.md](../getting-started/update.md#installations-owned-by-a-package-manager).

## Windows regression checks

Windows test runs support CRLF checkouts: CSS source assertions normalize line
endings before matching selectors, and embedded-documentation heading assertions
accept either line ending. The SPA-wide source audit has a bounded
15-second timeout for slower filesystem scans under parallel load. These test
accommodations do not change the shipped UI. Reverse-tunnel tests also exercise
an explicitly initialized HTTP/2 transport, including the Go 1.27 implementation
of `x/net/http2`, rather than assuming a zero-value transport can adopt a socket.
The background-wake permission scenario selects a file-creation command for the
detected shell, so it does not require Unix `touch` on Windows. The MCP reload
test allows five seconds for each subprocess response while still checking that
the connection survives cancellation of the reload context.

From a clean checkout, `make test-go` runs Go tests with the release tags by default.
It installs the UI dependencies and builds the embedded SPA before Go loads the packages
whenever the selected tags include `ui`. Use `TEST_ARGS` to select tests and packages.

```bash
make test-go TEST_ARGS="-count=1 ./..."
make test-go TAGS="http ui" TEST_ARGS="-run TestEmbeddedUI -count=1 ./external/httpserver"
make test-go TAGS=cli TEST_ARGS="./external/cli/..."
```

For a direct `go test` with `ui`, run `make ui-build` first. Go resolves `//go:embed`
before any test code can run. `make test` also runs the SPA suite.

## Preparing an upstream port

The repository helper [scripts/upstream.py](../../scripts/upstream.py) inventories
changes from coddy-agent before a manual port into FoxxyCode. It needs Python
3.10+, Git and PyYAML for reading the port ledger. Install the dependency with
`python -m pip install -r scripts/requirements-upstream.txt`. Run it from the repository
root; use `--repo <checkout>` before the subcommand to inspect another checkout.

```bash
python scripts/upstream.py fetch
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py scan --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py preview --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py wave --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py overlap --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py equivalence --commit <upstream-commit> --fork-base HEAD
python scripts/upstream.py apply --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD --dry-run
python scripts/upstream.py check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha>
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected
python scripts/upstream.py resume --worktree <fork-worktree>
python scripts/upstream.py --repo <fork-worktree> close-wave --draft reviewed.json
python scripts/upstream.py ledger-check
```

With a state file, run `python scripts/upstream.py fetch` before scanning a remote ref.
It adds a missing `upstream` and checks the effective URL after Git applies
`url.*.insteadOf`. It accepts SSH and HTTPS URLs for the same GitHub repository. Other
addresses and local paths must match exactly. It refuses to replace a different
remote. Reports and fetch errors omit URL credentials, queries and fragments.
They hide the entire address for Git transport helpers (`<transport>::<address>`)
and network URLs with a malformed scheme separator, missing host or invalid port.
For SCP-style addresses, they omit the user and any query or fragment.
For invalid YAML or unknown top-level fields in the state file or ledger, the
error gives the file path and, when available, the line and column. It omits
the source text and field names.

Without a state file, use an agreed URL without passwords or tokens. Add a
missing remote with `git remote add upstream <agreed-url>`. Run
`python scripts/upstream.py check-remote <agreed-url>` to check the effective
address after Git rewrites it. This command uses the same comparison as
`fetch`, prints only the result and leaves the repository unchanged. Stop if
the check fails. Run `git fetch --no-tags --no-prune --no-prune-tags --refmap= upstream <ref>` and record the full SHA from
`git rev-parse --verify "FETCH_HEAD^{commit}"`.

`fetch` updates `refs/remotes/upstream/main` and mirrors tags under `refs/upstream/tags/*`.
Pruning this mirror leaves all local tags intact. For a short upstream release name,
the helper looks for an exact match in the mirror first. If that tag exists but does
not resolve to a commit, the helper reports an error. When several tags point at
the same commit, `close-wave` prefers a mirrored tag for the checkpoint. Git resolves
expressions such as `HEAD~1` and fork arguments such as `--fork-base` as usual.
The helper also requests missing `selective_ports` commits by SHA.
If the server refuses a request, fetch the branch containing that commit explicitly.

`state`, `status`, `scan`, `wave`, `overlap`, `equivalence`, `check`, `rebrand-check`, `verify`,
`resume` and `ledger-check` are read-only apart from an optional output report. `preview`
can also write an explicitly requested artifact bundle, `apply` writes the working tree,
`verify --run` and `verify-wave --run` execute their plans, and `close-wave` writes its
ledger/state after verification. `close-wave --draft` writes only a new JSON draft.
Only `fetch` contacts the remote; the helper never stages, commits or pushes. `scan`
requires an explicit ancestor range and records full commit IDs. Its candidate
list includes merge commits (first-parent diffs), so related entries can overlap.
It retains paths touched by intermediate commits even if a later commit reverts
them, and includes both old and new paths for renames.

`check` compares the fork base with the working tree, including staged changes
and non-ignored untracked paths. Both commands report matching divergence
registry entries, named guard tests and follow-up checks. The checker also reads
the base registry and source markers so deleting a guard during a port does not
hide the review requirement. Reports map `coddy` to `foxxycode`, `Coddy` to
`FoxxyCode` and `CODDY` to `FOXXYCODE` in directory and file names, checking both
original and mapped paths for protected behavior. For example,
`cmd/coddy/main.go` is checked against `cmd/foxxycode/main.go`. JSON exposes
`path_mappings`, `fork_files` and the `branding` replacement rules.

Apply the same rebranding to imported code: identifiers, imports, string
literals, environment prefixes, CLI names and routes, with corresponding
references, tests and documentation. Preserve upstream provenance and explicit
compatibility contracts; module/repository owner changes must use the fork's
actual addresses. The helper reports mappings without rewriting files. Inspect
other renames, mapping collisions and indirect dependencies manually. A clean
report does not prove that fork behavior is preserved.

Add `--format json` for machine-readable output, and `--output <new-file>` to a
read-only command to
write a UTF-8 report. The file carries the chosen `--format`, so a report another
command will parse needs both flags (`--format json --output report.json`).
Existing output files are never overwritten. Exit status
0 means a report was produced, not that checks passed; input, Git and output
errors return 2. Reports explicitly indicate that no tests were executed.

The versioned [ports.yaml](../../ports.yaml) records reviewed commits. Historical
decisions cover the journal's waves from `bc1afb9` through `4b091359` (upstream
1.1.61), selected earlier ports identified by fork commit messages, and the
partially ported PR #351. Full Git IDs and fork ancestry were checked during
migration. An `adapted` historical record describes a consolidated wave or PR,
including deliberate fork differences; it does not claim a patch-identical
cherry-pick or a fresh semantic audit. The ledger notes state its coverage.
An absent entry is `unreviewed`, not necessarily unported. Do not infer port
status from Git ancestry after a manual or adapted port. A record has this shape
(replace the SHA placeholders with actual full lowercase Git commit IDs):

```yaml
version: 1
upstream: https://github.com/coddy-project/coddy-agent
ports:
  - upstream_sha: '<full upstream SHA>'
    status: partial
    fork_commits: ['<full fork SHA>']
    reason: Recovery was adapted to the fork continuation path.
    remaining:
      - Port the provider status API.
```

Allowed statuses are `ported`, `adapted`, `partial`, `deferred` and `skipped`.
Every record requires a reason. Ported/adapted/partial records require fork
commits as evidence; partial/deferred records require a nonempty remaining list.
Completed/skipped records have `remaining: []`. Update a record when its status
changes; duplicate upstream SHAs, duplicate YAML keys and unknown fields are
errors. Optional top-level `notes` holds text about ledger coverage.

`scan` and `wave` read the same commit IDs regardless of the Git setting
`log.showSignature`. The reports do not verify signatures.
`scan` retains all commits for review and adds their `port` status. JSON also
exposes `pending_commits` (unreviewed/partial/deferred SHAs in the range) and
`backlog` (all partial/deferred entries outside it, whose relevance to the target
must be checked manually). File and divergence reports still cover the whole
range, including recorded ports. `check` also displays the open backlog.

`--ledger <file>` selects a ledger relative to the inspected repository. An
absent default ledger is tolerated by scan/check; a missing explicit ledger or
a missing ledger for `ledger-check` is an error. `ledger-check` validates YAML
and record structure only: it does not fetch or verify commit existence,
ancestry, or behavior. Edit the ledger after verifying the port, then run the
validator. The helper never advances a synchronization checkpoint automatically.

### Pin and inspect a synchronization campaign

The versioned `upstream-state.yaml` pins the last full upstream checkpoint, its fork
evidence commit, the requested target and any selective ports. It is deliberately
separate from `ports.yaml`: state answers where the campaign is, while the ledger
records the reviewed decision for every source commit. A selective port never advances
the full checkpoint.

```bash
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py status --worktree <fork-worktree>
```

`state` validates the upstream ancestor range and checks that the checkpoint's fork
commit belongs to the selected fork history. `status` additionally reads the ledger,
lists unreviewed/open commits in the target range and reports open backlog outside it.
Its `complete` flag requires the target checkpoint and no open or unreviewed work. Both
commands are read-only and execute no tests. When a pinned upstream commit is not in the
checkout, the error names the upstream the state pins and `python scripts/upstream.py fetch`,
rather than leaving a bare `Cannot resolve` to decode.

`status --worktree <fork-worktree>` adds the wave section built from the worktree's
recorded manifest. `--manifest <path>` replaces that file with a manifest of the
operator's choosing: it is read from the given path independently of `--worktree`,
which still decides only where the Git commands run. The script validates the manifest's
shape (the required full-SHA fields) but deliberately does not cross-check it against
the manifest recorded in the worktree — naming a manifest is the operator's decision.

Each pin's `tag` is held to its `upstream_sha`: a tag that names another commit is a
broken pin and fails both commands, while a tag this checkout never fetched is reported
as a warning so a partial clone still reports. `close-wave` is stricter — it refuses to
record a checkpoint tag it cannot resolve against Git.

By default state and ledger files come from the working tree. `--fork-base <ref>` reads
the fork registry and the default ledger from that committed fork revision, and `state`
also reads its state file from it; `--ledger-ref <ref>` overrides only the ledger.
`--state` and `--ledger` select other paths. These committed reads exclude uncommitted
edits. Path policy is deliberately read from the working tree and its path is reported,
so a dry run can review a proposed policy before committing it.

### Preview normalized three-way merges

```bash
python scripts/upstream.py preview --from 1.2.18 --to 1.3.0 --fork-base HEAD --bundle port-preview
```

`preview` compares the net upstream range against a committed fork revision
without creating a branch or worktree, applying results, or updating the ledger.
Fetch the refs explicitly first; the base must be an ancestor of the target.
All three refs are pinned to full commit IDs in the report. Uncommitted changes
are excluded even when `--fork-base` is `HEAD`.

The trial maps upstream path branding, normalizes UTF-8 text from CRLF to LF,
and mechanically rebrands the upstream base and target. Existing fork text
receives only line-ending normalization, so fork compatibility values such as
`engine: coddy` are not rewritten merely because they occur in ours. Content
mappings distinguish the Go module
`github.com/hijera/foxxycode-agent` from repository URLs pointing to
`https://github.com/hijera/foxxy-agent`, for both upstream owners
`EvilFreelancer` and `coddy-project`. These mappings also appear in scan/check
JSON and apply to UTF-8 hunk contents in `prepare`'s adapted patch. Other owners,
raw/download URLs, semantic values, aliases and provenance still need review.

The content of `README` and `README.*` files, including localized and nested
copies, is excluded from automatic branding replacements in `preview`, `apply`,
`overlap` and `prepare`. Their upstream attribution, comparison wording and
repository links must keep naming the actual upstream project. README changes
still participate in the ordinary three-way merge; review product names and
command examples manually. This exception does not disable branding of source
code, module imports or file paths. `rebrand-check` also accepts upstream names
in all of these README files instead of asking contributors to remove them.

Git's `merge-file --diff3` merges regular text blobs using the explicit upstream
base. The Markdown and JSON reports distinguish clean merges, text conflicts,
clean additions/deletions, add/add conflicts, modify/delete conflicts, rename
destination collisions, file/directory conflicts, binary files, non-UTF-8 content,
and special Git entries such as symlinks and submodules. Renames use Git's similarity detection; both
paths, input object IDs and modes are retained. The proposed executable mode is
recorded for merged candidates. An upstream rename whose old and destination
paths both exist in the fork requires manual review. No external decoder is
used for Git blobs; undecodable content is retained as raw bytes.

`path_conflict` rows name the fork files that block a destination in
`blocking_paths` and have no merged candidate. Clean deletions and renames can
make room for a file/directory transition; modified or blocked sources remain
blockers. Branding mappings that turn an upstream file into the parent of
another upstream file are rejected before any bundle or worktree is created.

Without `--bundle`, the command writes only its report to stdout or an exclusive
`--output` file. With `--bundle`, it creates a new directory relative to the
inspected repository (or the absolute path supplied), containing `preview.json`,
`preview.md` and numbered `files/` directories. Each row names its normalized
base/ours/theirs artifacts and a merged candidate when available. Unsupported
content is saved as `.raw`; special entries are never materialized as links.
Numbered artifact paths avoid interpreting repository filenames as output paths.
Existing bundle or report paths, Git metadata destinations (for both `--bundle`
and `--output`) and upstream branding path collisions are rejected before creating
a bundle. A failed write reports the incomplete bundle's location
and leaves it for inspection.

Exit 0 means the preview completed, including when conflicts require review;
Git, input or output errors return 2. Conflict counts measure textual overlap,
not porting effort or semantic correctness. The net range includes previously
recorded ports; review the ledger and the scan's divergence/guard report before
using any candidate. Do not apply both merge-commit patches and their overlapping
constituent patches. The preview does not fetch, run tests, advance a checkpoint,
or prove that a fork policy survived.

### Plan waves

```bash
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-commits 60 --max-tags 5
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-files 150 --max-changed-lines 12000
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-conflict-blocks 100
```

A range of several hundred commits is not reviewable as one net patch. `wave`
cuts `--from..--to` into consecutive waves that end at upstream release tag
boundaries, so each wave can be reported as one checkpoint. A wave closes at a
tag once it has reached `--max-commits` or covered `--max-tags`; a stretch
without tags is cut past twice the commit budget and the report says so. The
`to` of one wave is the `from` of the next, so the plan tiles the range exactly
once. Cut points stay on the target's first-parent history, after the range base,
and merged branch commits stay with their merge checkpoint. Side-branch tags do
not split that group, so every reported range can be passed directly to `preview`.

Each wave reports its tags, commit and merge counts, changed-file count,
divergence registry entries it contacts and how many commits the ledger has not
reviewed yet. `pull_requests` groups `Merge pull request #N` commits with their
constituent commits and recognizes a squash commit ending in `(#N)` as one PR. This
makes the overlap between a merge and its branch explicit: do not port both.

`--max-files`, `--max-changed-lines`, `--max-conflict-blocks` and `--max-divergences`
add cost-based cuts at safe release checkpoints. File and line costs use the net range and
exclude paths that `upstream-policy.yaml` marks `cost: false`, plus recognized media. The
standing recommendation is 150 files and 12,000 changed lines. Use `--max-divergences`
only for a deliberately small guard-review budget: shared files can contact many registered
behaviors in one small release, so it is not a useful default. Conflict blocks are measured
by the same normalized three-way merge as `preview`, so requesting that budget is more
expensive and requires a committed fork base. The planner measures costs at candidate
release tags and wave endpoints, caching committed diffs and blobs within a run.
A wave closes when it reaches a budget exactly. If the next release or the final
untagged range would exceed a budget, the wave ends at the previous safe release tag
and the planner recalculates the remaining cost from there. A range that still exceeds
the budget without an intermediate safe tag receives `over_budget: true` and a warning.
Without these options the planner retains its commit/tag behavior and does not run merge
previews. The plan is a scheduling aid only; it does not fetch, apply, record or verify anything.

### Compare against the fork

```bash
python scripts/upstream.py overlap --from 1.2.27 --to 1.3.0 --fork-base HEAD
```

`overlap` answers one question per changed file: does the fork already match
the normalized upstream target? It compares content only, without merging, and
reports `identical` (already ported), `mode_only`, `differs`, `absent` (no fork
counterpart), `remains_in_fork` (upstream deleted, fork kept), `already_absent`,
and the undecided `binary`, `non_utf8` and `special_entry` dispositions. Paths
are mapped with the same branding rules as `preview`, and upstream text is
rebranded while fork text is only normalized for line endings.

`identical` means the bytes match after mechanical normalization, not that the
port was reviewed. Use it to drop already absorbed files from the review list,
not as evidence.

### Assess equivalence upstream-first

```bash
python scripts/upstream.py equivalence --commit <upstream-commit> --fork-base HEAD
```

The default response to a similar fork feature is `adapt_upstream`: take the upstream
implementation with the minimum intentional fork modifications and adapt its tests.
Do not skip the source merely because FoxxyCode already has a comparable feature. This
keeps future ports close to upstream and avoids preserving accidental divergences.

`identical_upstream` is the strict exceptional case. Every implementation and test file
changed by the commit must match after the repository's normal branding and line-ending
normalization, including deletions and executable modes. A rename requires the destination
to match and the old fork path to be absent when the paths differ. Binary, non-UTF-8, structural or
different content prevents that recommendation. Editorial files are reported separately
and do not decide code identity. The report suggests `ported` only for this case and
`adapted` otherwise. It never writes the ledger, retires a divergence or replaces the
required behavioral tests.

For a directly imported package, `equivalence` always recommends `adapt_upstream`.
A file marked `already_absent` in the fork may still exist in the module pinned in
`go.mod`. Check that revision manually, preview any change with `pin-imports` and
run `make test-imports` before recording the result.

### Apply clean merges

```bash
python scripts/upstream.py apply --from 1.2.27 --to 1.3.0 --fork-base HEAD --dry-run
```

`apply` runs the same three-way trial as `preview` and writes only the clean
dispositions into the working tree: `clean`, `add_clean`, `delete_clean` and
`add_add_equal`. A rename is written to its destination path and the old fork
path is removed. Nothing is staged, committed or pushed; `git status` shows the
result for review, and `--dry-run` reports the same plan without touching the
checkout. `--fork-base` must resolve to the current checkout's `HEAD`; use a
separate worktree to apply against a different fork revision. Deletions and
rename sources are removed before destinations are written, allowing clean
file/directory transitions.

Conflicted and structural rows are never written — not even with conflict
markers. They stay in the report as `skipped` with their disposition, so they
can be resolved by hand from the preview bundle. Paths with uncommitted local
edits, including ignored files, are skipped as `local_edits` rather than
overwritten. Redirected paths (symlinks or junctions) are skipped as `unsafe_path`.
A skipped removal keeps its source as a blocker for dependent writes. The full
plan is checked before any writes, and every applied row records the proposed
executable mode. Report destinations are checked before modifying the checkout.

`upstream-policy.yaml` adds a second gate after the textual merge. Its ordered rules use
repository-relative globs; the last matching rule wins. `manual`, `generated` and `skip`
dispositions are never written, even when Git reports a clean merge. `generated` paths
are rebuilt from adapted sources, while `manual` paths need explicit review. Rules can
set `cost: false` to keep generated/media/editorial paths out of wave budgets without
allowing their application. `--policy <file>` selects another manifest.

Every matched divergence registry site or `fork(...)` marker also blocks automatic
application of that file. The preview and apply reports name the IDs and policy reasons.
`--include <glob>` and repeatable `--exclude <glob>` narrow the selected paths; they
cannot override a policy or divergence skip. A rename is one row, so both filters see
its source and its destination: `--exclude` keeps a file moved out of an excluded
directory out of the run, and `--include` selects a row whose source matches even when
the write lands on the destination. `--dry-run` reports the identical gate decisions
without writing.

Applying is still a mechanical step: review semantic values, compatibility
aliases and provenance afterwards, and run `rebrand-check`, `verify-wave` and the
regression gates before recording the port.

### Gate leftover branding

```bash
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --all --strict
python scripts/upstream.py rebrand-check <path>...
```

`rebrand-check` scans text for upstream branding. Scope is either explicit
paths, `--base` (files changed since that fork revision, plus non-ignored
untracked paths) or `--all` (every tracked file). Findings carry a kind and a
severity:

- **errors** — `path` (the path keeps a branding token), `link` (a URL) and
  `reference` (an import path, module name or repository owner of the upstream
  project). These break links, imports and paths, so they gate: the exit status
  is 1 whenever any remains.
- **notes** — bare mentions of the upstream name in copy, identifiers and
  prose. The fork keeps these on purpose: the compatibility value
  `engine: coddy`, the compaction engine, the hub client id and provenance
  citations of upstream issues. They are listed for review and gate only with
  `--strict`.

Other projects of the same owners are not upstream branding; `EvilFreelancer`
and the `rpa-skills` marketplace stay. Paths that must keep naming the upstream
project are skipped entirely: the ledger and journal, the divergence registry
under `.cursor/rules/` and `.claude/rules/`, the helper's own scripts, `docs/`,
`README*` attribution and `CHANGELOG*` history. This is a mechanical gate only;
semantic values and aliases still need review.

### Plan guard tests

```bash
python scripts/upstream.py verify --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha> --run
```

`verify` turns the divergence review into an executable checklist: one
`go test ./internal/forkguard -count=1` for registry integrity, plus one command
per contacted divergence that runs its named guard tests in the packages of its
registry sites. A divergence that names no guard tests gets its package suite
instead. Without `--run` the report is a plan and `tests_executed` stays false.

`--run` executes each command and classifies it as `passed`, `failed`,
`no_tests` or `unavailable`; the exit status is 0 only when every command
passed. A successful run that matched no tests is `no_tests`, which is not
validation. The command does not fetch, and it never accepts a port on its own:
run the full regression and the lint gates before recording.

### Verify a whole wave

A prepared worktree carries enough provenance to build a verification plan from its
manifest and scan report:

```bash
python scripts/upstream.py --repo <fork-worktree> verify-wave --level guards
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run
python scripts/upstream.py --repo <fork-worktree> verify-wave --level full --run --format json --output verification.json
```

- `guards` runs registry integrity and the contacted behavioral guards.
- `affected` builds the SPA before testing touched Go packages with the release tags,
  even for Go-only changes. UI changes also run the SPA suite. Documentation, schema,
  Windows, editor and upstream-helper checks run as applicable.
  If the wave touches a directly imported Go package, it runs `make test-imports` once
  for all packages at the pinned revision. This command sets `GOWORK=off` for its Go
  tests so a local `go.work` cannot override the pin. Local subpackages keep their own Go tests.
- `full` uses the standard `make test`, `make lint` and `make docs-check` gates, retains
  the named guards and adds the applicable profile checks. Only a passed `full` report
  can close a wave.

For `make test` and the affected Go package suite, packages marked `[no test files]`
can appear alongside a passing or cached Go test result. If every package lacks tests,
the check reports `no_tests`. Named guards still require their tests to run.

The default guard commands are inferred from registry test names. The versioned
`upstream-guards.yaml` can replace an individual inferred command when its real runner,
build tags or platform cannot be inferred:

```yaml
version: 1
guards:
  - id: composer-send-mode
    commands:
      - command: [go, test, ./internal/config, -run, '^TestUIConfigSendModeValidate$', -count=1]
        reason: Exercise the configured shortcut through its real package.
        platforms: [windows, linux]
        timeout_seconds: 600
```

`cwd` is repository-relative. `platforms` accepts `windows`, `linux` and `darwin`;
a command for another platform is an explicit non-applicable `skipped`, not an executed
test. `timeout_seconds` bounds execution. Commands are argv arrays and run directly,
without a shell. `failed`, `no_tests`, `unavailable` and `timeout` never count as passes.
An empty guard list keeps the registry-derived defaults.

For `verify-wave`, relative `--output` and `--baseline-report` paths resolve inside
the inspected worktree. Relative `--verification` paths in `close-wave` use the same
worktree.

To distinguish a regression from an existing failure, run the same level on the prepared
fork base before editing and keep its JSON, then compare it after the port:

```bash
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run --format json --output baseline.json
# Port and commit the wave, then:
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run --baseline-report baseline.json --format json --output compared.json
```

The comparison classifies new, pre-existing and fixed failures by command and cwd.
Pre-existing failures remain failures in the current result; they never make a full
report eligible for closure.

### Prepare a worktree and patches

```bash
python scripts/upstream.py prepare --wave recovery --from <upstream-base> --to <target> --fork-base HEAD --worktree worktrees/recovery --dry-run
```

Remove `--dry-run` to create a fresh branch `codex/upstream-recovery` and worktree.
The worktree path is relative to the inspected repository unless absolute.
Existing paths or branches and branding path collisions are rejected before
creation. The source checkout can be dirty: only the committed `--fork-base`
(default `HEAD`) is checked out, and local edits are not copied or discarded.

The returned `bundle` path is inside the new worktree's private Git directory,
so reports do not appear as source changes. It contains `original.patch`,
`adapted.patch`, `scan.json`, `scan.md` and `manifest.json` with pinned SHAs,
plus a `preview/` directory with the three-way inputs, candidates and reports
described above. The manifest includes preview disposition and conflict counts.
`--dry-run` does not compute or write the three-way trial.
The patches describe the net upstream range, including recorded ports; choose
the needed hunks after reviewing partial/completed entries. The adapted patch
mechanically rebrands paths and UTF-8 text, leaving binary and non-UTF-8 payloads
unchanged with warnings. It is a review candidate, not a semantic port: correct
compatibility values, provenance and any repository addresses outside the explicit
owner mappings before applying it.

Run `git apply --check <bundle>/adapted.patch` in the new worktree after review.
Adapted text patches omit obsolete blob IDs and must not use `--3way`. Neither
patch is applied automatically. A bundle write failure leaves the new worktree
and branch in place and reports their location, rather than deleting possible
work. Git's ordinary worktree lifecycle applies; preserve any needed bundle
before removing the worktree.

### Resume and close a wave

`resume` locates the existing manifest under the prepared worktree's private Git
directory and reports its pinned range, preview, dirty state, pending ledger entries and
next commands. It creates no branch or worktree and never reapplies a patch:

```bash
python scripts/upstream.py resume --worktree <fork-worktree>
python scripts/upstream.py status --worktree <fork-worktree>
```

Generate a decision draft from the manifest after reviewing the range:

```bash
python scripts/upstream.py --repo <fork-worktree> close-wave --draft reviewed.json
```

The draft contains every constituent and merge commit. A two-parent merge receives a
`skipped` proposal when a clean Git merge of its parents reproduces its exact tree and
all side commits belong to the range. At closure, the helper can generate that entry
when every side commit has a completed decision. Review merges with conflicts or
merge-only edits explicitly. Every other entry needs a completed decision.

After committing the port and producing a passed full verification report for that exact
`HEAD`, close the wave:

```bash
python scripts/upstream.py --repo <fork-worktree> close-wave \
  --decisions reviewed.json --verification verification.json --dry-run
python scripts/upstream.py --repo <fork-worktree> close-wave \
  --decisions reviewed.json --verification verification.json
```

Closure requires a clean tracked tree, matching manifest/state/range, evidence commits
in the current fork ancestry and no `partial` or `deferred` decision in the range. The
verification report must have `result: passed`, `level: full`, the current `fork_head`,
`tracked_tree_verified: true`, and only passed or explicitly non-applicable platform
commands. A full run checks the tracked tree before and after executing commands and
requires the same `HEAD` at both points. Untracked review and report files are allowed.
Regenerate older reports to include that check. `close-wave` consumes the report.

The wave target must be exactly tagged, or be the state's pinned target whose tag the
state itself carries. Whichever branch names the tag, `close-wave` resolves it against
Git and refuses to write a checkpoint tag that no commit answers to, so an untagged
wave target refuses to close with both files untouched. The state document is validated
before anything is written. Cost budgets cut at any safe checkpoint, so tag the
checkpoint a wave ends on before closing it.

The ledger is written first and the state checkpoint second. If the state write fails,
the checkpoint deliberately stays behind; the error reports this so the operator can
fix the state and close again rather than falsely claiming completion. `--update` is
required to replace an existing different decision. `--fork-commit` can attach result
evidence to automatically generated redundant-merge records.

### Record a reviewed result

```bash
python scripts/upstream.py record --upstream-commit <source> --status adapted --fork-commit <result> --reason "Kept fork continuation behavior" --dry-run
python scripts/upstream.py record --batch reviewed.json --dry-run
```

Remove `--dry-run` to update the existing ledger. Refs are resolved to full SHAs;
every fork commit must be an ancestor of the inspected checkout's `HEAD`.
Repeat `--fork-commit` for several result commits and `--remaining` for individual
unfinished items. `--update` is required to replace a different existing record
and supplies the entire replacement decision. An identical record is a no-op.
Commit existence and ancestry do not prove semantic correctness.

`--batch` takes a JSON array of the same entries (`upstream_sha`, `status`,
`fork_commits`, `reason`, `remaining`) and records them in one atomic write,
which is what a several-hundred-commit range needs. The batch is all-or-nothing:
a malformed entry, a duplicate `upstream_sha`, or a decision that contradicts an
existing record (without `--update`) rejects the whole file and leaves the ledger
untouched.

The ledger must be a regular file within the inspected repository. Recording
uses an exclusive `<ledger>.lock`, a same-directory temporary file and atomic
replacement; invalid input or an existing lock leaves the ledger intact.
Concurrent edits detected before replacement are rejected. Remove a stale lock
only after confirming its writer is no longer running. YAML is serialized again,
so formatting and comments may change; top-level notes and other records remain.
`--dry-run` neither locks nor writes. If the worktree does not yet contain the
helper, invoke it from the original checkout with `--repo <worktree>`.

The repository skill
[upstream-port](../../.claude/skills/upstream-port/SKILL.md) guides the manual
workflow and refers to the existing Cursor rules. The
[upstream-review](../../.claude/skills/upstream-review/SKILL.md) skill audits the
original upstream changes against the fork implementation and ledger evidence.
Agents that do not discover
`.claude/skills` can be asked to read that file explicitly. Run the helper's
offline integration suite with:

```bash
python -m unittest discover -s scripts -p "test_upstream*.py"
```

The [Upstream helper workflow](../../.github/workflows/upstream-helper.yaml) runs
this suite on Linux and Windows with Python 3.10 when helper sources change.

Prompt-cache regressions run separately with `make test-cache`; context and timing benchmarks run with `make test-perf`.

## Release binaries (CI)

On each SemVer git tag **`X.Y.Z`** that is on **`main`**, the [**Release binaries**](../../.github/workflows/release-binaries.yaml) workflow (separate from Docker CI) uploads archives and packages to the matching **GitHub Release**.

The Windows runner extracts both executables from the release ZIPs and packages them in the MSI. Rebuilding an older tag without MSI sources still produces both ZIPs.

| Asset | Platform |
|---------|----------|
| **`foxxycode_X.Y.Z_linux_amd64.tar.gz`** | Linux x86_64 |
| **`foxxycode_X.Y.Z_linux_arm64.tar.gz`** | Linux arm64 |
| **`foxxycode_X.Y.Z_linux_amd64.deb`**, **`foxxycode_X.Y.Z_linux_arm64.deb`** and the corresponding **`.rpm`** files | Linux packages for x86_64 and arm64 |
| **`foxxycode_X.Y.Z_android_arm64.tar.gz`**, **`foxxycode_X.Y.Z_android_amd64.tar.gz`** | Android arm64 and x86_64, under Termux (see [above](#android-termux)) |
| **`foxxycode_X.Y.Z_windows_amd64.zip`** | Windows x86_64 (**`foxxycode.exe`**) |
| **`foxxycode_X.Y.Z_darwin_amd64.tar.gz`** | macOS Intel |
| **`foxxycode_X.Y.Z_darwin_arm64.tar.gz`** | macOS Apple Silicon |
| **`foxxycode.rb`** | Homebrew cask rendered from the macOS archives |
| **`foxxycode-desktop_X.Y.Z_windows_amd64.zip`** | Windows WebView2 desktop shell |
| **`foxxycode-desktop_X.Y.Z_windows_amd64.msi`** | Per-user installer for the CLI and desktop app on Windows x64 |
| **`SHA256SUMS`** | Checksums for the CLI and desktop archives, MSI and Linux packages. The cask pins the macOS checksums separately |

Tags match the full feature set: **`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`cli`**, **`browser`**, **`gateway`**, **`swarm`**. Manual run after a tag exists:

```bash
gh workflow run "Release binaries" --ref X.Y.Z -f tag=X.Y.Z
```

## AppSec scan

**`make security`** runs the project's security gate over the checkout — trivy
(dependency vulnerabilities, secrets; misconfig report-only), semgrep (SAST)
and govulncheck (Go vulnerabilities the code reaches, the pinned toolchain's
standard library included) — with the same versions and thresholds the
[**Security scan**](../../.github/workflows/security.yaml) workflow uses on
pull requests. **`make sec-report`** scans without failing on findings. Reports
land in **`dist/security/`**. Runner, gate knobs and triage:
[AppSec scanning](security-scanning.md).

## **`go install` from a checkout**

Run this command from the root of a clone. Versioned installation with `@latest` is incompatible with the `replace` directive in `go.mod`.

```bash
go install ./cmd/foxxycode
```

That compiles whatever the module default is **without** your local **`TAGS`**. For a known set of features (HTTP, UI, scheduler, memory), use **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`** (or **`go build -tags=...`** as above).
