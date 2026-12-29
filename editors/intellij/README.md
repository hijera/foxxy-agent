# FoxxyCode for IntelliJ-based IDEs

Run the full **foxxycode-agent** inside any JetBrains IDE (IntelliJ IDEA, PhpStorm, WebStorm,
PyCharm, GoLand, OpenIDE, …).

The plugin launches `foxxycode http` scoped to the current project and embeds the **complete foxxycode
web UI** in a tool window via JCEF: chat, sessions/history, scheduler, settings (API keys), skills
browser, plan mode, model & reasoning selection, and memory. All of that already exists in the
foxxycode SPA, so nothing is re-implemented natively.

The `foxxycode` binary is **built from source and bundled with the plugin** — no download step. The Go
source is the **repo root** (this plugin lives at `editors/intellij/`); there is no nested copy.

**Coddy alternative.** Select a full **Coddy 1.4.60+** executable under **Settings | Tools |
FoxxyCode | Binary path**. The first window starts `coddy serve -d` on the configured port (12345
when the port setting is 0). With Coddy 1.4.95 or later, the embedded panels can share a verified
local dispatcher when the home, host, port, binary and plugin extension match and neither window
uses extra launch arguments. New chats use the project of their own window. Other configurations
require a separate home and port per project. Closing a window leaves the daemon running. The plugin
reports a port already occupied by a non-Coddy listener. It executes file
operations through Coddy's synchronous `ToolExecute` hook and supplies open-buffer context through
`FirstPrompt`. It also bundles `coddy-ui-compat`, a small Coddy frontend extension with JCEF
polyfills and legacy CSS, and installs it through `serve --add-extension`. On every attachment it
compares the bundled version and SHA-256 with the installed extension and updates it through
Coddy's API. Older Coddy builds without that flag still run, but do not receive the compatibility
frontend.

In a local chat, open Edits from the Git or Subversion counts above the composer and select a text file to review it in the source editor. **Settings → Appearance → Show changes** can put a card of changed files below the transcript.


## How it works

```
IDE  ──tool window──▶  JBCefBrowser  ──http──▶  foxxycode http  (one process per open project)
                                                  --cwd  = project root
                                                  --home = ~/.foxxycode (shared config & history)
```

- One `foxxycode http` process per open project, on a free localhost port, with `--cwd` set to the
  project root so the agent works on the open project.
- Enable **Settings | Tools | FoxxyCode | Stop the process when the FoxxyCode tab is closed** to
  stop the backend when the tool window is closed or hidden and restart it on reopening. This is
  off by default. Like **Restart**, this checks for running turns and background tasks first.
  **Keep running** cancels the stop. On confirmation, the plugin closes the child process's
  stdin pipe to request orderly shutdown and allows five seconds before a forced stop.
  Saved sessions remain on disk.
- The bundled binary is a **full-feature build** (`http ui scheduler memory`), produced by the
  `foxxycodeGoBuild_*` Gradle tasks from the repo root.

## Install

The plugin is not on the JetBrains Marketplace. It ships from **its own plugin repository**, which
is a single URL the IDE polls — so it installs and updates itself like any marketplace plugin.

In **Settings | Plugins | ⚙ | Manage Plugin Repositories | +**, add:

```text
https://hijera.github.io/foxxy-agent/updatePlugins.xml
```

Then open the **Marketplace** tab, search for **FoxxyCode**, and install. From that point the IDE
offers every new release on its own; the URL always points at the latest one.

The same document is attached to each release, so this address works as well:

```text
https://github.com/hijera/foxxy-agent/releases/latest/download/updatePlugins.xml
```

To pin a specific version instead, download `foxxycode-intellij-<version>.zip` from
[Releases](https://github.com/hijera/foxxy-agent/releases) and use **Install Plugin from Disk…**.

How the repository is published — and how to roll it back — is in
[docs/contributing/release-setup.md](../../docs/contributing/release-setup.md#5-intellij-plugin-repository-automatic-updates).

## Requirements

- An IntelliJ-platform IDE, **build 222 (2022.2) or newer** (no upper bound), running on a JetBrains
  Runtime with JCEF (the default). Without JCEF the plugin falls back to "Open in browser".
- The plugin compiles against the 2022.2.1 SDK with **Java 17** bytecode (Gradle IntelliJ Plugin 1.x).
- **Build prerequisites (host machine):** Go (per the root `go.mod`), Node.js with npm, and a
  **JDK 17** for Gradle. These are required for `buildPlugin` / `runIde` because the foxxycode binary
  and its embedded SPA are built locally during plugin assembly.

## Build & run

### From the repo root (Linux/CI)

```sh
make intellij-build       # -> editors/intellij/build/distributions/foxxycode-intellij-<version>.zip
make intellij-run         # dev sandbox IDE (host-platform binary only)
```

`make intellij-build` runs the **production** build: it cross-compiles the foxxycode binary for every
desktop target and bundles them all into a single, install-anywhere plugin zip.

### From this directory (Windows dev)

This machine may only have JDK 8 on `PATH`; a JetBrains Runtime 17 ships with installed IDEs. Use it
as `JAVA_HOME` for Gradle. PowerShell:

```powershell
$env:JAVA_HOME = "C:\Program Files\JetBrains\PyCharm Community Edition 2023.3.2\jbr"
.\gradlew.bat runIde                          # sandbox IDE with the plugin (host binary only)
.\gradlew.bat buildPlugin -Pproduction=true   # full cross-platform plugin zip
```

The build runs these foxxycode-related Gradle tasks:

- `foxxycodeNpmInstall` — `npm install` in `external/ui`.
- `foxxycodeUiBuild` — `npm run build:go` (vite build + Chromium 104 compat check + sync to `go:embed`).
- `foxxycodeGoBuild_<os>_<arch>` — `GOOS/GOARCH go build -tags "http ui scheduler memory"` per target.
- `coddyFrontendExtension` — the `coddy-ui/foxxycode-intellij.zip` compatibility package for Coddy.

Binaries are placed under `<plugin>/foxxycode-bin/<os>-<arch>/foxxycode[.exe]` inside the plugin distribution
and resolved at runtime by `FoxxyCodeBinaryResolver` for the running IDE's platform. Without
`-Pproduction`, only the host target is built (fast local loop).

Install the built zip via **Settings | Plugins | ⚙ | Install Plugin from Disk…** (for a released
build, prefer the plugin repository above — it keeps updating itself).

> **Gradle distribution.** The first build downloads Gradle 8.10.2 and the IntelliJ IDEA 2022.2.1 SDK,
> then caches both. Easiest alternative: open `editors/intellij/` in IntelliJ IDEA as a Gradle
> project — the IDE provides Gradle and a JDK.

### First-run UI regression

Use an unlocked desktop with ports 8580–8582 free. From this directory, start
`./gradlew runIdeForUiTests -PuiEmptyProfile`. Once the project opens, leave the panel
untouched and run `./gradlew uiTest -PuiEmptyProfile` in a second terminal.
On Windows use `.\gradlew.bat` for both commands.

The test closes the welcome dialog, adds NeuralDeep through the provider picker,
sends a message, restarts the server from the toolbar and sends a second message.
A local HTTP server checks the fake key and serves the catalog and both replies.
No provider account is needed. The regular UI suite keeps its preconfigured provider.

Close the sandbox with `./gradlew uiConsole "-PuiScript=uitest-scripts/exit.uiscript"`.
Start a new sandbox for each run to get a fresh home under `build/`.

## Using the plugin

### Onboarding

The first time you open the **FoxxyCode** tool window, a multi-step welcome wizard explains where to click (panel location, API key, composer, inline diffs, toolbar). Re-open it anytime via **Tools → Show FoxxyCode Welcome**. If JCEF is unavailable, a text fallback is shown instead.

1. Open the **FoxxyCode** tool window (right side). The plugin starts the bundled `foxxycode http` and
   shows the embedded UI.
2. In the UI's **Settings**, set a provider API key (or define `OPENAI_API_KEY` in the environment
   before launching the IDE), then chat, schedule jobs, browse skills, use plan mode, etc.

### Review changes in the editor

Applied edits appear with native editor inlays above each changed block. The inlays use compact buttons with a checkmark for Accept and an undo arrow for Reject, tinted for the active editor color scheme. Hovering over a button highlights it and shows a hand cursor. **Accept** keeps the block and clears its review marker. **Reject** restores that block through a normal editor command, with Undo available. **Show diff** opens the full native comparison. A deleted file or a snapshot that differs from the editor opens directly in the comparison when selected in **Edits**. A proposed edit still asks for permission to run the tool.

Reconfigure anytime in **Settings | Tools | FoxxyCode**: optional binary path override (leave empty to
use the bundled foxxycode), host, port (0 = auto), FoxxyCode home, extra `foxxycode http` args, and **"Match
FoxxyCode UI theme to the IDE theme"**. Toolbar buttons: Restart, Reload, Open in Browser,
**Open DevTools**, Settings.

### Connection diagnostics

For startup and first-response delays, see [connection diagnostics](../../docs/intellij-connection-diagnostics.md).

### Language

The plugin UI (settings panel, first-run dialog, toolbar, notifications, native diff prompts) is
available in **English** and **Russian**. There is a single language switcher for the whole
application, in the embedded FoxxyCode web UI: **Settings → General → Language** (Auto / English /
Russian). It persists to the backend config (`ui.locale`); the plugin has no language dropdown of
its own.

- **Auto** — follows the JVM locale (`Locale.getDefault()`), which matches the IDE language on most
  JetBrains installations. On a Russian-locale system the plugin starts in Russian without any
  configuration.
- **English** / **Русский** — force a specific language regardless of the OS locale.

The plugin reads `ui.locale` from the backend on start and updates live when you flip the switcher
in the web UI (relayed over the JCEF `window.foxxycodeUi.onLocaleChange` bridge). Missing translation
keys fall back to English automatically.

### Troubleshooting

If the UI goes blank on an action, open **DevTools** (toolbar) to see the JS/network error;
uncaught errors are also shown as a red overlay at the bottom of the panel. The plugin polyfills
`crypto.randomUUID` for older embedded Chromium (JCEF < Chromium 92) — without it the foxxycode SPA
crashed to a blank page when creating a chat draft.

### Theme

By default the embedded UI follows the IDE theme: a light IDE LAF maps to foxxycode's `light` theme,
a dark LAF to `dark`. It is applied on the initial load via the `?theme=` URL parameter (no flash)
and updated live through `window.foxxycodeUi.setTheme(...)` whenever you switch the IDE theme
(see `FoxxyCodeThemeBridge` and `docs/contributing/intellij-embedding.md`). Uncheck *Match FoxxyCode UI theme to the IDE
theme* to instead use whatever theme you pick inside foxxycode's own **Appearance** settings.

## Layout

```
src/main/kotlin/dev/foxxycode/intellij/
  settings/FoxxyCodeSettings.kt        persisted settings (application level)
  settings/FoxxyCodeConfigurable.kt    Settings | Tools | FoxxyCode
  binary/Platform.kt               OS/arch → bundled foxxycode binary path
  binary/FoxxyCodeBinaryResolver.kt    resolve (bundled or override) + validate (rejects lean builds)
  process/PortUtil.kt              free-port picker
  process/FoxxyCodeProcessManager.kt   per-project process lifecycle + readiness
  ui/FoxxyCodeToolWindowFactory.kt     tool window
  ui/FoxxyCodeBrowserPanel.kt          JCEF browser + toolbar (+ fallbacks)
  ui/FoxxyCodeThemeBridge.kt           IDE LAF → foxxycodeUi theme bridging
  ui/WelcomeWizardDialog.kt        multi-step JCEF onboarding wizard
  ui/FoxxyCodeWelcomeAction.kt     Tools menu: re-open onboarding
  ui/FirstRunDialog.kt             first-run wrapper → WelcomeWizardDialog
  FoxxyCodeBundle.kt                   localized strings (en + ru)
  FoxxyCodeNotifications.kt            notification group
```
