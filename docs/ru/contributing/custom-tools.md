# Руководство по собственным инструментам

## Обзор

Агент открывает свои возможности LLM через **реестр инструментов** (`internal/tools`). Каждое
действие агента - чтение файлов, запуск команд, поиск по коду - реализовано как инструмент. Это
руководство объясняет, как добавить новые встроенные инструменты прямо в бинарник агента.

Чтобы добавить инструменты, не меняя исходный код агента, используйте вместо этого
[MCP-серверы](../features/mcp.md).

## Как устроена система инструментов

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

LLM получает список **определений** инструментов (имя, описание, JSON Schema). Когда LLM решает
вызвать инструмент, агент выполняет его и возвращает результат в диалог.

## Структура `Tool`

Каждый инструмент - значение типа `tools.Tool`, псевдонима для `tooling.Tool`, который определён в
[`internal/tooling/tool.go`](../../../internal/tooling/tool.go).

```go
type Tool struct {
    Definition llm.ToolDefinition

    // RequiresPermission indicates the tool needs user approval before running.
    RequiresPermission bool

    Execute func(ctx context.Context, argsJSON string, env *Env) (string, error)
}
```

### `llm.ToolDefinition`

Именно это видит LLM.

```go
type ToolDefinition struct {
    Name        string      `json:"name"`
    Description string      `json:"description"`
    InputSchema interface{} `json:"input_schema"` // JSON Schema object
}
```

- `Name` - уникальный идентификатор в snake_case, например `fetch_url`, `git_log`;
- `Description` - описание простым английским языком; по нему LLM решает, когда вызывать инструмент;
- `InputSchema` - стандартная [JSON Schema](https://json-schema.org/), которая описывает аргументы инструмента.

### `tools.Env`

Структура `Env` передаётся в каждый вызов `Execute` и даёт контекст сессии.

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

Относительные пути отсчитывайте от `env.CWD`. Чтобы превратить пути, которые передал пользователь,
в абсолютные, используйте `tools.ResolvePath(path, env.CWD)`.

Если инструменту внутри `internal/tools/todo` нужно отправить клиенту состояние плана, вызовите `sendPlanUpdate(env, entries)` -
закрытую вспомогательную функцию пакета из `internal/tools/todo/planupdate.go`, которая перед отправкой проверяет `Sender` на nil.
Инструменты других пакетов вызвать её не могут. После `env.SetPlan(entries)` им также нужно вызвать `env.Sender.SendSessionUpdate(env.SessionID, acp.PlanUpdate{SessionUpdate: acp.UpdateTypePlan, Entries: entries})`, предварительно проверив `env.Sender != nil`; один `SetPlan` меняет состояние сессии, но не уведомляет клиента.

## Создание встроенного инструмента шаг за шагом

### 1. Определите действительно новую возможность

Полный пример `git_log` ниже добавляет возможность, которой раньше не было; не регистрируйте второе имя для существующего встроенного инструмента вроде `webfetch`. Если новая возможность загружает URL, не создавайте простой `http.DefaultClient`: он принимает частные и loopback-адреса, без проверки следует перенаправлениям и читает неограниченное тело. Реализуйте такую возможность внутри `internal/tools/web` рядом с защищённым клиентом и используйте его закрытые `send` и ограниченное чтение. Эти проверки намеренно не экспортируются, чтобы вызывающий код не мог обойти или продублировать их.

### 2. Задайте аргументы только для новой возможности

Новой возможности нужны собственные типизированные аргументы, декодируемые через `tooling.ParseArgs[T]`, а не нетипизированная map. Существующий инструмент `webfetch` уже принимает `url`, `timeout_seconds` и `max_chars`.

### 3. Реализуйте `Execute` с ограниченным вводом-выводом

Если возможности нужна функция `Execute`, декодируйте аргументы через `tooling.ParseArgs[T]`, учитывайте отмену `context.Context` и ограничивайте и время, и число прочитанных байтов. Доступ к частным сетям, политика перенаправлений и лимиты вывода принадлежат общему веб-клиенту.

### 4. Зарегистрируйте инструмент в `NewRegistryForEnvironment()`

Откройте `internal/tools/export.go` и добавьте `r.Register(...)` внутри `NewRegistryForEnvironment()` (или зарегистрируйте инструмент из вспомогательной функции вроде `internal/tools/fs/register.go`, если расширяете набор инструментов файловой системы).

```go
func NewRegistryForEnvironment(cfg *config.Config, environment platform.Environment) *Registry {
    r := tooling.NewRegistry()
    // ...
    r.Register(gitLogTool()) // <-- add here
    registerSchedulerTools(r, cfg)
    return r
}
```

Это всё. После пересборки (`go build ./...`) LLM увидит новый инструмент.

## Справочник по полям инструмента

### Видимость в режимах "План" и "Агент"

Видимость по режимам **не** настраивается в структуре `Tool`. Вместо этого `internal/agent/toolsets.go`
определяет список разрешённых инструментов `ToolSet`:

- режим **`agent`** использует **пустой** `ToolSet`, то есть работает **без фильтрации** - модели предлагается каждый инструмент из реестра, а инструменты MCP добавляются в конец;
- режим **`plan`** сужает встроенные инструменты **реестра** до фиксированного списка **`planToolNames`**: чтение репозитория и веба, `keep_result`, наблюдение за shell и фоновыми задачами, вопросы, `load_skill` (регистрируется только при включённом `skills.auto_discovery`), сохранение плана (`plan_write`, `plan_list`, `plan_read`), выход из режима "План" (`plan_exit`, исключается при `tools.plan_no_self_run`), чтение конфигурации (`config_get`, `config_changes`), `spawn_agent`, инструменты сессии вроде `compact_context` и `session_describe`, а также чтение SVN. Остальные встроенные инструменты (запись рабочей папки, инструменты todo, планировщик и т. п.) остаются зарегистрированными для согласованного выполнения, но **скрыты** от LLM. Определения инструментов **MCP** с подключённых серверов **всё равно добавляются** после этого фильтра, так же как в режиме "Агент".

Если новый встроенный инструмент должен быть безопасен для режима "План", добавьте его имя в `planToolNames` в `internal/agent/toolsets.go` и дополните `TestPlanToolSetFiltersToReadWebAndShell` в `internal/agent/react_test.go`.

### `RequiresPermission`

При `true` цикл ReAct перед вызовом инструмента останавливается и отправляет ACP-клиенту
уведомление `session/request_permission`. Выполнение продолжится только после того, как
пользователь одобрит вызов.

Ставьте `RequiresPermission: true` для:
- инструментов, которые запускают внешние процессы или команды оболочки;
- инструментов, которые удаляют или необратимо меняют данные за пределами явно читающих сценариев.

Сетевые инструменты могут обходиться `RequiresPermission: false`, если реализация сама обеспечивает защиту (например, проверки SSRF и ограничения размера ответа у `webfetch`). Сетевой инструмент, запрос которого модель формирует свободно, как `http_request`, ставит `RequiresPermission: true` и получает собственную ветку в проверке разрешений (`permission.HTTPRequestAllowedWithSession`), которая решает по адресу назначения и по тому, что несёт запрос.

Ставьте `RequiresPermission: false` для:
- операций только для чтения;
- записи внутри рабочей папки, если активный режим разрешений и регистрация инструмента уже их разрешают.

## JSON Schema для `InputSchema`

`InputSchema` - стандартный объект JSON Schema. Самые частые шаблоны приведены ниже.

### Обязательное строковое поле

```go
"url": map[string]interface{}{
    "type":        "string",
    "description": "URL to fetch",
},
```

### Необязательное целочисленное поле со значением по умолчанию

```go
"timeout_seconds": map[string]interface{}{
    "type":        "integer",
    "description": "Timeout in seconds (default: 30)",
},
```

### Поле-перечисление

```go
"method": map[string]interface{}{
    "type":        "string",
    "enum":        []string{"GET", "POST", "PUT", "DELETE"},
    "description": "HTTP method",
},
```

### Логическое поле

```go
"follow_redirects": map[string]interface{}{
    "type":        "boolean",
    "description": "Follow HTTP redirects (default: true)",
},
```

### Пометка обязательных полей

```go
"required": []string{"url", "method"},
```

## Полный пример - инструмент `git_log`

Ниже полный, готовый к работе пример инструмента, который запускает `git log` в рабочей
папке и возвращает отформатированную сводку.

Файл **`internal/tools/git.go`**.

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

Затем в `export.go`.

```go
r.Register(gitLogTool())
```

## Чек-лист

Перед отправкой нового инструмента проверьте:

- [ ] имя инструмента уникально и следует соглашению `snake_case`;
- [ ] описание ясно объясняет, что делает инструмент и когда его использовать;
- [ ] все обязательные поля перечислены в `InputSchema.required`;
- [ ] у необязательных полей есть разумные значения по умолчанию, указанные в их описании;
- [ ] если инструмент должен быть виден в режиме **План**, его имя добавлено в `planToolNames` в `internal/agent/toolsets.go`, а `TestPlanToolSetFiltersToReadWebAndShell` в `internal/agent/react_test.go` дополнен;
- [ ] `RequiresPermission` равно `true` для разрушительных команд оболочки и записи чувствительных данных;
- [ ] `Execute` возвращает `("", error)` при ошибках разбора аргументов;
- [ ] `Execute` возвращает `(errorMessage, nil)` при сбоях во время выполнения, чтобы LLM их видела;
- [ ] конструктор инструмента зарегистрирован в `NewRegistryForEnvironment()`;
- [ ] `go build ./...` и `go test ./...` проходят.

## Встроенные инструменты плана и todo

Чек-листом управляют семь инструментов **`foxxycode_`** (`internal/tools/todo`). Изменения плана
отправляют `session/update` с содержимым **`plan`**. Эти инструменты регистрируются для каждой сессии, но **предлагаются LLM только в режимах `agent` и `debug`** (режим плана скрывает их через `ToolSet`).

| Имя инструмента | Назначение |
|-----------|---------|
| **`foxxycode_todo_plan_read`** | Возвращает активный план в виде markdown-чек-листа (`{}`); если активного плана нет, возвращает однострочную пометку с именем **`foxxycode_todo_plan_replace`** вместо пустой строки. |
| **`foxxycode_todo_plan_replace`** | Заменяет весь план (`markdown`). Отклоняется, пока есть незавершённая строка, если сначала не вызвать **`foxxycode_todo_plan_archive`**. Завершённые списки перед заменой архивируют **`todos/active.md`**. |
| **`foxxycode_todo_plan_archive`** | Помечает каждую незавершённую строку как **`completed`**, записывает **`todos/archive/plan_<unix_seconds>.md`**, если задан **`SessionDir`**, очищает план в памяти и отправляет пустой **`plan`**. |
| **`foxxycode_todo_item_add`** | Добавляет строку в конец или вставляет её (`content`, необязательные `status` и `after_index`; `-1` вставляет в начало). |
| **`foxxycode_todo_item_remove`** | Удаляет строку (`index`). |
| **`foxxycode_todo_item_update`** | Изменяет строку (`index` плюс **`content`** и/или **`status`**). Допустимые статусы - `pending`, `in_progress`, `completed`, `failed`, `cancelled`. |
| **`foxxycode_todo_item_move`** | Переставляет строку (`from_index`, `to_index`; индексы считаются с учётом удаления строки со старого места). |

Пример полной замены.

```json
{
  "markdown": "- [ ] Read existing code\n- [ ] Write tests\n- [ ] Implement feature\n- [ ] Update docs"
}
```

Пример смены статуса.

```json
{ "index": 0, "status": "in_progress" }
```

Редакторы с поддержкой ACP показывают состояния плана в своём интерфейсе. Маркеры Markdown примерно соответствуют статусам из таблицы.

| Символ | Статус |
|--------|--------|
| `[ ]` | pending |
| `[>]` | in_progress |
| `[x]` | completed |
| `[!]` | failed |
| `[-]` | cancelled |

## Альтернатива - MCP-серверы

Чтобы добавить инструменты, не меняя исходный код агента (например, инструменты для конкретного
проекта, сторонние интеграции или инструменты на других языках), используйте
[интеграцию с MCP-серверами](../features/mcp.md).

Инструменты MCP регистрируются во время работы с префиксом `serverName__toolName`. Их определения
добавляются в режимах agent, plan и debug, а не фильтруются через встроенный список разрешённых для плана,
а их вызовы не используют встроенный запрос `RequiresPermission`. Применяйте выключатели серверов и
инструментов и принцип минимальных привилегий из [модели разрешений MCP](../features/mcp.md#модель-разрешений).

<!-- docsgen:source sha256=8a02f394ab917000 -->

<!-- docsgen:source sha256=236e27eb8ec2d43e -->
