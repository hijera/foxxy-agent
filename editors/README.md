# Editor integrations

Thin editor clients that embed the **foxxycode** agent's web UI. Both follow the same contract, so the
build tooling and the bundled binaries are shared in spirit:

```
editor windows ──webviews/tool windows──▶ foxxycode web UI ──http──▶ foxxycode serve (shared mode)
     window A: ?cwd=/work/one                                        127.0.0.1:12345
     window B: ?cwd=/work/two                                        --home = ~/.foxxycode
```

Each client:

1. Ships a **full-feature** `foxxycode` binary (`http ui scheduler memory`) bundled per desktop target,
   cross-compiled from the repo root (`./cmd/foxxycode/`).
2. Resolves the binary for the running OS/arch. With **Shared Server** on (the default), it attaches to
   `foxxycode serve` on `127.0.0.1:12345`, starting the background daemon if needed; closing an editor
   window leaves the shared daemon running. With the setting off, it starts a separate `foxxycode http`
   on a free port instead.
3. Adds `?cwd=<project-root>` to the SPA URL. The SPA forwards it as `X-FoxxyCode-Workspace`, so sessions,
   last-session restore, project catalogs, IDE state and diff events stay with their own window even on
   the shared backend.
4. Re-uses the entire foxxycode SPA — nothing is re-implemented natively.

## Clients

| Dir                | Status      | Packaging                                                        |
| ------------------ | ----------- | --------------------------------------------------------------- |
| [`intellij/`](intellij) | Implemented | One cross-platform plugin zip; `foxxycode-bin/<os>-<arch>/foxxycode[.exe]`. Built via `make intellij-build`. |
| [`vscode/`](vscode)     | Implemented | **Universal VSIX** (default; all targets bundled — `make vscode-package`) **or** platform-specific VSIX per target (`make vscode-package-target TARGET=… VSCE_TARGET=…`). |

## Shared binary layout

Both clients expect the bundled binary under `foxxycode-bin/<goos>-<goarch>/foxxycode[.exe]`, where the
targets mirror `.github/workflows/release-binaries.yaml`:
`linux-amd64, linux-arm64, darwin-amd64, darwin-arm64, windows-amd64`.

The cross-compile is a plain `GOOS=<os> GOARCH=<arch> CGO_ENABLED=0 go build -tags "http ui
scheduler memory" ./cmd/foxxycode/`. The IntelliJ plugin drives this from Gradle; the VSCode extension
will drive the same command from its build script (see `vscode/README.md`). There is no separate Go
source tree — the repo root is the single source of truth.
