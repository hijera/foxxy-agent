# Package audit

This snapshot covers all nine parts of [#189](https://github.com/hijera/foxxy-agent/issues/189)
at fork commit `9f8e24ebe`. To reproduce the counts from an earlier part, add
`--fork-base 9f8e24ebe` to the export command below.

Upstream `d20b67354531568777a1b759c83edf3a8195fa8b`. Paths use the FoxxyCode spelling. File counts include tests and all build tags.
Dependencies list direct imports within the upstream module, excluding tests. A dependency on upstream internal types requires a local integration boundary.

## Go packages

| Package | Mode | Upstream | Local | Patched | Fork only | Reason or dependencies |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| `cmd/docsgen` | command | 1 | 1 | 1 | 0 | Executable |
| `cmd/foxxycode` | command | 49 | 59 | 23 | 10 | Executable |
| `docs` | embed | 1 | 1 | 0 | 0 | Embeds branded assets |
| `editors/intellij` | extension | 0 | 4 | 0 | 4 | FoxxyCode only |
| `editors/intellij/updateplugins` | extension | 0 | 5 | 0 | 5 | FoxxyCode only |
| `editors/vscode` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |
| `external/cli` | coupled | 71 | 75 | 26 | 4 | external/cli/clipimage, external/cli/markup/xwindow, external/cli/tui, external/cli/xutil, external/scheduler, internal/acp, internal/agent, internal/bgtask, internal/config, internal/docs, internal/dryrun, internal/logger, internal/mcp, internal/mention, internal/permission, internal/platform, internal/remote, internal/rules, internal/session, internal/skills, internal/tools/shell, internal/version |
| `external/cli/clipimage` | coupled | 5 | 5 | 1 | 0 | external/cli/xutil, internal/platform |
| `external/cli/markup` | import | 8 | 0 | 0 | 0 | Pinned dependency |
| `external/cli/markup/xwindow` | branded | 4 | 4 | 0 | 0 | FoxxyCode window title and WM_CLASS |
| `external/cli/tui` | import | 18 | 0 | 0 | 0 | Pinned dependency |
| `external/cli/xutil` | import | 2 | 0 | 0 | 0 | Pinned dependency |
| `external/cli/xutil/xvfbtest` | coupled | 1 | 1 | 1 | 0 | external/cli/xutil, internal/platform |
| `external/gateway` | coupled | 9 | 11 | 0 | 2 | external/gateway/pachca, external/gateway/telegram, internal/agent, internal/config, internal/logger, internal/session |
| `external/gateway/access` | coupled | 3 | 3 | 1 | 0 | internal/config, internal/session |
| `external/gateway/pachca` | coupled | 13 | 13 | 7 | 0 | external/gateway/access, external/gateway/proxyutil, external/gateway/replyquote, external/gateway/sessionstore, internal/acp, internal/agent, internal/config, internal/session |
| `external/gateway/proxyutil` | coupled | 2 | 2 | 2 | 0 | internal/config |
| `external/gateway/replyquote` | import | 2 | 0 | 0 | 0 | Pinned dependency |
| `external/gateway/sessionstore` | coupled | 2 | 2 | 2 | 0 | internal/config, internal/session |
| `external/gateway/telegram` | coupled | 38 | 39 | 30 | 1 | external/gateway/access, external/gateway/proxyutil, external/gateway/replyquote, external/gateway/sessionstore, internal/acp, internal/agent, internal/config, internal/mcp, internal/session |
| `external/httpserver` | coupled | 186 | 267 | 98 | 81 | external/scheduler/service, external/ui, internal/acp, internal/agent, internal/bgtask, internal/canvas, internal/config, internal/configapi, internal/docs, internal/gitws, internal/hooks, internal/httpx, internal/linediff, internal/llm, internal/mcp, internal/permission, internal/plans, internal/platform, internal/prompts, internal/serve, internal/session, internal/skills, internal/subagents, internal/swarm, internal/textenc, internal/tools/todo, internal/version, internal/webauth |
| `external/memory` | coupled | 2 | 2 | 0 | 0 | external/memory/storage, external/memory/tools, internal/config, internal/subagents, internal/tooling |
| `external/memory/storage` | coupled | 2 | 2 | 0 | 0 | internal/config |
| `external/memory/tools` | coupled | 11 | 11 | 0 | 0 | external/memory/storage, internal/config, internal/llm, internal/tooling |
| `external/metrics` | coupled | 6 | 6 | 1 | 0 | internal/agent, internal/bgtask, internal/config, internal/httpx, internal/llm, internal/logger, internal/serve, internal/session, internal/swarm |
| `external/scheduler` | coupled | 5 | 5 | 0 | 0 | external/scheduler/daemon, internal/bgtask, internal/config, internal/session |
| `external/scheduler/daemon` | coupled | 9 | 9 | 3 | 0 | external/scheduler/service, external/scheduler/storage, internal/agent, internal/bgtask, internal/config, internal/logger, internal/session, internal/subagents |
| `external/scheduler/service` | coupled | 13 | 13 | 3 | 0 | external/scheduler/storage, internal/bgtask, internal/config, internal/mcp, internal/session, internal/subagents |
| `external/scheduler/storage` | coupled | 7 | 7 | 2 | 0 | internal/platform |
| `external/scheduler/tools` | coupled | 16 | 16 | 3 | 0 | external/scheduler/service, internal/config, internal/llm, internal/tooling |
| `external/swarm` | coupled | 28 | 29 | 4 | 1 | external/ui, internal/config, internal/configapi, internal/httpx, internal/netx, internal/swarm, internal/version |
| `external/ui` | embed | 36 | 54 | 8 | 18 | Embeds branded assets |
| `internal/acp` | internal | 8 | 8 | 4 | 0 | Go internal visibility |
| `internal/agent` | internal | 120 | 191 | 66 | 71 | Go internal visibility |
| `internal/autocomplete` | extension | 0 | 9 | 0 | 9 | FoxxyCode only |
| `internal/bgtask` | internal | 8 | 11 | 5 | 3 | Go internal visibility |
| `internal/brand` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/canvas` | internal | 15 | 15 | 0 | 0 | Go internal visibility |
| `internal/config` | internal | 91 | 118 | 49 | 27 | Go internal visibility |
| `internal/configapi` | internal | 3 | 3 | 1 | 0 | Go internal visibility |
| `internal/desktop` | extension | 0 | 7 | 0 | 7 | FoxxyCode only |
| `internal/desktop/icon` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/devinfake` | internal | 1 | 1 | 0 | 0 | Go internal visibility |
| `internal/docs` | internal | 8 | 8 | 6 | 0 | Go internal visibility |
| `internal/docsgen` | internal | 18 | 18 | 14 | 2 | Go internal visibility |
| `internal/dryrun` | internal | 6 | 6 | 5 | 0 | Go internal visibility |
| `internal/export` | extension | 0 | 24 | 0 | 24 | FoxxyCode only |
| `internal/forkguard` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/gitws` | internal | 13 | 16 | 12 | 3 | Go internal visibility |
| `internal/hooks` | internal | 9 | 9 | 1 | 0 | Go internal visibility |
| `internal/hooks/hooktest` | internal | 1 | 1 | 0 | 0 | Go internal visibility |
| `internal/httpx` | internal | 2 | 2 | 0 | 0 | Go internal visibility |
| `internal/idecopy` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/ideenv` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/idehost` | extension | 0 | 7 | 0 | 7 | FoxxyCode only |
| `internal/ideterm` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/jsoncanon` | internal | 2 | 2 | 1 | 0 | Go internal visibility |
| `internal/linediff` | internal | 4 | 4 | 0 | 0 | Go internal visibility |
| `internal/llm` | internal | 76 | 106 | 40 | 30 | Go internal visibility |
| `internal/logger` | internal | 7 | 9 | 5 | 2 | Go internal visibility |
| `internal/mcp` | internal | 14 | 23 | 12 | 9 | Go internal visibility |
| `internal/mcp/mcptest` | internal | 2 | 2 | 0 | 0 | Go internal visibility |
| `internal/mention` | internal | 7 | 7 | 3 | 0 | Go internal visibility |
| `internal/netx` | internal | 4 | 9 | 1 | 5 | Go internal visibility |
| `internal/netx/proxytest` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |
| `internal/pachcafake` | internal | 7 | 7 | 0 | 0 | Go internal visibility |
| `internal/permission` | internal | 7 | 8 | 3 | 1 | Go internal visibility |
| `internal/plans` | internal | 5 | 5 | 3 | 0 | Go internal visibility |
| `internal/platform` | internal | 40 | 59 | 12 | 20 | Go internal visibility |
| `internal/project` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/prompts` | internal | 4 | 9 | 3 | 5 | Go internal visibility |
| `internal/proxytest` | internal | 1 | 1 | 1 | 0 | Go internal visibility |
| `internal/remote` | internal | 28 | 31 | 8 | 3 | Go internal visibility |
| `internal/rules` | internal | 16 | 17 | 5 | 1 | Go internal visibility |
| `internal/serve` | internal | 20 | 20 | 8 | 0 | Go internal visibility |
| `internal/session` | internal | 160 | 203 | 88 | 47 | Go internal visibility |
| `internal/skills` | internal | 26 | 29 | 10 | 3 | Go internal visibility |
| `internal/subagents` | internal | 9 | 9 | 2 | 0 | Go internal visibility |
| `internal/svn` | extension | 0 | 6 | 0 | 6 | FoxxyCode only |
| `internal/svnws` | extension | 0 | 7 | 0 | 7 | FoxxyCode only |
| `internal/svnws/svntest` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |
| `internal/svnws/svntest/fakesvn` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |
| `internal/swarm` | internal | 9 | 9 | 2 | 0 | Go internal visibility |
| `internal/textenc` | internal | 6 | 7 | 4 | 1 | Go internal visibility |
| `internal/textutil` | extension | 0 | 2 | 0 | 2 | FoxxyCode only |
| `internal/tooling` | internal | 7 | 7 | 1 | 0 | Go internal visibility |
| `internal/tools` | internal | 46 | 55 | 9 | 9 | Go internal visibility |
| `internal/tools/browser` | extension | 0 | 45 | 0 | 45 | FoxxyCode only |
| `internal/tools/canvas` | internal | 2 | 2 | 0 | 0 | Go internal visibility |
| `internal/tools/fs` | internal | 25 | 30 | 11 | 5 | Go internal visibility |
| `internal/tools/preview` | internal | 5 | 5 | 2 | 0 | Go internal visibility |
| `internal/tools/shell` | internal | 11 | 15 | 5 | 4 | Go internal visibility |
| `internal/tools/ssh` | internal | 8 | 8 | 1 | 0 | Go internal visibility |
| `internal/tools/svn` | extension | 0 | 19 | 0 | 19 | FoxxyCode only |
| `internal/tools/todo` | internal | 15 | 15 | 0 | 0 | Go internal visibility |
| `internal/tools/web` | internal | 29 | 29 | 2 | 0 | Go internal visibility |
| `internal/update` | internal | 22 | 26 | 4 | 4 | Go internal visibility |
| `internal/version` | internal | 2 | 2 | 0 | 0 | Go internal visibility |
| `internal/webauth` | internal | 5 | 6 | 0 | 1 | Go internal visibility |
| `internal/webfs` | internal | 2 | 2 | 0 | 0 | Go internal visibility |
| `internal/workcopy` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |
| `scripts/brand` | extension | 0 | 1 | 0 | 1 | FoxxyCode only |

## npm manifests

Counts cover direct dependencies and development, peer and optional dependencies by name. Version ranges are compared as declared. The UI builds from source with its own manifest.

| Manifest | Ownership | Same | Version changes | Fork only | Upstream only |
| --- | --- | ---: | ---: | ---: | ---: |
| `.opencode/package.json` | shared | 0 | 0 | 0 | 0 |
| `editors/vscode/package.json` | extension | 0 | 0 | 9 | 0 |
| `external/ui/package.json` | shared | 23 | 1 | 1 | 0 |
| `site/package.json` | extension | 0 | 0 | 11 | 0 |

## File ownership

Go and UI sources after path and brand normalization. This includes tests. A patch is a textual difference and may include formatting changes.

- Imported — 30
- Unchanged — 1131
- Patches — 1047
- Extensions — 703
- Omitted — 17

Run `python scripts/upstream.py packages --upstream d20b67354531568777a1b759c83edf3a8195fa8b --export build/overlay` for the per-file inventory, dependency names, fork sources and shared source diff.
See [UPSTREAM_SYNC.md](UPSTREAM_SYNC.md) for the update procedure.
