# Configuration Reference

This page is the narrative guide. Two companion artifacts cover the full key list:

- **[config.yaml reference](../reference/config.md)** - field-by-field tables: type, default, env-var fallback, required/optional, examples.
- **[config.schema.json](../config.schema.json)** - JSON Schema (draft-07) for editor autocomplete and validation, published at **https://hijera.github.io/foxxy-agent/config.schema.json** so an editor resolves it without a checkout, and embedded into the binary (from `internal/config/config.schema.json`, which `make site-schema` republishes here) so `foxxycode -t` checks a file against the same document (see [Checking the file from the command line](#checking-the-file-from-the-command-line)). Any editor with a YAML language server (VS Code YAML extension, Zed, Neovim, Helix) validates keys and values as you type once the file carries this header line:

```yaml
# yaml-language-server: $schema=https://hijera.github.io/foxxy-agent/config.schema.json
```

**FoxxyCode writes that line itself.** Every save that rewrites `config.yaml` - the settings screen (`PUT /foxxycode/config`), a skill source, a provider login, the agent's own `config_set` / `config_commit` - adds the header when the file has none, and leaves a `$schema` you chose yourself (a pinned tag, a local path) alone. The same saves keep your comments, including commented-out keys, the order the keys are already in and the way you wrote every value they do not change (see [Environment variable references](#environment-variable-references)). A save writes the keys the file already has plus whatever actually differs from the built-in defaults - optional fields that were never set are left out entirely rather than written as `null`, so a file that keeps whole sections commented out stays that way, and a provider or a model entry keeps only the fields it named. JetBrains IDEs do not read the header; if `config.yaml` is not validated there, map the same URL by hand under **Settings - Languages & Frameworks - Schemas and DTDs - JSON Schema Mappings**. VS Code can be told the same thing without touching the file:

```json
"yaml.schemas": { "https://hijera.github.io/foxxy-agent/config.schema.json": ["**/.foxxycode/config.yaml"] }
```

The schema is kept in sync with the Go config structs by `TestDocsConfigSchemaMatchesStructs` (`internal/config/docs_schema_test.go`); CI fails when a config field is added or renamed without updating the schema.

That URL is GitHub Pages serving this repository's `docs/` folder from `main`, so the
file above **is** the published schema - there is no second copy to keep current. The
**Website** workflow deploys it after a merge reaches `main` (or on manual dispatch), and the schema sets
`"additionalProperties": false`: a renamed or removed key marks configs already on
disk as invalid the moment it goes live. Land such a change with, or after, the
release that understands the new key - never before it.

## Config File Location and Paths

Resolved locations use environment variables and flags (see README). In short:

- **`FOXXYCODE_HOME`** - agent state directory. Default **`~/.foxxycode`**. Holds `config.yaml`, `sessions/`, `skills/`, managed provider credentials under `providers/`, and **`scheduler/`** when using the optional cron scheduler.
- **`FOXXYCODE_CWD`** - default filesystem cwd when `session/new` sends an empty `cwd`. Default is the process working directory at startup. Same meaning as the **`--cwd`** flag when set.
- **`FOXXYCODE_CONFIG`** - explicit path to `config.yaml`. Same as **`--config`**.
- **`CODEX_HOME`** - Codex CLI state directory read by a **`type: codex`** provider when no FoxxyCode-managed credential exists: the only codex row, or the row named **`codex`** among several ([Several profiles of one provider type](#several-profiles-of-one-provider-type)). Default **`~/.codex`**.
- **`FOXXYCODE_CODEX_BASE_URL`** - override for the Codex backend endpoint (default **`https://chatgpt.com/backend-api/codex`**). Process-level on purpose: **`api_base`** stays ignored for **`type: codex`**, so a settings document cannot redirect a ChatGPT OAuth token. Used by the executable specs and by self-hosted Codex gateways.
- **`FOXXYCODE_DEVIN_CLI_CREDENTIALS`** - the Devin CLI **`credentials.toml`** read by **`type: devin`** providers when no FoxxyCode-managed login exists. Default **`~/.local/share/devin/credentials.toml`** (or under **`$XDG_DATA_HOME`**). **`FOXXYCODE_DEVIN_API_SERVER_URL`**, **`FOXXYCODE_DEVIN_WEBAPP_URL`** and **`FOXXYCODE_DEVIN_API_URL`** move the Devin endpoints for the whole process, for stands and tests; see [Devin](../features/devin.md).

If no **`--config`** is given, the loader uses **`$FOXXYCODE_HOME/config.yaml`** (default home **`~/.foxxycode`**). If that file is missing, it tries **`config.yaml`** in the process current working directory (**`$CWD`** at startup). If neither file exists, built-in defaults apply (no error).

When the primary file exists but is invalid (YAML parse or validation error), the loader automatically recovers from **`config.yaml.bak`** in the same directory (see **`internal/config/recovery.go`**). After every successful load the server writes **`config.yaml.bak`**. The HTTP **`PUT /foxxycode/config`** route (see **`docs/reference/http-api.md`**) also snapshots the current file to **`config.yaml.bak`** before overwriting, so a failed reload can be rolled back.

The file holds provider keys and tokens, so FoxxyCode writes `config.yaml`, its backups and `mcp.json` readable by their owner only (mode `0600`), whatever mode the file had before. A file created by hand or by an older version keeps its mode until FoxxyCode saves it; `foxxycode -t` warns while other users of the machine can read it, and `chmod 600 ~/.foxxycode/config.yaml ~/.foxxycode/config.yaml.bak` closes it at once.

The `foxxycode acp` subcommand also accepts **`--home`** (override `FOXXYCODE_HOME`), **`--sessions-dir`**, and **`--session-id`**. Optional **`sessions.dir`** in the YAML overrides the sessions root when **`--sessions-dir`** is not set (default **`$FOXXYCODE_HOME/sessions`**).

## Checking the file from the command line

These entry points take `-t` (long form `--test-config`): bare `foxxycode -t`, `foxxycode cli -t`, `foxxycode acp -t`, `foxxycode http -t` (the server the editor plugins start) and `foxxycode serve -t`. The flag checks the file that command would load - `--config PATH` and `--home DIR` pick it exactly as they do for a start, `~/.foxxycode/.env` is loaded and `${VAR}` references are expanded first - and exits without starting anything. It never writes: the recovery from `config.yaml.bak` that a normal load performs on a broken file (see above) does not run, so the file you are told about is the file on disk. The flag works in every build, the lean one without the `cli` tag included.

The check has two stages. First the document is validated against the JSON Schema above, the same one editors use, embedded into the binary. This is what catches the mistakes the loader accepts silently: `config.yaml` is decoded leniently, so an unknown or misspelled key (`enbaled` for `enable`) is ignored rather than rejected, and a value of the wrong shape, a value outside an enum or a range, a missing required key or a duplicate key surfaces later as odd behaviour. Then the loader's own rules run on the parsed document: a model naming a provider that does not exist, a `file` output without `logger.file`, `agent.model` missing from `models`. Every problem is printed as `file:line:column: what is wrong`, with an indented `fix:` line saying how to correct it and, where the schema has one, a `doc:` line carrying the field's description:

```text
$ foxxycode serve -t
/home/me/.foxxycode/config.yaml:13:3: httpserver.enbaled: unknown key "enbaled" (the loader ignores it, so it has no effect)
    fix: did you mean "enable"? keys allowed under httpserver: allow_insecure, auth_token, cors, enable, host, port, public_docs, remotes, stream_tickets_only
    doc: Serve the HTTP API (and the embedded SPA) in this process. Omitted means true; set false on a node that only polls a messenger or relays a swarm.
/home/me/.foxxycode/config.yaml:16:10: logger.level: "verbose" is not an allowed value
    fix: use one of debug, info, warn, warning, error
    doc: Minimum severity written to the configured outputs ("warning" is accepted as an alias of "warn").
/home/me/.foxxycode/config.yaml:18:11: warning: subagents.enable: "yes" is read as the boolean true, but the schema and editors expect true or false
    fix: write enable: true (true or false, unquoted)
/home/me/.foxxycode/config.yaml: 2 errors, 1 warning
config test failed
```

The exit status is 1 when the file has errors and 0 otherwise, so the flag fits a deploy script right before `foxxycode serve restart`. Warnings (marked `warning:`) never fail the check: they flag spellings the loader still reads but the schema and editors reject - `yes` for a boolean, `40.0` for an integer, the old `enabled` for `enable` - a file without the `# yaml-language-server:` header, and a setting the provider never sends: `max_tokens` on a model served by a `codex` provider bounds nothing, because the Codex backend takes no output cap. The loader keeps accepting that one, since the settings form seeds `max_tokens` on every model row it adds, and `foxxycode serve` names it in a warning at startup. A missing file is an error, since the flag exists to check the file a start would use. Values under secret-shaped keys (`api_key`, `auth_token`, `pairing_tokens`) are never echoed in a message.

A file that does not parse at all is placed differently from one whose values are merely wrong. The parser reports the line the block it was reading began on, which in a file with a header of comments is a blank line far above the mistake, so the check re-reads the file to find the line whose arrival stops it parsing and reports that one instead. A start prints the same line, so `foxxycode -t` and `foxxycode serve` send you to the same place.

What an editor leaves in the file is not part of the configuration. A file written on Windows ends its lines with a carriage return and a line feed and may carry a byte order mark in front of the first one; both are dropped on the way in, so the `# yaml-language-server:` header behind a mark is still found and a finding still names the line the editor shows, and a save puts the file's own line endings back. A file saved as UTF-16 - Notepad's "Unicode", and what a `>` redirect writes in Windows PowerShell 5.1 - is decoded on the way in too; the check names it in a warning, because a save from the settings screen writes the file back as UTF-8.

Every on/off switch is spelled `enable` (`httpserver.enable`, `memory.enable`, `gateways.telegram.enable`, `compaction.enable`, ...), the way [foxxy-agent](https://github.com/hijera/foxxy-agent) spells it, so a configuration written for either agent is read by the other. FoxxyCode called the key `enabled` until 0.3.x, and a file that still says so keeps working: the loader takes `enabled` as `enable` in every section that has the switch, and `config_get` answers for the `enable` path either way. The check names each old key in a warning, because the schema marks it deprecated and editors offer only `enable`; when a section sets both, `enable` wins and the `enabled` line has no effect. Loading never rewrites the file: the next write - a save from the settings screen, a `config_commit`, `foxxycode serve set-password` - renders the key as `enable`, with the comment that stood above it. A key called `enabled` that is not a switch, such as a swarm label, keeps its name.

## Dry run: probing what the file points at

`--dry-run` looks at the world the file describes, after the same check `--test-config` performs. Every command that takes `-t` takes it too: `foxxycode --dry-run`, `foxxycode cli --dry-run`, `foxxycode acp --dry-run`, `foxxycode http --dry-run`, `foxxycode serve --dry-run`, with `--config` and `--home` selecting the file as for a start. The static check runs first, and a file with errors stops there - probing what a broken file names would only bury the first mistake under its consequences. When the file is clean, the configuration is loaded without side effects (no `config.yaml.bak` written or restored) and probed:

- **memory** - `memory.additional_prompt` longer than `memory.additional_prompt_max_chars` is a warning at the key: the memory subagent reads the cut text;
- **paths** - `sessions.dir`, `logger.file`, `memory.dir` and the scheduler's jobs folder are fine when missing as long as they can be created (the process makes them at start), and an error when a regular file stands in the way; `prompts.dir` has to exist, and a template missing from it is a warning; `skills.dirs`, `subagents.dirs` and `hooks.files` entries you wrote are warnings when missing, while absent defaults stay quiet; a hook file that exists has to parse; an `instructions.files` entry is a warning when its file does not exist, cannot be read, is a folder or is empty, except a relative or `${CWD}` one missing from the workspace the check runs in, which is skipped (another workspace may carry it); `swarm.tls` must load and every `dial.ca_file` must hold a certificate;
- **LLM providers** - each provider is asked for its model list, which exercises the address, the proxy and the credential in one request (`foxxycode providers login` credentials included); a provider aimed at a vendor's official endpoint with nothing to present is reported without a request. Every `models[]` entry is then checked against that list: a model the server does not name is a warning, since some servers serve more than they list. A `max_tokens` on a `codex` model is a warning whatever the provider answers, since no request carries it;
- **MCP servers** of `~/.foxxycode/mcp.json` - the executable of a stdio server is resolved in `PATH` the way the spawn would, without spawning it; a remote server is asked for any HTTP answer, with its headers. Project-local `.foxxycode/mcp.json` declarations are not contacted: they sit behind the workspace trust gate;
- **Telegram** - when `gateways.telegram.enable` is true the token is checked against the Bot API (`getMe`), through `gateways.telegram.proxy` when set; the report names the bot;
- **remotes** - each `httpserver.remotes[]` URL is asked for an answer (a warning when down, since it is used only on request), and the `--remote` target of a console or `acp` run has to accept the token;
- **listen addresses** - `foxxycode http` and `foxxycode serve` bind every listener the configuration and typed flags enable once and release it, resolving the subsystems as a start would (a surface this binary was not built with is an error, not a silent skip). The HTTP listener follows `-H`/`-P`, then `httpserver.host`/`httpserver.port`; the `http` alias enables it by default. A port another process holds is named together with the line that set it;
- **swarm** - with either `foxxycode http` or `foxxycode serve`, the relays in `swarm.join` and the upstreams a relay mounts are reached through their dial settings.

On its own the flag is quiet: it prints the problems - each `warning` and `error` with the place in the file and the fix - and one status line at the end, so a healthy setup answers with that line alone and a deploy script has one thing to read:

```text
$ foxxycode --dry-run
dry run: 0 errors, 0 warnings, 4 ok
```

When something is off, the problems come first and the status line still closes the report; the exit status is 1 and the last line says `dry run failed`:

```text
$ foxxycode --dry-run
warning  skills.dirs[0]: /home/me/.foxxycode/skills does not exist
         at /home/me/.foxxycode/config.yaml:22:10
         fix: create it or remove the entry; a ${CWD} entry is resolved per session, so a folder missing here may exist in another workspace
warning  skills.dirs[1]: /opt/team-skills does not exist
         at /home/me/.foxxycode/config.yaml:22:34
         fix: create it or remove the entry; a ${CWD} entry is resolved per session, so a folder missing here may exist in another workspace
error    mcp.json[tickets]: command "ticket-mcp" not found in PATH
         fix: install it or write an absolute path as the command of tickets in /home/me/.foxxycode/mcp.json
warning  models[local/llama-4]: not in the model list of provider local (the server may still serve it)
         at /home/me/.foxxycode/config.yaml:11:5
         fix: check the model id; the provider lists gpt-oss-20b, qwen3.6-35b
error    providers[gpu]: cannot reach http://127.0.0.1:18732/v1: dial tcp 127.0.0.1:18732: connect: connection refused
         at /home/me/.foxxycode/config.yaml:6:5
         fix: check api_base and that the server is running
dry run: 2 errors, 3 warnings, 4 ok
dry run failed
```

Add `--test-config` to see the whole picture: the config check report first (the same one `-t` prints, `valid` included), then every probe, the ones that passed too, so the report shows what was actually tried and against which address:

```text
$ foxxycode --dry-run --test-config
/home/me/.foxxycode/config.yaml: valid
ok       sessions.dir: /home/me/.foxxycode/sessions will be created at first start
warning  skills.dirs[0]: /home/me/.foxxycode/skills does not exist
         at /home/me/.foxxycode/config.yaml:22:10
         fix: create it or remove the entry; a ${CWD} entry is resolved per session, so a folder missing here may exist in another workspace
warning  skills.dirs[1]: /opt/team-skills does not exist
         at /home/me/.foxxycode/config.yaml:22:34
         fix: create it or remove the entry; a ${CWD} entry is resolved per session, so a folder missing here may exist in another workspace
ok       mcp.json[context7]: command "npx" resolves to /usr/bin/npx
error    mcp.json[tickets]: command "ticket-mcp" not found in PATH
         fix: install it or write an absolute path as the command of tickets in /home/me/.foxxycode/mcp.json
ok       providers[local]: openai at http://127.0.0.1:18731/v1 lists 2 models
         at /home/me/.foxxycode/config.yaml:3:5
ok       models[local/qwen3.6-35b]: listed by provider local
warning  models[local/llama-4]: not in the model list of provider local (the server may still serve it)
         at /home/me/.foxxycode/config.yaml:11:5
         fix: check the model id; the provider lists gpt-oss-20b, qwen3.6-35b
error    providers[gpu]: cannot reach http://127.0.0.1:18732/v1: dial tcp 127.0.0.1:18732: connect: connection refused
         at /home/me/.foxxycode/config.yaml:6:5
         fix: check api_base and that the server is running
skipped  models[gpu/qwen3.6-35b]: provider gpu failed
dry run: 2 errors, 3 warnings, 4 ok
dry run failed
```

`ok` and `skipped` lines carry no fix; a `warning` never fails the run; an `error` does. A file that fails the static check is always shown, whichever flags were given: nothing else can be probed until it is fixed. Network probes run concurrently and each is bounded to ten seconds, so a dead server costs one wait, not one per model. Secrets are not echoed: a Telegram token is masked in any error text and a provider key is never printed. `FOXXYCODE_TELEGRAM_API_BASE` points the Telegram probe, and the bot itself, at another Bot API origin: a self-hosted server, or the offline stand of [tgfake](../contributing/tgfake.md).

## Full Configuration Schema

Agent name, title, and build version are not configurable here. They are fixed in the binary and reported during ACP `initialize` (`internal/acp` and `internal/version`).

```yaml
# LLM backends (Go: []config.ProviderConfig, internal/config/providers.go)
# Each providers[].name must match ^[a-zA-Z][a-zA-Z0-9_-]*$ (ASCII letter first, then letters, digits, hyphen, underscore).
# api_key may be a literal, "${ENV}" expanded when the file loads, or empty to read NAME_API_KEY at LLM call time
# (NAME is the provider name in uppercase with hyphens mapped to underscores, for example rpa -> RPA_API_KEY).
# api_key_command (optional): when api_key is empty, this command is run via the detected host shell and its trimmed stdout is
# used as the key (credential helper, like git/docker helpers or AWS credential_process). It lets a provider fetch
# short-lived or login-issued keys without storing a static secret. On failure resolution falls back to NAME_API_KEY.
# Resolution order: literal api_key -> api_key_command stdout -> NAME_API_KEY env.
# A codex row reads none of the three and runs no helper: it signs in with ChatGPT (foxxycode providers login).
providers:
  - name: "openai"
    type: "openai"
    api_key: "${OPENAI_API_KEY}"
    # api_base: ""                    # optional override for OpenAI-compatible base URL
    # api_key_command: "my-cli print-token"  # host shell: pwsh/powershell/cmd on Windows; bash/sh elsewhere
    # proxy: none                     # inherit (default), none, or a proxy URL
    # timeout_ms: 300000               # optional bound on each LLM request incl. streamed read (0 = no client timeout)

  - name: "anthropic"
    type: "anthropic"
    api_key: "${ANTHROPIC_API_KEY}"

  - name: "local"
    type: "openai"
    api_base: "http://localhost:11434/v1"
    api_key: "~"

  - name: "deepseek"
    type: "openai"
    api_base: "https://api.deepseek.com/v1"
    api_key: "${DEEPSEEK_API_KEY}"

  # Use Sign In with ChatGPT in the bundled UI. Tokens are stored under
  # $FOXXYCODE_HOME/providers/codex/, not in config.yaml.
  - name: "codex"
    type: "codex"

  # `foxxycode providers login devin` signs in through the browser, or
  # --devin-cli reuses the Devin CLI login. The token is stored under
  # $FOXXYCODE_HOME/providers/devin/ rather than in config.yaml.
  - name: "devin"
    type: "devin"

# Logical models (Go: []config.ModelEntry, internal/config/models.go).
# Each model value is "provider_name/api_model_id". The first path segment must match providers[].name.
# The same string is the ACP model selector and agent.model default.
models:
  - model: "openai/gpt-4o"
    max_tokens: 8192
    temperature: 0.2
    multimodal: true              # accepts images/files; UI shows file attachment button

  - model: "anthropic/claude-3-5-sonnet-20241022"
    max_tokens: 8192
    temperature: 0.2
    multimodal: true

  - model: "openai/gpt-5"
    max_tokens: 8192
    reasoning_default: medium     # level pre-selected for new chats (composer reasoning selector)
    # reasoning_levels: [low, high]  # optional override of offered levels; [] hides the selector
    # allow_reasoning_off: true       # optional: add Off only after verifying this deployment honours the disable-reasoning request

  - model: "local/qwen2.5-coder:14b"
    max_tokens: 4096
    temperature: 0.1

  - model: "deepseek/deepseek-coder-v2"
    max_tokens: 8192
    temperature: 0.1

  - model: "codex/gpt-5.6-sol"
    max_tokens: 8192

  - model: "devin/claude-sonnet-5"
    reasoning_levels: [low, medium, high, xhigh, max]
    reasoning_default: medium

  - model: "local/qwen3.6-35b"
    max_tokens: 4096
    max_context_tokens: 49152     # a small window: offer only the tools a coding session calls
    toolset: coding               # a preset of toolsets below; a session can pick another with /toolset

# Named presets of the tools a session is offered (see "Toolsets" below)
toolsets:
  - name: coding
    tools: [read, write, edit, apply_patch, glob, grep, print_tree, keep_result, run_command,
            background_output, background_wait, background_stop, compact_context]
    # disallowed_tools: [ssh_run_command, http_request]  # removes names after tools; alone it keeps the rest

# ReAct loop settings (Go: config.Agent, internal/config/agent.go)
agent:
  model: "openai/gpt-4o"        # optional default LLM until the client overrides per session;
                               # unset, interactive surfaces pick a model per session, while
                               # foxxycode -p / foxxycode acp / API calls without a model report "no model configured"
  # queue_mode: steer          # what Enter does with a message written while a turn runs:
                               # steer joins the running turn at its next step, after_turn
                               # starts a prompt of its own after the answer. Unset (the
                               # default), the browser and the console ask on the first such
                               # message; Tab sends the other way for one submission.
  max_turns: 165               # ReAct iterations per prompt, unanswered retries and continuations excluded; 0 explicitly disables the limit
  llm_retry_max: 10             # shared per-step budget: transport, no-answer and output-limit recoveries
                               # (default 10; 0 disables these retries, not separately configured continuations)
  llm_retry_base_ms: 1000      # initial backoff between LLM retries; a server-provided
                               # pause (Retry-After-Ms / Retry-After headers, "Limit resets
                               # at" / "retry in Ns" body phrases) overrides the backoff,
                               # capped at 60s
  llm_min_interval_ms: 0       # min gap between consecutive LLM calls, retries included; e.g. 12000 on strict free tiers
  llm_first_token_timeout_ms: 90000  # cancel a silent streamed LLM call after this long (0 disables the guard);
                                     # a reasoning model given a large tool result can need most of it
  llm_stream_idle_timeout_ms: 300000 # cut a stream that has already delivered something but stopped sending
                               # data (0 disables); keep-alive comments do not count, and the old name
                               # llm_stall_timeout_ms is still read. The partial answer is kept
  llm_continue: true           # ...and the model asked to carry on from it (off: the turn ends at the cut)
  llm_continue_max: 3          # continuations per turn before it ends with a notice (0 = end at the first cut)
  llm_continue_stall_delays_ms: [0]  # pause before each continuation after a stall; the last entry repeats
  llm_continue_error_delays_ms: [5000, 20000]  # ...and after a 5xx or a stream that dropped mid-answer
  llm_continue_retry_after_max_ms: 120000      # a longer Retry-After is honoured up to this (0 ignores it)
  llm_stall_retry: true        # wait and re-issue a call that failed without producing output
                               # (silence, unexpected EOF, Client.Timeout, 5xx); a refused 4xx is not retried
  llm_stall_retry_delays_ms: [60000, 180000, 300000]  # pause before each retry; the last entry
                               # repeats, so this is 1min, 3min, then every 5min
  llm_stall_retry_max_wait_ms: 3600000  # total time spent waiting between retries before giving up (0 = unbounded)
  loop_guard: true             # stop a response that repeats itself, and a tool called over and over with identical args
  loop_tool_repeat_limit: 2    # identical calls in successive ReAct responses before the guard steps in (0 disables)
  loop_stream_repeat_cycles: 5 # identical output cycles in one stream before it is cut (0 disables)
  loop_tool_cycle_repeats: 3   # repeats of the same sequence of calls before intervening (0 disables)
  loop_nudge_max: 1            # nudges before the guard acts on a loop
  loop_stuck_action: quarantine # then: block the looping calls and finish the turn, or "stop" it

# System prompt templates
prompts:
  # Empty dir = use embedded defaults. Otherwise a directory containing the files named below.
  #
  # Go text/template data. Fields in internal/prompts/loader.go. YAML shape is config.Prompts in internal/config/prompts.go.
  #   {{.CWD}}      - session working directory
  #   {{.Tools}}    - markdown list of tool names and short descriptions for the current mode
  #   {{.Skills}}   - markdown block for active skills (omit section when empty via {{if .Skills}})
  #   {{.Rules}}    - the AGENTS.md and DESIGN.md of the agent home and of the workspace, then the always-on rules
  #   {{.Instructions}} - the files of instructions.files. A template that prints neither block still gets the
  #                   documents and those files: in {{.Instructions}} when it has it, otherwise appended after it
  #   {{.TodoList}} - current session todo checklist as markdown lines (empty until foxxycode todo tools update state)
  #   {{.Memory}}   - session notes. The memory subagent's report is not rendered here: it travels in the <turn_context> block
  #   {{.UTCNow}}   - date and time in UTC (RFC3339), refreshed whenever the system prompt is rendered
  #
  # Built-in templates order: Tools, Skills, Memory (session notes).
  # They deliberately render neither {{.TodoList}} nor {{.UTCNow}}: both move between the steps of a
  # turn, and the system prompt is what the provider's prompt cache keys the whole conversation on.
  # FoxxyCode sends the clock and the checklist after the history instead, in a <turn_context> block,
  # and a rule a tool call activates rides in that call's result. Your own template may still render them, at the cost of that cache.
  # See docs/contributing/react-agent.md (The turn context block).
  dir: ""
  agent_prompt: "agent.md"     # optional; default agent.md
  plan_prompt: "plan.md"       # optional; default plan.md
  docs_prompt: "docs.md"       # optional; default docs.md
  ask_prompt: "ask.md"         # optional; default ask.md
  # Debug has no configurable key: base debug.md, with debug.<variant>.md tried first.
  # Per-provider prompts: when enabled (default), each mode can pick a prompt
  # tuned to the active model, resolved most-specific first:
  #   <mode>.<model-slug>.md  per-model. The configured model-list slug resolves first
  #                           (openai/gpt-4o -> openai-gpt-4o), then the provider-neutral
  #                           API-model slug (local/gpt-oss-20b -> gpt-oss-20b)
  #   <mode>.<family>.md      per-family (anthropic, openai, gemini, gpt-oss, qwen,
  #                           gemma, kimi, deepseek, neuraldeep); family defaults are built in.
  #                           Kimi and Moonshot model IDs select the kimi family through
  #                           both NeuralDeep and OpenAI-compatible providers.
  #                           DeepSeek model IDs select the deepseek family first,
  #                           through NeuralDeep and OpenAI-compatible providers.
  #                           If a DeepSeek template or section is absent, the
  #                           loader tries the next family in the chain (the
  #                           serving provider's own: neuraldeep, openai, or
  #                           anthropic; for distill IDs such as
  #                           deepseek-r1-distill-qwen-*, the distilled base
  #                           family) before using the shared default.
  #                           Prompt selection does not imply reasoning support:
  #                           Kimi-K2-Instruct (including -0905) and moonshot-v1
  #                           use Kimi guidance without auto-detected reasoning levels
  #   <mode>.md               shared fallback
  # Place custom variants in dir. Set enable: false to always use the shared prompt.
  per_provider:
    enable: true

# Session bundle storage (Go: config.Sessions, internal/config/sessions.go)
sessions:
  # Empty = default $FOXXYCODE_HOME/sessions. Supports ${FOXXYCODE_HOME} and ~ in path.
  dir: ""

# Context compaction (Go: config.Compaction, internal/config/compaction.go).
# Summarizes history older than the keep-recent boundary into one transcript row;
# later LLM prompts replay only the summary plus the kept tail. Trigger manually
# with the built-in /compact command (optional -m/--model <id> and -r/--reasoning <level>
# for that one summary, then optional trailing summarizer instructions)
# or automatically at threshold_percent of the model's context window
# (models[].max_context_tokens, else the window the provider reports, else 128000).
compaction:
  enable: true             # master switch (manual command and automation)
  auto_enable: true        # false disables only automatic compaction
  threshold_percent: 80    # auto-compact trigger, 1..100, a percent of the context window
  keep_recent_turns: 2     # last N user turns stay verbatim; 0 summarizes everything
  model: ""                # models[].model for the summarizer; empty = session model
  fallback_models: []      # tried in order when the summarizer above them fails; the session
                           # model is the last resort whether or not it is listed

# Optional long-term memory subagent (Go: config.MemoryConfig, internal/config/memory.go; logic in external/memory).
# Requires a binary built with -tags memory; enable at runtime with memory.enable.
memory:
  enable: false
  # Exact id from models[]. Used only for recall and persist tool-calling passes, not for the main assistant model.
  # Example: "rpa/gpt-oss:120b". Empty means fall back to agent.model / session override.
  model: ""
  dir: "" # long-term memory root; empty = $FOXXYCODE_HOME/memory. Supports ${FOXXYCODE_HOME} and ~ when set.
  wait_seconds: 20      # how long a turn waits for the report before its first model call; 0 never waits
  timeout_seconds: 300  # hard limit of one memory run
  keep_runs: 20         # finished memory runs kept per session in the Tasks panel; 0 keeps all
  recall_max_turns: 6   # the child's round cap is the larger of the two
  persist_max_turns: 12
  copilot_max_tokens: 4096
  max_search_hits: 8
  max_note_chars: 900   # longest body one saved note may have, in characters; 0 = no cap
  additional_prompt: ""          # your own instructions for the memory subagent only; the main agent never sees them
  additional_prompt_max_chars: 0 # cut additional_prompt at this many characters (a warning is logged); 0 = no cap

# Skills directories (Go: config.Skills, internal/config/skills.go)
skills:
  # Four folders are always read, lowest -> highest priority, whatever this
  # key says (a lower folder wins a skill name over the ones above it):
  #   ${HOME}/.agents/skills    - your skills shared with every agent (npx skills / npx skillsbd)
  #   .agents/skills            - the project's skills shared with every agent
  #   ${FOXXYCODE_HOME}/skills      - FoxxyCode's own: the standard delivery, installed skills
  #   .foxxycode/skills             - the project's skills for FoxxyCode
  # dirs only ADDS directories, read after the four and stronger than them.
  # ${HOME} and ~ are your home, ${CWD} and a relative path the session's workspace.
  dirs:
    - "~/my-team-skills"

# Rules (Go: config.Rules, internal/config/rules.go)
# One project folder is read under the session CWD: the first of .foxxycode/rules,
# the legacy .foxxyrules / .foxyrules, the shared .agents/rules, .cursor/rules,
# .claude/rules and .codex/rules that
# holds a rule file, so another agent's mirror of the same rules is not loaded
# twice. Your own ~/.foxxycode/rules joins it in every workspace. The AGENTS.md and
# DESIGN.md documents - yours in ~/.foxxycode, the workspace's, and the nested ones
# of the folders a tool enters - are read whatever these keys say and have no
# key here. .mdc files are read as Cursor rules, .md files as Claude Code rules.
# The rules that always apply go into {{.Rules}} in the system prompt (separate
# from skills); a rule scoped to paths arrives with the tool result or message
# that touches a matching path. See docs/features/rules.md.
rules:
  auto_discover: true
  systems: []   # optional: user, foxxycode, agents-dir, cursor, claude, codex ("agents" no longer affects the AGENTS.md files; alone it loads no rule folder)

# MCP servers are not declared here: they live in ~/.foxxycode/mcp.json (every
# session) and <workspace>/.foxxycode/mcp.json (that project, once approved), a
# Cursor-compatible "mcpServers" object. An old mcp_servers list is moved into
# ~/.foxxycode/mcp.json on the next start. See docs/features/mcp.md.

# Tool configuration (Go: config.Tools, internal/config/tools.go)
# The permission mode (ask, accept_edits, bypass) is not configured here: a new
# session starts in the mode chosen last on any surface (/permissions, the composer
# chip, the permission dialog, --permission-mode, ACP session/set_config_option
# "permission_mode"), kept in ${FOXXYCODE_HOME}/permission-mode.json; ask until one is
# chosen. See docs/operate/security.md.
# tools:
#   # TCP dial timeout for SSH connections in seconds (default: 30).
#   ssh_connect_timeout: 30

# Subagents (Go: config.Subagents, internal/config/subagents.go). Child agents the model spawns with spawn_agent
# from markdown definitions; each run is a background task with its own child session. See docs/features/subagents.md.
# subagents:
#   enable: true
#   dirs: []                      # extra folders after ~/.agents/agents, .agents/agents,
#                                 # ${FOXXYCODE_HOME}/agents and .foxxycode/agents, which are always read
#   project_trust: ask            # ask (approve project files once per workspace) | allow | deny
#   max_concurrent: 4             # subagent runs in flight across the whole process
#   max_depth: 1                  # 1 = children cannot spawn further; 0 = nobody spawns
#   default_timeout_seconds: 1800 # hard limit when the definition and the call give none
#   max_turns: 0                  # 0 follows agent.max_turns

# Hooks (Go: config.Hooks, internal/config/hooks.go). Your own commands at lifecycle points of a session,
# defined in JSON files of Claude Code's shape; project files need a one-time approval. See docs/features/hooks.md.
# hooks:
#   enable: true
#   files: ["${FOXXYCODE_HOME}/hooks.json", "${CWD}/.claude/settings.json", "${CWD}/.claude/settings.local.json", "${CWD}/.foxxycode/hooks.json"]
#   project_trust: ask            # ask (approve project files once per workspace) | allow | deny
#   default_timeout_seconds: 60   # per hook process when the definition gives no timeout
#   stop_loop_limit: 5            # Stop-hook continuations per turn
#   max_output_chars: 10000       # cap on what one hook hands to the model or the user

# HTTP OpenAI gateway (only with go build -tags=http). Embedded SPA on / needs -tags=http,ui too. See docs/reference/http-api.md
# httpserver:
#   host: "127.0.0.1"
#   port: 8080

# Cron scheduler (only with go build -tags=scheduler). UTC crontab; flat *.md jobs in ${FOXXYCODE_HOME}/scheduler
# and, once approved, in <workspace>/.foxxycode/scheduler.
# scheduler:
#   enable: false
#   project_trust: ask
#   max_queue: 10
#   timeout: "30m"
#   retain_sessions: 5  # max completed run session dirs kept per job_id (default 5)

# Prometheus exporter (Go: config.MetricsConfig, internal/config/metrics.go; only with go build -tags=metrics).
# GET /metrics on a port of its own, run by foxxycode serve. See docs/operate/monitoring.md
# metrics:
#   enable: false
#   host: "127.0.0.1"   # empty falls back to it; bind 0.0.0.0 only together with a token
#   port: 12347         # 0 falls back to it
#   token: ""           # bearer credential a scrape must present; ${ENV} is expanded

# Logging (Go: config.Logger, internal/config/logger.go)
logger:
  level: "info"           # debug | info | warn | error
  # levels:                 # optional component-specific overrides of level
  #   - component: "gateway.telegram"
  #     level: "debug"
  #   - component: "scheduler"
  #     level: "warn"
  # Where records go: any combination of stdout, stderr, file. Omitted or empty = stderr only.
  outputs: []
  # Path for the file sink; required when outputs includes file.
  file: ""
  # text (default) or json
  format: "text"
  rotation:
    max_size_mb: 0        # 0 = no size-based rotation
    max_files: 0          # rotated backups to keep when max_size_mb > 0
```

ACP flags override the same knobs when set: **`--log-level`**, **`--log-output`** (stdout, stderr, file, both), **`--log-file`**, **`--log-format`**. Empty flag values keep the YAML (or built-in) defaults.

## Diagnostics

```yaml
# Diagnostics master switch (Go: config.Debug, internal/config/debug.go)
debug:
  # Off by default and free when off. When true: forces the process logger to
  # debug level (overriding logger.level), captures raw LLM HTTP request and
  # response bodies, traces every LLM connection (proxy route, dial, TLS,
  # silences, how each request ended), and writes <session>/debug_trace.jsonl.
  enable: false
  # Gates only the raw body capture. Omit to follow `enable`. Set to false to
  # keep debug logs and both traces while suppressing bodies, which carry the whole
  # conversation including the contents of every file the agent read.
  # capture_llm: false
```

**`--debug`** on **`foxxycode acp`**, **`foxxycode http`**, **`foxxycode serve`**, and **`foxxycode gateway`** forces **`enable: true`** for that process; it only ever turns the layer on, never off. **`foxxycode desktop`** and the console have no flag but honour **`debug.enable`** from the config. **`PUT /foxxycode/config`** applies the toggle without a restart and can turn it off again. A later file-watcher reload reapplies the process's `--debug` override rather than clearing it.

The timeline is readable at **`GET /foxxycode/sessions/{id}/debug`** and streamed live as SSE **`event: debug`**. Full guide: **[docs/operate/debugging.md](../operate/debugging.md)**.

This is **not** the **`debug`** session mode (the diagnose-before-fixing persona selected with **`model: "debug"`**); the two are independent.

If the older two-field style had **`file`** set under **`logger`** but no **`outputs`**, the loader expands to **`stderr`** plus **`file`** so file logging takes effect.

## SSH remote execution

The built-in `ssh_run_command` tool lets the agent run commands on remote hosts over SSH — no external `ssh` binary required (pure-Go via `golang.org/x/crypto/ssh`). The only configurable knob is `tools.ssh_connect_timeout` (TCP dial timeout, default 30 s).

**Authentication order:**
1. **SSH agent** — if `SSH_AUTH_SOCK` is set and reachable, the agent is used first. This covers YubiKeys, 1Password SSH agent, gpg-agent, and standard `ssh-agent` setups.
2. **Key files** — FoxxyCode always looks in the current OS user's `~/.ssh` directory. Key names tried in order: `id_ed25519`, `id_rsa`, `id_ecdsa`, `id_dsa`. Keys protected by a passphrase are silently skipped.

Both sources are active simultaneously — if the agent is available and has keys, files still act as a fallback if the agent declines.

**Host key verification** - derived automatically from the permission mode of the session that runs the call:
- Any mode except `bypass` **(default)** — new hosts are added to `~/.ssh/known_hosts` automatically on first connect (TOFU); if a known host's key has changed, the old entry is replaced with the new one.
- `bypass` — host key verification is disabled (suitable for ephemeral VMs or CI environments).

**Tool schema** — `ssh_run_command` accepts:
| Field | Type | Required | Description |
|---|---|---|---|
| `host` | string | yes | `user@hostname` — user is required |
| `command` | string | yes | Shell command to run on the remote host |
| `port` | integer | no | SSH port (default: 22) |
| `timeout_seconds` | integer | no | Command timeout in seconds |
| `permission_rationale` | string | no | Text shown in the permission dialog |

The tool requires user permission (same as `run_command`) and returns combined stdout + stderr.

## HTTP gateway (optional build)

The **`httpserver`** key (`config.HTTPServerConfig` in `internal/config/http.go`) is ignored unless you use a binary built with **`-tags http`**. It sets default **`host`** and **`port`** when **`foxxycode http`** is still at the built-in flag defaults (`0.0.0.0` and `12345`). See **`docs/reference/http-api.md`**.

### Web UI sign-in (`httpserver.login`)

Off by default. It closes the browser surface of a server that is on a network, so transcripts, tool output and the configuration editor are not readable by whoever finds the port. Write the account with the command rather than by hand:

```bash
foxxycode serve set-password --user pasha
```

```yaml
httpserver:
  host: 0.0.0.0
  auth_token: "${FOXXYCODE_HTTP_TOKEN}"   # unchanged: the credential API clients present
  login:
    enable: true                      # omit to follow the credentials; false wins over everything
    user: "pasha"
    password_hash: "$$argon2id$$v=19$$..."   # argon2id, written by the command above
    session_ttl_hours: 720                   # 0 = the browser drops the cookie on close (the server still expires its record after 30 days)
```

A hash written into this file by hand needs every `$` doubled (`$$argon2id$$v=19$$...`), because a `$NAME` is expanded as an environment reference when the file loads. The command does that for you; `foxxycode -t` names the problem when it finds a hash that no longer parses. A `${VAR}` reference in `user` or `password_hash` works like every other value here and survives a save from the settings screen as a reference; to keep a credential out of the document entirely, use `FOXXYCODE_HTTP_USER` / `FOXXYCODE_HTTP_PASSWORD` instead.

The account can also come from the environment alone - `FOXXYCODE_HTTP_USER` and `FOXXYCODE_HTTP_PASSWORD`, see the `.env` section below - which is the route for a container or a systemd unit. The form is for browsers; `foxxycode --remote`, `foxxycode acp --remote`, a swarm relay and every script still present the bearer token. On `foxxycode http` - the command the IntelliJ and VS Code plugins and `foxxycode desktop` start on `127.0.0.1` - a direct loopback client (the peer and the `Host` it addressed are both loopback, and no `Forwarded` / `X-Forwarded-*` / `X-Real-IP` header says a proxy relayed it) counts as signed in while no bearer token is configured, so the editor panels and the desktop window never meet the form; `GET /foxxycode/auth/me` answers it `login_required: false`. A client on the network still signs in, and `foxxycode serve` makes no such exception. Full behaviour: [HTTP API](../reference/http-api.md#web-ui-sign-in-optional), [Remote mode](../operate/remote.md#the-sign-in-form).

### MCP project trust

The **`mcp.project_trust`** key decides whether the project-local **`<workspace>/.foxxycode/mcp.json`** may start
its servers: **`ask`** (default) holds them until the operator approves each declaration for that workspace,
**`allow`** starts them automatically, **`deny`** never loads them. Pass **`foxxycode acp --mcp-project-trust <value>`**
or **`foxxycode http --mcp-project-trust <value>`** to override it for one process, which is what CI jobs and
container entrypoints use instead of editing the config file. An unknown value fails the launch.
Full guide in [docs/features/mcp.md](../features/mcp.md).

## Scheduler (optional build)

The **`scheduler`** key (`config.SchedulerConfig` in `internal/config/scheduler.go`) is used only when you build with **`-tags scheduler`**. Set **`scheduler.enable: true`** in YAML or pass **`foxxycode acp -scheduler-enabled`** / **`foxxycode http -scheduler-enabled`** to set **`scheduler.enable`** for that process without editing the config file.

Jobs are flat **`*.md`** files in two fixed folders: your own in **`${FOXXYCODE_HOME}/scheduler`**, and the project jobs a repository carries in **`<workspace>/.foxxycode/scheduler`**, which run only once trusted under **`scheduler.project_trust`** (`ask` by default; a project job you create through FoxxyCode is approved at once, see [Scheduler](../operate/scheduler.md#project-jobs-and-trust)). The old **`scheduler.dir`** key is no longer read: the next start copies its jobs into **`${FOXXYCODE_HOME}/scheduler`** and removes it. Each file has YAML frontmatter with **`description`**, **`schedule`** (five cron fields, **UTC**), optional **`cwd`** (defaults to the directory where **`foxxycode`** was started, or to its workspace for a project job, whose cwd must stay inside it), **`model`**, **`mode`** (`agent`, `plan`, `docs`, `ask`, or `debug`), optional **`agent`** (a subagent definition the run is made under), optional **`permission_mode`** (`ask`, `accept_edits` or `bypass`; empty is `bypass`, the unattended default), optional **`paused`** (when true, cron and manual run are skipped until resume). The markdown body is the one-shot instruction for the run, which is a background agent task under the job's own session ([Scheduler](../operate/scheduler.md)). One sidecar, **`basename.state`** (the last fired slot and the job session id), sits next to **`basename.md`** for a user job and under **`${FOXXYCODE_HOME}/scheduler/.projects/`** for a project job.

**`retain_sessions`** (default **5**) caps how many **finished** runs are kept per **`job_id`** (their task records and transcripts, under the job session); older runs are removed when a run finishes. **`max_queue`** caps the runs in flight across all jobs and **`timeout`** is a run's hard limit (the background task pool still caps it at **`tools.background.max_timeout_seconds`**).

When the scheduler is effectively enabled, **`foxxycode_scheduler_*`** tools cover list or get, create or replace or patch, delete, pause or resume, manual run, cancel, and listing run metadata (**`foxxycode_scheduler_jobs_list`**, **`foxxycode_scheduler_job_get`**, **`foxxycode_scheduler_job_create`**, **`foxxycode_scheduler_job_replace`**, **`foxxycode_scheduler_job_patch`**, **`foxxycode_scheduler_job_delete`**, **`foxxycode_scheduler_job_pause`**, **`foxxycode_scheduler_job_resume`**, **`foxxycode_scheduler_job_run`**, **`foxxycode_scheduler_job_cancel`**, **`foxxycode_scheduler_job_runs`**). With **`-tags=http,scheduler`**, the same operations exist as REST under **`/foxxycode/scheduler`** (see **`docs/reference/http-api.md`**).

## Metrics exporter (optional build)

The **`metrics`** key (`config.MetricsConfig` in `internal/config/metrics.go`) takes effect only in a binary built with **`-tags metrics`**, which the release binaries carry. Any other binary refuses **`metrics.enable: true`** at start and names the tag. With the tag, **`foxxycode serve`** runs the exporter beside its other subsystems when **`metrics.enable`** is true, and it serves **`GET /metrics`** on **`metrics.host`** and **`metrics.port`** (`127.0.0.1:12347` by default). **`metrics.token`** is the bearer credential a scrape must present: set one before binding off loopback, which `foxxycode serve` warns about at start and `--dry-run` reports. The Settings screen shows a **Metrics** tab in builds that carry the tag. The scrape config, the list of metrics and the alert rules are in [Monitoring](../operate/monitoring.md).

## Messenger Gateway (`gateways`)

Requires a binary built with **`-tags gateway.telegram`** (Telegram only) or **`-tags gateway`** (all adapters). The `foxxycode gateway` subcommand reads this block.

```yaml
# Messenger gateways (external/gateway/; build with -tags gateway.telegram or -tags gateway).
# Full guide: docs/surfaces/gateway.md
gateways:
  telegram:
    # Set to true to activate the Telegram adapter when foxxycode gateway starts.
    enable: false

    # Bot token from @BotFather. Never hard-code; always use an env reference.
    token: "${TELEGRAM_BOT_TOKEN}"

    # Optional outbound proxy for Telegram API requests (http, https, socks5, socks5h).
    # proxy: "socks5h://127.0.0.1:1080"

    # Telegram user IDs with admin privileges.
    # Admins bypass every access check and can always interact with the bot.
    admins: []
    # Example:
    # admins: [98874093]

    # Default access level for chats without a per-chat override.
    #   "all"          - anyone who can write to the chat
    #   "admins"       - only user IDs listed in admins
    #   "group:<name>" - only users in the named user_groups entry (admins always pass)
    default_access: "all"

    # Default session isolation mode for group chats without a per-chat override.
    #   "individual"   - each group member gets their own session
    #   "shared"       - all members share one session
    #   "admin"        - only admins can interact; all admins share one session
    default_isolation: "individual"

    # Named sets of user IDs for group-based access control.
    user_groups: []
    # Example:
    # user_groups:
    #   - name: "devs"
    #     user_ids: [111222333, 444555666]

    # Per-chat overrides. chat_id is negative for groups and supergroups.
    chats: []
    # Example:
    # chats:
    #   - chat_id: -1001234567890
    #     isolation: "individual"
    #     access: "all"
    #   - chat_id: -1009876543210
    #     isolation: "admin"
    #     access: "admins"
```

`token` is validated at startup when `enable: true`. `proxy` is optional (empty follows the environment or system proxy; `none` connects directly). The other fields apply defaults if omitted: `default_access: "all"`, `default_isolation: "individual"`.

See **[docs/surfaces/gateway.md](../surfaces/gateway.md)** for the full configuration guide, running instructions, and how to add adapters for other messengers.

## `.env` file

If **`$FOXXYCODE_HOME/.env`** exists, it is read at startup **before** `config.yaml` is parsed. This lets you keep all secrets in one place without touching shell profiles or Docker compose environment blocks.

```sh
# ~/.foxxycode/.env
OPENAI_API_KEY=sk-...
ANTHROPIC_API_KEY=sk-ant-...
TELEGRAM_BOT_TOKEN=8992982910:AAF...
FOXXYCODE_HTTP_TOKEN=a-long-random-token       # bearer credential for API clients
FOXXYCODE_HTTP_USER=pasha                      # web UI sign-in account...
FOXXYCODE_HTTP_PASSWORD=correct-horse-battery-staple   # ...enables the form on its own
```

`FOXXYCODE_HTTP_USER` and `FOXXYCODE_HTTP_PASSWORD` are the one pair that is not referenced from `config.yaml` at all: the password is hashed as the server starts, the file never sees either value, and a save from the settings screen cannot write them into it. They win over an account in the file, and `httpserver.login.enable: false` switches the form off with them still set.

Then in `config.yaml` reference them as usual:

```yaml
providers:
  - name: openai
    type: openai
    api_key: "${OPENAI_API_KEY}"
```

**Rules:**

- Variables that are **already set** in the process environment are **never overridden** — the process environment always wins. `.env` is a fallback only.
- A missing `.env` is silently ignored (not an error).
- The file is resolved relative to the effective `FOXXYCODE_HOME` (`~/.foxxycode` by default, or the path from `--home` / `FOXXYCODE_HOME` env var).

**Supported syntax:**

| Line form | Example |
|-----------|---------|
| `KEY=value` | `OPENAI_API_KEY=sk-abc` |
| `export KEY=value` | `export DEBUG=true` |
| Double-quoted value | `MSG="hello world"` |
| Single-quoted value | `PATH='no escape \n here'` |
| Escape sequences in `"…"` | `NOTE="line1\nline2"` → real newline |
| Inline comment (unquoted) | `KEY=val # this is ignored` |
| Comment line | `# full-line comment` |

Values already in the process environment (e.g. set by the shell, Docker, systemd) take priority and are never changed by `.env`.

## Environment Variable References

Any config value can reference environment variables using `${VAR_NAME}` syntax.
The agent resolves these at startup.

**Literal `$` in a value:** because expansion runs over the raw file, a value that must contain a
literal dollar sign (e.g. a proxy or API-key secret like `$2y$10$…`) has to double it as `$$` — `$$`
expands back to a single `$`, exactly like docker-compose / envsubst. Without this, fragments such as
`$2y` or `$10` are treated as environment-variable references and resolve to empty strings, silently
corrupting the secret. The Settings UI does this automatically for the `proxy` fields
(`providers[].proxy` and `gateways.telegram.proxy`), which are always treated as literal URLs and do
**not** support `${VAR}` references; for a literal `$` in `api_key` (which does support `${VAR}`),
write `$$` by hand.

**A save keeps the references.** The loaded configuration holds what a reference resolved to, so the
Settings UI works with the secret itself and with absolute paths. When it saves, a value written as
`${VAR}`, `${FOXXYCODE_HOME}/...` or `~/...` in the file is written back that way as long as it still
loads as the value being saved - in a single value (`memory.dir`) and in a list entry
(`skills.dirs`, `subagents.dirs`, `hooks.files`, `instructions.files`) alike; only a value you
changed on the screen replaces the reference. A key kept in the environment or in `~/.foxxycode/.env`
therefore never lands in `config.yaml` because of an unrelated save, and a save of an untouched form
writes every value back the way the file spelled it. The same holds for what the process changes
after reading the file: a command-line flag, the relay listen address `foxxycode serve` fills in or a
pairing token from the environment is not written into `config.yaml` unless you change that value on
the screen, and a value another save changed after you opened the form is not put back by yours.
When the file on disk does not load at the moment of the save (a broken hand edit, a deleted file),
the save writes the configuration the server runs, as it always did. Indentation and blank lines are
not kept: a save writes the file indented by two spaces, without blank lines between sections.

Two placeholders are not environment variables:

- **`${FOXXYCODE_HOME}`** - the resolved `FOXXYCODE_HOME` directory, substituted when the file is read.
- **`${CWD}`** - the **session** working directory. It is **not** substituted when the file is read: it stays in the loaded value and whatever uses the path expands it against the session that asks - skill loading, subagent and hook discovery, prompt templates (**`prompts.dir`**), MCP server arguments and URLs. One **`foxxycode http`** process therefore serves many workspaces, and a session rooted in a project sees that project's **`${CWD}/.foxxycode/skills`** (or any entry you write, such as **`${CWD}/.agents/skills`**) regardless of the directory the server was started from. Only the process-scoped locations (**`sessions.dir`**, **`memory.dir`**, **`logger.file`**) expand **`${CWD}`** against the default working directory (**`FOXXYCODE_CWD`**) at load time, since no session owns them.

An environment variable named **`CWD`** does not replace the placeholder (a bare **`$CWD`** without braces is still an ordinary environment reference, as before), and **`GET /foxxycode/config`**, the Settings UI, and **`config_get`** report the entry exactly as written. The placeholder is honoured only in the fields listed above; in any other string value it stays as written (prompt templates use **`{{.CWD}}`** instead).

## Model Provider Reference

Provider **`type`** values match **`internal/llm.NewProvider`**: **`openai`**, **`anthropic`**, **`neuraldeep`**, **`codex`**, **`devin`**.

YAML split:

- **`providers`**: **`name`** (unique), **`type`**, **`api_key`**, optional **`api_base`** (base URL override for the provider SDK: an OpenAI-compatible endpoint or Ollama host without **`/v1`** for **`type: openai`**, or an Anthropic-compatible gateway/relay for **`type: anthropic`**; for **`type: neuraldeep`** it selects the deployment, **`https://api.neuraldeep.ru/v1`** or **`https://api.neuraldeep.tech/v1`**, and any other value falls back to the first), optional **`proxy`** (the route of every request of the row: **`inherit`** by default, **`none`** for a direct connection, or an **`http://`**, **`https://`**, **`socks5://`** or **`socks5h://`** proxy URL; see [Provider proxy](#provider-proxy)), optional **`usage_limits_panel`** (boolean, default **`true`**; **`false`** hides the account usage panel of this row on every surface and stops the usage reads behind it, meaningful for **`type: neuraldeep`**, **`type: codex`** and **`type: devin`** today).
- **`models`**: **`model`** (string **`provider_name/api_model_id`**, session selector and **`agent.model`** value; first segment names **`providers[].name`**, remainder is the API model id), **`max_tokens`**, **`temperature`**, optional **`max_context_tokens`** (the model's context window: what the web UI context ring, the console context percentage and automatic compaction measure against; 0 reads it from the provider's model listing when the provider reports one, else 128000 - see [Context compaction](../features/compaction.md#the-context-window)), optional **`multimodal`** (boolean, default **`false`**; when **`true`** signals that the model accepts image/file inputs — the UI exposes a file attachment button in the composer for this model only, and [`read`](../reference/tools.md#files) shows such a model the picture in an image file instead of refusing it, see [Images](../features/images.md)), optional **`reasoning_levels`** (string list; overrides the reasoning levels offered for this model — when omitted they are auto-detected from the API model id: **`gpt-5*`** and **`gpt-6*`** → **`minimal,low,medium,high`**, OpenAI **`o`**-series, **`gpt-oss*`**, **`qwen3*`** (qwen3, qwen3.5, qwen3.6, qwen3.8, ...) and Claude extended-thinking models → **`low,medium,high`**; an explicit empty list hides the composer reasoning selector), optional **`reasoning_default`** (the level pre-selected for new chats; must be one of the resolved levels), optional **`allow_reasoning_off`** (boolean, default **`false`**; adds **`off`** to this model's choices only when an operator has verified that its provider/model deployment honours FoxxyCode's provider-specific disable-reasoning request), and optional **`toolset`** (the name of a **`toolsets[]`** preset that narrows the tools a session on this model is offered, for a small-window local model - see [Toolsets](#toolsets)). Reasoning levels map to OpenAI **`reasoning_effort`** and Anthropic extended-thinking **`budget_tokens`**. The Claude models that refuse a thinking budget - Opus 4.7, 4.8, 5 and 5.5, Sonnet 5 and 5.5, Haiku 5.5 and the Fable models - get adaptive thinking instead: the level goes as **`output_config.effort`** next to `thinking.display: "summarized"`, so the chat shows their reasoning, and with no level the model keeps its own default. They take no fixed thinking budget, so a small **`max_tokens`** cap is kept as given, and a configured **`temperature`** stays off their requests. Opus 5.5, Sonnet 5.5 and the Fable models always think: on a **`type: anthropic`** provider **`off`** is never offered for them, even with **`allow_reasoning_off`**. For **`qwen3*`** models on OpenAI-compatible providers the request also carries **`chat_template_kwargs`** **`{"enable_thinking": true}`** so the chat-template thinking switch stays on. The Codex backend rejects **`max_output_tokens`**, so **`max_tokens`** is not sent for **`codex`** providers; it also rejects the **`minimal`** tier its **`gpt-5*`** and **`gpt-6*`** ids would normally imply, so codex-backed models offer **`none`** in its place (in the composer selector and in **`GET /v1/models`**). Reasoning turns request summaries (**`summary: auto`**) so thinking streams, and encrypted reasoning (**`include: reasoning.encrypted_content`**) so the chain of thought is replayed across tool calls the way the Codex CLI does it. See [config-reference.md](../reference/config.md) for token lifetime and the startup credential report.

### Toolsets

Every request carries the schema of each tool the session offers. A session in agent mode offers about 44 tools: their `tools` array is about 11,700 tokens, and the tool list the system prompt prints is another 4,600 (the context meter's estimate, measured by `make test-perf`). A model with a large window never notices. A local model with a 49k window spends a third of it before the first message on tools a coding session never calls.

A toolset is a named preset of tool lists under `toolsets`. A `models[]` row names the toolset its sessions run with, and a session can pick another one for itself:

```yaml
toolsets:
  - name: coding
    tools: [read, write, edit, apply_patch, glob, grep, print_tree, keep_result, run_command,
            background_output, background_wait, background_stop, compact_context]
  - name: no-remote
    disallowed_tools: [ssh_run_command, http_request]   # every tool except these two

models:
  - model: "local/qwen3.6-35b"
    max_context_tokens: 49152
    toolset: coding
  - model: "local/qwen3.6-27b"
    toolset: coding                     # the same preset, written once
  - model: "codex/gpt-5.6-sol"          # no toolset: every tool, as before
```

The thirteen tools of `coding` take the `tools` array of a request from 44 tools and about 11,700 tokens to 13 tools and about 3,800, and the system prompt's tool list from about 4,600 tokens to about 1,400: roughly 11,000 tokens fewer per request. A session on the third model sends what it always sent.

- **Syntax.** `tools` is an allowlist and `disallowed_tools` a denylist, applied after it; a name in both is removed. An entry is an exact tool name from the [tool reference](../reference/tools.md), a bare `*`, or a `prefix*` pattern. MCP tools are named `server__tool`, so `context7__*` admits every tool of one server, and an allowlist that names no MCP pattern offers no MCP tool. The matching is the one a [subagent definition](../features/subagents.md#definition-files) uses for its own `tools` and `disallowed_tools`. A name is letters, digits, `.`, `_` and `-`, and `default` is reserved.
- **Empty means everything.** A preset whose lists are absent, empty or blank offers every tool the mode would, and so does a model that names no toolset. `disallowed_tools: ["*"]` is the way to offer none: the request then carries no tools at all, and the turn is a plain chat.
- **Which toolset applies.** The session's own pick wins: `/toolset <name>`, the toolset chip of the web composer, the console's `/toolset` picker, an editor's **Toolset** option or `PATCH /foxxycode/sessions/{id}` with `selectedToolset`. `default` picks no preset, so the session is offered every tool its mode offers whatever its model names. Without a pick the session runs with the toolset its model names. The pick belongs to the session: it is kept in its `session.json`, survives a restart and a switch of the model, and a new session starts without one. `/toolset coding --once` (or `--count=N`) holds it for that many turns, and `/model local/qwen3.6-35b /toolset coding` switches both on one line. A model naming a toolset the configuration does not have is a configuration error; a pick of a preset removed since falls back to the model's toolset.
- **It only narrows.** A tool that the mode (Plan and Ask offer fixed sets), the configuration (`tools.background.enable: false`, `subagents.enable: false`) or a subagent definition already hides stays hidden whatever the preset names. Nothing is forced in either: the loop needs no tool, and compaction, `/compact` and the goal check are not tool calls.
- **It follows the settings.** A request is offered the tools of the toolset the session's settings resolve to for the model it is built for. A switch of the model (`/model`, the model selector, `switch_model`) or of the toolset changes the set from the next request, in the middle of a turn too, and the system prompt is rendered again with it when the set moved; a switch between two models without a toolset changes nothing in the request. A `config_commit` or `config_rollback` that changes the presets or the model's toolset does the same from the next request. If the provider of the new model cannot be built, the turn goes on with the previous model and its set. For a given toolset the set and the prompt are the same on every request, so the provider's prompt cache keeps working.
- **Calls are checked again.** A call is checked against the set of the request that produced it. A call to a tool that request did not offer - replayed from history written under another toolset, or made up - is answered with `error: tool "write" is not offered: this session runs with the toolset "coding" ...`, shown as cancelled, and never reaches a hook or a permission prompt. A switch in the middle of a batch, or a `config_commit` or `config_rollback` that changes the toolset of the turn, changes the set from the next request: the calls after it in the same batch still run under the set they were offered. A permission answer that resumes a call after its turn has ended (an approval given later in the web UI) is checked against the toolset the session runs with at that moment, refused the same way if it does not offer the tool, and stores no "allow always" grant.
- **The prompt follows.** The tool list in the system prompt holds the same tools as the request. The subagent roster is left out when `spawn_agent` is not offered, and the hint to call `load_skill` when that tool is not. The instructions of the built-in prompt still mention some tools by name; a model that is not offered one ignores those lines.
- **Subagents.** A child runs on one model - the parent's, the definition's `model`, or the one the call names - and is offered its effective set (the [intersection](../features/subagents.md#how-capabilities-narrow)) narrowed by the toolset that model names. The parent's own toolset bounds what the parent is shown, not what a child is offered, so a small local orchestrator can hand work to a child on a model without a toolset. A spawn whose model's toolset leaves the child no tool is refused with a message naming the model and the toolset. A toolset does not decide which MCP servers are started for the child or anywhere else: a server a model does not need is switched off in its declaration ([MCP switches](../features/mcp.md#enable--disable-switches)). A scheduler job follows the same rules, and the memory subagent, whose tools the runtime fixes, is not affected.
- **Not a security boundary.** A toolset decides what a model is shown, to spare its context. What a session may do is decided by the mode, `tools.permission_mode`, [hooks](../features/hooks.md) and the trust gates.
- **Typos.** `foxxycode -t` and `foxxycode --dry-run` warn about a preset entry that matches no tool, with its line, and the server logs the same at start. It stays a warning: a build leaves out the tools of the tags it was built without (the scheduler's), and an MCP tool exists only while its server is connected, so an entry with `__` is never reported.
- **Where it is shown.** A surface offers a toolset only while the configuration has a preset: the **Toolset** chip after **Permissions** in the web composer, the console's `/toolset` picker and the footer's `tools <name>`, an editor's **Toolset** option. A preset added to the configuration makes them appear without a restart. **Settings** has a **Toolsets** tab for the presets, and the **Tools** block of a logical model's row names the model's toolset ([Settings: provider models](../surfaces/web-ui.md#settings-provider-models)).

### Provider proxy

**`providers[].proxy`** picks the route of every request a provider row makes: its completions, model list, account usage, OAuth/device sign-in and token refresh, and sign-out revoke.

- Empty or `inherit` follows `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY`, or the operating system proxy when no environment proxy is configured. Loopback stays direct.
- `none` connects directly, ignoring environment and system proxy settings.
- An `http://`, `https://`, `socks5://` or `socks5h://` URL selects that proxy. FoxxyCode still applies `NO_PROXY` and the loopback bypass to this route. The URL editor masks credentials and percent-encodes special characters.

The setting belongs to its provider row, so one provider can use a proxy while another connects directly. `gateways.telegram.proxy` and `gateways.pachca.proxy` accept the same values. The **Ignore system proxy** switch in Settings writes `none`; turning it off restores the URL previously entered while the form is open. Changes to environment proxy variables require a process restart. See [Working behind a proxy](../operate/proxy.md) and [Web UI](../surfaces/web-ui.md#settings-provider-proxy).

### `openai`
Standard OpenAI API. Supports: `gpt-4o`, `gpt-4o-mini`, `gpt-4-turbo`, `o1`, `o3-mini`, etc.

Provider needs **`api_key`**. Optional **`proxy`** applies only to this provider row (HTTP, HTTPS, SOCKS5, or SOCKS5h). Special characters in its login or password must be percent-encoded, and an empty value falls back to `HTTPS_PROXY` and then to the Windows system proxy: see [Working behind a proxy](../operate/proxy.md). The **`models[].model`** string must start with this provider **`name`** and a slash, then the OpenAI API model id, for example **`openai/gpt-4o`**. Also set **`max_tokens`**, **`temperature`**.

### `anthropic`
Anthropic API. Supports: `claude-3-5-sonnet-*`, `claude-3-5-haiku-*`, `claude-3-opus-*`

Provider needs **`api_key`**. Optional **`api_base`** overrides the Anthropic API base URL (default **`https://api.anthropic.com`**), for example an Anthropic-compatible gateway or relay. Optional **`proxy`** applies only to this provider row. Use **`models[].model`** like **`anthropic/claude-3-5-sonnet-20241022`**, plus **`max_tokens`**, **`temperature`**.

### `neuraldeep`
NeuralDeep hub (**`https://hub.neuraldeep.ru`**). It speaks the OpenAI wire protocol, so requests are handled by the OpenAI client. The same API is served from two deployments: **`https://api.neuraldeep.ru/v1`** for Russia and **`https://api.neuraldeep.tech/v1`** for everywhere else. **`api_base`** selects one - leave it empty for the first, and any value that is not one of the two falls back to it (a startup warning says so). The choice travels with the credential: sign-in goes to **`hub.neuraldeep.ru`** or **`hub.neuraldeep.tech`** to match, so pick the endpoint before signing in (**`foxxycode providers login neuraldeep --api-base https://api.neuraldeep.tech/v1`**, or the endpoint dropdown in Settings). A login with **`--api-base`** also moves an existing provider row to that endpoint (unless **`--no-config`**), so the row and the key agree; in Settings the sign-in follows the dropdown as picked in the form, before Save. A key minted by one hub is not honored by the other; FoxxyCode warns at startup when the stored login and the selected endpoint disagree, and the Settings row shows the same warning live. **`FOXXYCODE_NEURALDEEP_BASE_URL`** and **`FOXXYCODE_NEURALDEEP_HUB_URL`** still redirect the whole process for stands and tests, and they win over the config. Provider needs only **`api_key`** — a literal key, a **`"${NEURALDEEP_API_KEY}"`** reference, or empty to read **`NEURALDEEP_API_KEY`** at call time when the provider is named **`neuraldeep`**. Optional **`proxy`** applies only to this provider row. Use **`models[].model`** like **`neuraldeep/gpt-oss-120b`**, plus **`max_tokens`**, **`temperature`**.

### `devin`

Devin (Cognition) account models use a browser login via `foxxycode providers login devin`, or the existing Devin CLI login with `--devin-cli`. The managed session token is stored under `$FOXXYCODE_HOME/providers/<name>/devin-auth.json`. Without it the provider reads the CLI's `credentials.toml`; an explicit `api_key`, `api_key_command` or `DEVIN_API_KEY` wins over both logins. Login adds one model per family, such as `devin/claude-opus-5`, with family variants exposed as reasoning levels. `api_base` is ignored; the optional `proxy` routes sign-in, catalog and chat. See [Devin](../features/devin.md).

### Several profiles of one provider type

A row is a profile: several rows may share a type, each under a name of its own, and each keeps its own sign-in, its own models and its own usage. Three ChatGPT accounts are three **`codex`** rows, two NeuralDeep accounts are two **`neuraldeep`** rows:

```yaml
providers:
  - name: "codex"
    type: "codex"
  - name: "codex-work"
    type: "codex"
  - name: "neuraldeep"
    type: "neuraldeep"
  - name: "nd-tech"
    type: "neuraldeep"
    api_base: "https://api.neuraldeep.tech/v1"
models:
  - model: "codex-work/gpt-5.5"
  - model: "nd-tech/qwen3.6-35b-a3b"
```

Each row signs in separately: the Sign In button on its row in Settings, or **`foxxycode providers login <name>`** in a terminal. A row config.yaml does not list yet is created by its login when **`--type`** names the type (**`foxxycode providers login codex-work --type codex`**). The login lands under **`$FOXXYCODE_HOME/providers/<name>/`**, a model of the row is **`<name>/<model id>`**, and the row's **`<NAME>_API_KEY`** variable (**`ND_TECH_API_KEY`**) belongs to that row only; a codex row reads no key variable at all.

The Codex CLI login (**`~/.codex/auth.json`**, **`CODEX_HOME`**) and the Devin CLI login are one account each, so each stands in for one row without a login of its own: the only row of its type, or, when there are several, the row named **`codex`** (**`devin`**). Every other row signs in itself instead of quietly running on that account - adding a second codex row to a setup whose only row, **`chatgpt`**, ran on the Codex CLI login leaves **`chatgpt`** unsigned too, until it signs in or is renamed **`codex`**. The startup log, **`foxxycode --dry-run`**, **`foxxycode providers list`** and the Settings row name such a row and the row the CLI login serves, and **`--devin-cli`** refuses a row the Devin CLI login does not serve.

The rows stay apart where they are shown too: the usage panel heading and the console's **`/usage`** name the row next to the brand (**`Codex · codex-work`**) unless the row is named after its type, and a NeuralDeep sign-in labels its key on the hub with the row (**`foxxycode @ host (nd-tech)`**).

### Local OpenAI-compatible servers (Ollama, llama.cpp, LM Studio)
Use **`type: openai`** and set **`api_base`** to an OpenAI-compatible base URL that already includes **`/v1`**, for example **`http://localhost:11434/v1`** for Ollama.

### OpenRouter-style aggregators (OpenRouter, RouterAI)
An aggregator that copies OpenRouter's API is a **`type: openai`** row with its **`api_base`** (**`https://openrouter.ai/api/v1`** for OpenRouter, **`https://routerai.ru/api/v1`** for RouterAI). Its model ids carry the vendor in front:

```yaml
providers:
  - name: "openrouter"
    type: "openai"
    api_base: "https://openrouter.ai/api/v1"
    api_key: "${OPENROUTER_API_KEY}"
models:
  - model: "openrouter/qwen/qwen3.8-flash"
    reasoning_default: "medium"
```

FoxxyCode reads the reasoning levels of such an id from the model behind the vendor, so **`openrouter/qwen/qwen3.8-flash`** offers the levels of **`qwen3.8-flash`**. The aggregator's model listing names the request parameters each model takes (**`supported_parameters`**), and FoxxyCode reads it together with the model's context window. When the listing names the unified **`reasoning`** object and not **`reasoning_effort`**, the chosen level goes out as **`reasoning: {"effort": "<level>"}`** and **`off`** as **`reasoning: {"enabled": false}`**; the Qwen3 **`chat_template_kwargs`** switch goes only to a server whose listing names it or lists nothing. The model's reasoning comes back in the **`reasoning`** field of the answer and shows in the chat like any other, with the tokens the aggregator reports for it (**`usage.completion_tokens_details.reasoning_tokens`**) next to its duration ([Web UI](../surfaces/web-ui.md#transcript-message-types)).

## Shared retry allowance

With the default 10 extra attempts, a streamed model that stays completely silent gets about 55 minutes 30 seconds: 11 requests capped at 90 seconds each, plus 39 minutes of stall pauses (1 minute, 3 minutes, then seven 5-minute pauses). Network failures can exhaust the same allowance sooner. The one-hour `llm_stall_retry_max_wait_ms` bounds pauses, not the time spent inside requests. A retry count explicitly saved in an existing config still overrides the default.

An explicit `agent.max_turns: 0` also disables the step limit when inherited through a YAML
merge (`<<`) or anchor; an explicit value on `agent` overrides the merged value.

Transport failures, empty answers and first-token reissues share `agent.llm_retry_max` extra attempts per model step (default 10). Both the immediate first-token replay and later reissues after a stall wait spend this allowance; `llm_stall_retry_max_wait_ms` also limits the time spent waiting. Tool progress or a new follow-up starts a new allowance. No-answer recovery replays the frozen request before adding one no-answer nudge; it preserves prompt-cache prefixes and does not consume `max_turns`. An exhausted allowance ends the retry, including a provider outage. Interrupted answers instead use the separate `llm_continue_max` turn budget and keep their existing continuation delays, even when `llm_retry_max` is zero. Loop guards, Stop hooks, fallback chains and quota-reset waits keep their own limits.

`/compact --model <id>` and `compact_context.model` override the summarizer for one call. The configured chain remains as fallback. Settings offers configured logical models, including unsaved edits.

Provider account usage sources are `neuraldeep`, `codex` and `devin`. `usage_limits_panel: false` disables their reads as well as the UI and console display. Codex and Devin use their managed login; explicit credentials that shadow it do not report unrelated subscription quotas.

## Automatic compaction and shared servers

`compaction.auto_enable` defaults to `true`. Set it to `false` to disable the threshold trigger while retaining `/compact` and the Context popover action. `compaction.enable` remains the master switch for both. See [Upgrading from OpenCode](../features/compaction.md#upgrading-from-opencode) for existing configurations.

`mcp.idle_timeout_seconds` defaults to 300; 0 stops an unheld server immediately. Long-running surfaces keep global servers alive until process exit. Project and `${CWD}` declarations share a connection only within their canonical workspace.

`httpserver.remotes[]` may specify `name`, `url` and an optional `token`, usually `${ENV}`. The configuration API returns that token to browsers; the console uses it unless `--remote-token` overrides it. A relay exposes only its `swarm` and `logger` settings and uses `swarm.cors` for browser origins.

### Compatible provider client identity

For OpenAI-compatible and Anthropic-compatible providers, omit
`providers[].user_agent` or leave it empty to keep the provider SDK identity
(`OpenAI/Go` or `Anthropic/Go`). The explicit `openai` and `anthropic` values also
keep the current protocol's SDK identity, including after switching provider type.
Select `foxxycode` to send
`Foxxycode/<running version>`, using `dev` in an unstamped build. It applies to
completion requests and model listing, including the unsaved provider preview.
Other provider types ignore this setting. In Settings, open an OpenAI-compatible
or Anthropic-compatible provider, expand **Advanced settings** and choose
**User-Agent**; save the provider to apply it to new calls.
