# Custom Tools Guide

## Overview

The agent uses a **tool registry** (`internal/tools`) to expose capabilities to the LLM. Every
action the agent can take — reading files, running commands, searching code — is implemented as
a tool. This guide explains how to add new built-in tools directly to the agent binary.

If you want to add tools without modifying the agent source, use
[MCP servers](../features/mcp.md) instead.

---

## How the Tool System Works

```
User prompt
    │
    ▼
ReAct loop (internal/agent/react.go)
    │
    ├── tools.NewRegistryForEnvironment(cfg, env) registers builtins (internal/tools/export.go)
    │
    ├── Registry.AllToolDefinitions()
    │
    ├── FilterToolDefinitions(..., ToolSetForMode(mode))  ← internal/agent/toolsets.go
    │
    ├── (agent, plan, or debug mode, never ask or docs) append MCP tool definitions
    │
    ├── narrow to the session's toolset (its /toolset pick, else models[].toolset)  ← internal/agent/toolsets.go
    │
    ├── passes tool definitions to LLM via provider.Stream()
    │
    └── on tool_call in LLM response:
            │
            ├── permission check (ACP)
            │
            └── registry.Execute(name, argsJSON, env)  →  tool.Execute()
```

The LLM receives a list of tool **definitions** (name, description, JSON Schema). When the LLM
decides to call a tool, the agent executes it and feeds the result back into the conversation.

---

## The `Tool` Struct

Every tool is a value of type `tools.Tool`, a type alias for `tooling.Tool` defined in
[`internal/tooling/tool.go`](../../internal/tooling/tool.go):

```go
type Tool struct {
    Definition llm.ToolDefinition

    // RequiresPermission indicates the tool needs user approval before running.
    RequiresPermission bool

    Execute func(ctx context.Context, argsJSON string, env *Env) (string, error)
}
```

### `llm.ToolDefinition`

This is what the LLM sees:

```go
type ToolDefinition struct {
    Name        string      `json:"name"`
    Description string      `json:"description"`
    InputSchema interface{} `json:"input_schema"` // JSON Schema object
}
```

- `Name` - unique snake_case identifier, e.g. `fetch_url`, `git_log`
- `Description` - plain English description; the LLM uses this to decide when to call the tool
- `InputSchema` - standard [JSON Schema](https://json-schema.org/) describing the tool's arguments

### `tools.Env`

The `Env` struct is passed to every `Execute` call and provides session context:

```go
type Env struct {
    CWD              string   // session working directory
    PermissionMode   string   // "ask", "accept_edits", or "bypass"
    CommandAllowlist []string // commands that skip permission checks

    // Plan/todo support (always populated by the ReAct agent):
    SessionID string                      // current session ID
    Sender    acp.UpdateSender            // sends session/update to connected ACP client
    GetPlan   func() []acp.PlanEntry      // read current todo list
    SetPlan   func([]acp.PlanEntry)       // replace todo list
}
```

Use `env.CWD` as the base for relative paths. Use `tools.ResolvePath(path, env.CWD)` to convert
user-supplied paths to absolute paths.

If a tool inside `internal/tools/todo` wants to push plan state to the client, call `sendPlanUpdate(env, entries)` - a
package-private helper in `internal/tools/todo/planupdate.go` that nil-checks `Sender` before sending. Tools in other
packages cannot call it. After `env.SetPlan(entries)`, they must also call `env.Sender.SendSessionUpdate(env.SessionID, acp.PlanUpdate{SessionUpdate: acp.UpdateTypePlan, Entries: entries})`, guarded by `env.Sender != nil`; `SetPlan` alone changes session state without notifying the client.

---

## Step-by-Step: Creating a Built-in Tool

### 1. Define a genuinely new capability

The complete `git_log` example below adds a capability that does not already exist; do not register a second name for an existing built-in such as `webfetch`. When a new capability fetches a URL, do not build a raw `http.DefaultClient`: it would accept private and loopback addresses, follow redirects unchecked and read an unbounded body. Implement that capability inside `internal/tools/web` beside the guarded client and reuse its private `send` and bounded-reader path; those guards are deliberately not exported for callers to bypass or duplicate.

### 2. Define arguments only for a new capability

A new capability needs its own typed arguments, decoded with `tooling.ParseArgs[T]`, rather than an untyped map. The existing `webfetch` tool already takes `url`, `timeout_seconds` and `max_chars`.

### 3. Implement `Execute` with bounded I/O

When your capability does need an `Execute` function, decode with `tooling.ParseArgs[T]`, honor `context.Context` cancellation and bound both the time and the bytes read. Private-network access, redirect policy and output limits belong in the shared web client.

### 4. Register the tool in `NewRegistryForEnvironment()`

Open `internal/tools/export.go` and add `r.Register(...)` inside `NewRegistryForEnvironment()` (or register from a helper such as `internal/tools/fs/register.go` if you are extending the filesystem bundle).

```go
func NewRegistryForEnvironment(cfg *config.Config, environment platform.Environment) *Registry {
    r := tooling.NewRegistry()
    // ...
    r.Register(gitLogTool()) // <-- add here
    registerSchedulerTools(r, cfg)
    return r
}
```

That's it. After rebuilding (`go build ./...`), the LLM will see the new tool.

---

## Tool Fields Reference

### Plan vs agent exposure

Mode-specific visibility is **not** configured on the `Tool` struct. Instead, `internal/agent/toolsets.go`
defines a `ToolSet` allowlist:

- **`agent`** mode uses an **empty** `ToolSet`, which means **no filtering** - every tool in the registry is advertised, and MCP tools are appended.
- **`plan`** mode filters **registry** builtins to the fixed **`planToolNames`** allowlist: repository and web reads, `keep_result`, shell and background observation, questions, `load_skill` (registered only while `skills.auto_discovery` is on), plan persistence (`plan_write`, `plan_list`, `plan_read`), leaving plan mode (`plan_exit`, omitted under `tools.plan_no_self_run`), read-only configuration inspection (`config_get`, `config_changes`), `spawn_agent`, session tools such as `compact_context` and `session_describe`, and read-only SVN additions. Other builtins (workspace writes, todo tools, scheduler, etc.) stay registered for execution consistency but are **hidden** from the LLM. **MCP** tool definitions from connected servers are **still appended** after that filter, same wiring as agent mode.

When you add a new built-in that should be plan-safe, append its name to `planToolNames` in `internal/agent/toolsets.go` and extend `TestPlanToolSetFiltersToReadWebAndShell` in `internal/agent/react_test.go`.

### `RequiresPermission`

When `true`, the ReAct loop pauses before calling the tool and sends a
`session/request_permission` notification to the ACP client. The user must approve the call
before execution proceeds.

Use `RequiresPermission: true` for:
- Tools that execute external processes or shell commands
- Tools that delete or irreversibly modify data outside clearly read-only flows

Network tools may still use `RequiresPermission: false` when the implementation enforces its own guardrails (for example SSRF checks and response size limits on `webfetch`). A network tool whose request the model shapes freely, like `http_request`, sets `RequiresPermission: true` and gets its own branch in the gate (`permission.HTTPRequestAllowedWithSession`), which decides on the destination and on what the request carries.

Use `RequiresPermission: false` for:
- Read-only operations
- Writes within the working directory, when the active permission mode and the tool's registration already allow them

---

## JSON Schema for `InputSchema`

`InputSchema` is a standard JSON Schema object. The most common patterns:

### Required string field

```go
"url": map[string]interface{}{
    "type":        "string",
    "description": "URL to fetch",
},
```

### Optional integer field with default

```go
"timeout_seconds": map[string]interface{}{
    "type":        "integer",
    "description": "Timeout in seconds (default: 30)",
},
```

### Enum field

```go
"method": map[string]interface{}{
    "type":        "string",
    "enum":        []string{"GET", "POST", "PUT", "DELETE"},
    "description": "HTTP method",
},
```

### Boolean field

```go
"follow_redirects": map[string]interface{}{
    "type":        "boolean",
    "description": "Follow HTTP redirects (default: true)",
},
```

### Marking required fields

```go
"required": []string{"url", "method"},
```

---

## Complete Example: `git_log` Tool

Below is a complete, production-ready example of a tool that runs `git log` in the working
directory and returns a formatted summary.

**`internal/tools/git.go`:**

```go
package tools

import (
    "bytes"
    "context"
    "fmt"
    "io"
    "os/exec"
    "strings"
    "time"

    "github.com/hijera/foxxycode-agent/internal/llm"
    "github.com/hijera/foxxycode-agent/internal/tooling"
)

func gitLogTool() *Tool {
    return &Tool{
        Definition: llm.ToolDefinition{
            Name:        "git_log",
            Description: "Show recent git commit history for the working directory repository.",
            InputSchema: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "limit": map[string]interface{}{
                        "type":        "integer",
                        "description": "Number of commits to show (default: 10, maximum: 100)",
                    },
                    "branch": map[string]interface{}{
                        "type":        "string",
                        "description": "Branch name (default: current branch)",
                    },
                },
            },
        },
        RequiresPermission: false,
        Execute:            executeGitLog,
    }
}

type gitLogArgs struct {
    Limit  int    `json:"limit"`
    Branch string `json:"branch"`
}

type cappedWriter struct {
    w         io.Writer
    remaining int64
    truncated bool
}

func (w *cappedWriter) Write(p []byte) (int, error) {
    original := len(p)
    if w.remaining <= 0 {
        w.truncated = w.truncated || len(p) > 0
        return original, nil
    }
    if int64(len(p)) > w.remaining {
        p = p[:w.remaining]
        w.truncated = true
    }
    w.remaining -= int64(len(p))
    if len(p) == 0 {
        return original, nil
    }
    _, err := w.w.Write(p)
    return original, err
}

func executeGitLog(ctx context.Context, argsJSON string, env *Env) (string, error) {
    args, err := tooling.ParseArgs[gitLogArgs](argsJSON)
    if err != nil {
        return "", err
    }

    limit := min(max(args.Limit, 0), 100)
    if limit == 0 {
        limit = 10
    }
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()

    target := "HEAD"
    if args.Branch != "" {
        if strings.HasPrefix(args.Branch, "-") {
            return "", fmt.Errorf("invalid branch %q", args.Branch)
        }
        target = args.Branch
    }
    resolve := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "--end-of-options", target+"^{commit}")
    resolve.Dir = env.CWD
    var resolveErr bytes.Buffer
    resolve.Stderr = &resolveErr
    commitID, err := resolve.Output()
    if err != nil {
        return fmt.Sprintf("resolve branch failed: %v\n%s", err, resolveErr.String()), nil
    }

    cmd := exec.CommandContext(ctx, "git", "log",
        fmt.Sprintf("--max-count=%d", limit), "--oneline", "--decorate",
        strings.TrimSpace(string(commitID)), "--")
    cmd.Dir = env.CWD

    var out bytes.Buffer
    bounded := &cappedWriter{w: &out, remaining: 64 * 1024}
    cmd.Stdout = bounded
    cmd.Stderr = bounded

    if err := cmd.Run(); err != nil {
        return fmt.Sprintf("git log failed: %v\n%s", err, out.String()), nil
    }

    result := out.String()
    if result == "" {
        return "(no commits)", nil
    }
    if bounded.truncated {
        result += "\n[output capped at 64 KiB]"
    }
    return result, nil
}
```

Then in `export.go`:

```go
r.Register(gitLogTool())
```

---

## Checklist

Before submitting a new tool, verify:

- [ ] Tool name is unique and follows `snake_case` convention
- [ ] Description clearly explains what the tool does and when to use it
- [ ] All required fields are listed in `InputSchema.required`
- [ ] Optional fields have sensible defaults documented in their description
- [ ] If the tool must be visible in **plan** mode, add its name to `planToolNames` in `internal/agent/toolsets.go` and extend `TestPlanToolSetFiltersToReadWebAndShell` in `internal/agent/react_test.go`
- [ ] `RequiresPermission` is set to `true` for destructive shell commands or sensitive writes
- [ ] `Execute` returns `("", error)` for argument parsing failures
- [ ] `Execute` returns `(errorMessage, nil)` for runtime failures so the LLM can see them
- [ ] The tool constructor is registered in `NewRegistryForEnvironment()`
- [ ] `go build ./...` and `go test ./...` pass

---

## Built-in Plan / Todo Tools

Seven **`foxxycode_`** tools (`internal/tools/todo`) drive the checklist. Plan mutations emit
`session/update` with **`plan`** payloads. They are registered for every session but **only advertised to the LLM in `agent` and `debug` modes** (plan mode hides them via `ToolSet`).

| Tool name | Purpose |
|-----------|---------|
| **`foxxycode_todo_plan_read`** | Return the markdown checklist rendering of the active plan (`{}`); when no plan is active, a one-line note naming **`foxxycode_todo_plan_replace`**, not an empty string. |
| **`foxxycode_todo_plan_replace`** | Swap the entire plan (`markdown`). Rejected while any row is unfinished unless you **`foxxycode_todo_plan_archive`** first. Completed lists archive **`todos/active.md`** before swapping. |
| **`foxxycode_todo_plan_archive`** | Mark every unfinished row **`completed`**, write **`todos/archive/plan_<unix_seconds>.md`** when **`SessionDir`**, clear in-memory plan, emit empty **`plan`**. |
| **`foxxycode_todo_item_add`** | Append or insert (`content`, optional `status`, optional `after_index`; `-1` prepends). |
| **`foxxycode_todo_item_remove`** | Drop a row (`index`). |
| **`foxxycode_todo_item_update`** | Mutate (`index` plus **`content`** and/or **`status`**). Status enum is `pending`, `in_progress`, `completed`, `failed`, `cancelled`. |
| **`foxxycode_todo_item_move`** | Re-order (`from_index`, `to_index`; indices apply after deletion semantics). |

Example wholesale replace:

```json
{
  "markdown": "- [ ] Read existing code\n- [ ] Write tests\n- [ ] Implement feature\n- [ ] Update docs"
}
```

Example status bump:

```json
{ "index": 0, "status": "in_progress" }
```

ACP-capable editors map plan states to their UI. Markdown markers map roughly to:

| Symbol | Status |
|--------|--------|
| `[ ]` | pending |
| `[>]` | in_progress |
| `[x]` | completed |
| `[!]` | failed |
| `[-]` | cancelled |

---

## Alternative: MCP Servers

If you want to add tools without modifying the agent source (e.g. for project-specific tools,
third-party integrations, or tools in other languages), use the
[MCP server integration](../features/mcp.md).

MCP tools are registered at runtime with the prefix `serverName__toolName`. Their definitions are
appended in agent, plan and debug modes rather than filtered through the built-in plan allowlist,
and their calls do not use the built-in `RequiresPermission` prompt. Use the server/tool disable
switches and least-privilege servers described by the [MCP permission model](../features/mcp.md#permission-model).
