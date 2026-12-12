# Агент ReAct - проектная спецификация

## Роль в FoxxyCode

FoxxyCode устроен как **харнес плюс исполняющий движок**. Этот документ описывает движок:

- **цикл ReAct** в `internal/agent`, который превращает промпты и инструменты в ходы с потоковой передачей;
- поведение **агента для программирования** по умолчанию - реестр инструментов, режимы `agent`, `plan`, `docs`, `ask` и `debug`, проверки разрешений.

Тот же харнес может работать с более узким набором инструментов или с другими клиентами (автоматизация, а не только IDE).

Описанные ниже поток ReAct и контракт сообщений остаются неизменными для любой сессии, работающей по ACP.

## Что такое ReAct?

ReAct (Reasoning + Acting) - агентная парадигма, в которой LLM чередует:
- **Мысль** - внутреннее рассуждение о том, что делать дальше;
- **Действие** - вызов инструмента или вывод результата;
- **Наблюдение** - получение результата действия.

Исходная статья - https://arxiv.org/abs/2210.03629

## Реализация цикла ReAct

### Структура системного промпта

Встроенные шаблоны собираются из манифестов и фрагментов Go **`text/template`** в **`internal/prompts/sections/<mode>/`** для **agent**, **plan**, **docs**, **ask** и **debug**. Варианты фрагментов разрешаются по slug настроенной ссылки на модель, нейтральному к провайдеру slug API-модели и семейству. Настроенный **`prompts.dir`** сохраняет прежние переопределения целых файлов (**`agent.md`**, **`plan.md`**, **`docs.md`** и **`ask.md`**, а также варианты через точку).

После рендеринга порядок примерно повторяет markdown-файлы.

```
[Intro + Mode + How to work / How to plan]
Working directory: {{.CWD}}

{{if .Tools}}
## Available tools
{{.Tools}}
{{end}}

{{if .Skills}} ... skill catalog + always-active/glob-matched bodies
          (invoked /name bodies are injected into the user message instead) ... {{end}}

{{if .Memory}}
## Session memory
{{.Memory}}
{{end}}

<environment_context>
<os>...</os>
<arch>...</arch>
<shell>...</shell>
</environment_context>
```

Блок окружения добавляется вне настраиваемого шаблона, поэтому собственный промпт не может случайно опустить сведения об ОС и оболочке. Метаданные проекта редактора добавляются так же: читаемые файлы из **`.idea`** и **`.vscode`** рабочей папки становятся блоками **`<intellij_idea_project_context>`** и **`<vscode_project_context>`** (**`internal/idehost/project_context.go`**, через API сессии), ограниченными по размеру каждого файла и в сумме и оформленными как данные, а не инструкции. Снимки редактора и терминала форматирует **`internal/idehost`**; агент только добавляет его аннотации контекста.

### Системный промпт заморожен на весь ход

Системное сообщение рендерится **один раз за ход** функцией **`buildSystemPromptParts`**
(**`internal/agent/system_prompt.go`**), и каждый шаг цикла ReAct затем отправляет это же
сообщение байт в байт. Между шагами **`messages[0]`** никто не переписывает.

Причина в кэше промптов у провайдера. Провайдер кэширует запрос по **префиксу** (сначала определения
инструментов, затем сообщения с начала), и первый байт, отличающийся от предыдущего запроса,
выбрасывает всё закэшированное после него. Системное сообщение стоит перед всем диалогом, поэтому
часы с секундами или строка чек-листа, которую только что переписал инструмент, раньше заставляли
историю в пятьдесят тысяч токенов выглядеть новой при каждом запросе. Шлюз Alibaba кэширует блоками
по 1024 токена; отличие внутри первого блока оставляет **`cached_tokens`** нулевым, сколько бы
одинаковой истории ни шло дальше.

### Блок контекста хода

То, что всё-таки меняется во время хода, идёт **после** повторно отправляемой истории, одним
замыкающим сообщением `user`, которое собирает **`buildTurnContext`** (**`internal/agent/turn_context.go`**).

```
<turn_context>
Runtime state refreshed by FoxxyCode for this step. It is not a message from the user; do not answer it, just take it into account.

## Current UTC time
2026-09-15T11:39:03Z

## Current todo checklist
- [ ] ...

## Long-term memory
Already on disk:
- ...
</turn_context>
```

- **текущее время**, всегда. Оно фиксируется один раз при рендеринге промпта хода и используется
  каждым шагом этого хода, потому что канал провайдера повторяет шаг, который ничего не выдал, и этот
  повтор должен быть тем же запросом, что и неудачный, байт в байт (*Empty-assistant re-issue* в разделе
  [Шаги цикла](#шаги-цикла));
- **чек-лист задач** (markdown из **`internal/tools/todo.FormatPlanMarkdown`** по
  **`session.Plan`**), если он есть у сессии, чтобы вызов **`foxxycode_todo_*`** в этом ходе
  отразился уже на следующем шаге;
- **Git workspace** с основным checkout и веткой по умолчанию. Он кэшируется, пока cwd сессии не меняется,
  поэтому следующие шаги сохраняют этот контекст даже после вытеснения старых результатов инструментов;
- **отчёт субагента памяти** за этот ход, если включена долговременная память
  ([memory.md](../features/memory.md)). Найденное в памяти меняется от хода к ходу, поэтому, если
  рендерить его в системное сообщение, **`messages[0]`** становился бы новым на каждом ходе, и каждый
  раз пропадал бы закэшированный диалог. Отчёт попадает в блок на первом запросе, если запуск
  завершился в пределах **`memory.wait_seconds`**, иначе на одном из следующих шагов, и остаётся до
  конца хода; слот **`{{.Memory}}`** в шаблонах содержит только заметки сессии;
- **фоновые задачи, которые ещё выполняются** в этой сессии, по строке на задачу в формулировке
  **`background_list`** (**`backgroundTasksSection`**, [background-tasks.md](../features/background-tasks.md)),
  чтобы модель без лишнего вызова знала, что оставила работать. Завершённые и системные задачи в
  список не попадают, а при **`tools.background.enable`**, равном false, раздел не пишется.

Блок никогда не сохраняется. Он добавляется на границе отправки **`provider.Stream`**, рядом с
проекцией вытеснения результатов read/grep, и рабочий срез сообщений, к которому цикл продолжает
добавлять сообщения, его никогда не видит. Поэтому некэшированными остаются только последние
несколько сотен токенов запроса, а диалог перед ними попадает в кэш.

**Правила, которое активирует вызов инструмента**, в блоке нет. Это glob-правило, чей шаблон
совпадает с файлом, который вызов читает или пишет, или вложенные **`AGENTS.md`** и **`DESIGN.md`**
папок, в которые вызов заходит. Такое правило передаётся в **результате этого вызова** (**`toolCallRules`**, **`internal/agent/rules_activation.go`**)
и хранится в собственном поле **`Rules`** строки транскрипта, чтобы вывод, который показывает интерфейс
и который заменяет вытеснение результатов, оставался выводом самого инструмента; с содержимым оно
соединяется только на той же границе отправки (**`withToolRules`**). Записанное один раз вместе с
результатом, правило повторяется байт в байт каждым следующим запросом, тогда как блок отправлял бы
его заново на каждом шаге, а системный промпт следующего хода вобрал бы его в себя. Правило, которое
модель уже может прочитать с тем же текстом (в более раннем результате или сообщении, которое ещё
отправляется), повторно не прикрепляется; правило, которое убрало сжатие контекста или чей файл с тех
пор изменился, возвращается со следующим подходящим вызовом, а вызов над самим документом правила не
получает его обратно как правило. Блоки правил и инструкций самого системного промпта рендерятся один раз на поколение правил
сессии (**`standingParts`**, **`session.RulesPrompt`**), поэтому **`AGENTS.md`**, изменённый посреди
сессии, тоже не сдвигает **`messages[0]`**; сжатие контекста начинает следующее поколение.
См. [Правила и кэш промптов](../features/rules.md#правила-и-кэш-промпта).

Встроенные шаблоны по умолчанию не выводят **`UTCNow`** и **`TodoList`**, поэтому блок после истории
несёт часы и чек-лист режима agent. Пользовательский шаблон из **`prompts.dir`** может вывести оба
поля ценой этого кэша на каждом запросе. Тогда блок после истории не дублирует ни часы, ни чек-лист,
но содержит разделы, которые шаблон не выводит, включая рабочую папку Git, отчёт памяти, выполняющиеся
фоновые задачи и однократное обогащение `FirstPrompt`; блок отсутствует, когда ни один раздел не применим.

### Вторая половина - вытеснение результатов read/grep

Заморозка системного сообщения даёт только половину стабильного префикса. Вытеснение результатов
read/grep (**`internal/agent/result_eviction.go`**) пишет заглушки **в середину** повторно
отправляемой истории, и это так же надёжно сбрасывает кэш начиная с этого места. Со скользящим
рабочим окном по умолчанию так раньше происходило почти на каждом шаге, и диалог обрабатывался
заново каждый раз, даже при замороженном промпте. **`compaction.result_eviction.start_percent`** (по умолчанию 50)
откладывает проекцию, пока оценка контекста не достигнет этой доли **`max_context_tokens`** модели;
ниже порога история уходит ровно в том виде, в каком она уже есть у провайдера. Решение принимается
по **необрезанным** сообщениям, поэтому обрезка не может вернуть оценку ниже отметки и заставить
проекцию метаться между двумя формами. См.
[compaction.md](../features/compaction.md).

Форк держит ещё несколько вещей вне замороженного сообщения. Состояние редактора (**`<foxxycode_ide_context>`**, **`<foxxycode_terminal_context>`**) добавляется к **сообщению пользователя** хода и сохраняется вместе с ним, поэтому история только пополняется, а префикс не меняется. **Перезагрузка конфигурации** (**`config_commit`** / **`config_rollback`**) отрисовывает системное сообщение заново, потому что его секции инструментов, скилов и языка ответа описывали только что заменённую конфигурацию. **Запрос без инструментов** для принудительного ответа получает одноразовый системный промпт только для этого запроса. А **`collapseLoopDuplicates`** защиты от зацикливания намеренно не задерживается **`start_percent`**: история переписывается один раз на шаге карантина цикла, а со следующего шага проекция снова стабильна.

### Как прочитать попадание в кэш

Провайдеры сообщают закэшированную долю запроса как
**`usage.prompt_tokens_details.cached_tokens`** (OpenAI-совместимые) или
**`cache_read_input_tokens`** (Anthropic). FoxxyCode хранит её в
**`llm.Response.CachedInputTokens`**, части **`llm.Response.InputTokens`**, которое считает
весь промпт так же, как **`prompt_tokens`** у OpenAI, поэтому у Anthropic **`input_tokens`**,
**`cache_creation_input_tokens`** и **`cache_read_input_tokens`** складываются. Оба значения FoxxyCode
пишет в лог для каждого вызова.

```
export FOXXYCODE_LOG_LEVEL=debug   # or logger.levels: {agent: debug}
# msg="llm call usage" input_tokens=6044 cached_input_tokens=5120 output_tokens=12
```

Если в длинной сессии на втором шаге **`cached_input_tokens`** близко к нулю, значит, что-то
переписывает префикс. Большинство OpenAI-совместимых серверов вообще не отдают это поле, и тогда
оно равно нулю, хотя промаха нет.

### Представление агента

**Каждый системный промпт, который отправляет FoxxyCode, начинается с названия продукта.** Это предложение лежит в **`internal/prompts/identity.go`** как **`prompts.Identity`** (**`"You are FoxxyCode, an AI coding agent."`**), а ставит его туда **`prompts.WithIdentity`**.

Зачем это нужно. LLM-шлюз не может отличить одного OpenAI-совместимого клиента от другого по протоколу, поэтому шлюзы определяют источник трафика, сравнивая **начало системного промпта** с таблицей известных продуктов (**`"You are Claude Code…"`**, **`"You are Cline…"`**). Раньше FoxxyCode начинал промпт с общей фразы и поэтому был не виден в такой аналитике. Считайте **`prompts.Identity`** опубликованным контрактом. Шлюзы ищут подстроку **`you are foxxycode`**, и если её переформулировать, FoxxyCode молча выпадет из их отчётов, пока они не подстроятся.

Где она применяется:

- **`buildSystemPrompt`** (`internal/agent/system_prompt.go`), вокруг директивы языка и отрисованного шаблона; покрывает все режимы, собственный шаблон пользователя из **`prompts.dir`** и запасной вариант рендеринга;
- сжатие контекста (`internal/agent/compact.go`), потому что суммаризатор - отдельный запрос со своим системным промптом;
- вспомогательные промпты: заголовки сессий (`internal/agent/title.go`), описания заголовков чатов (`external/httpserver/foxxycode_foxxycode.go`), улучшение промпта (`external/httpserver/enhance_prompt.go`) и субагент памяти (`external/memory/agent.go`).

Тесты закрепляют два свойства (`internal/prompts/identity_test.go`, `internal/agent/identity_prompt_test.go`):

1. маркер попадает в **первые 220 символов**, потому что именно этот префикс проверяет шлюз, и длинный **`{{.CWD}}`** не должен его вытеснить;
2. строка встречается **ровно один раз**. В этом форке встроенные шаблоны намеренно остаются общими, а каждый промпт сессии начинается с директивы **`## Response language`**, достаточно длинной, чтобы собственное начало шаблона вышло за окно в 220 символов. Поэтому **`WithIdentity`** оборачивает директиву вместе с шаблоном и добавляет единственную строку представления. Промпты сжатия и заголовка вызывают **`WithIdentity`** без этой директивы. Брендирование самих шаблонов напечатало бы её дважды.

Собственному шаблону из **`prompts.dir`** **не** нужно называть FoxxyCode, строка добавляется в его начало автоматически.

### Вызов инструментов через Function Calling API

Современные LLM поддерживают нативный вызов функций и инструментов. Агент использует его вместо
текстового ReAct-промптинга:

1. Инструменты описываются объектами JSON Schema и передаются в API LLM;
2. LLM возвращает структурированные запросы на вызов инструментов (а не сырой текст);
3. Агент выполняет запрошенные инструменты;
4. Результаты добавляются в диалог как сообщения с ролью `tool`;
5. LLM продолжает рассуждать с результатами инструментов в контексте.

Такой подход надёжнее разбора текста, и его поддерживают все крупные провайдеры
(OpenAI, Anthropic, Ollama с совместимыми моделями).

### Структура сообщений диалога

```
messages: [
  { role: "system",    content: <system_prompt> },
  { role: "user",      content: <user_prompt> },
  { role: "assistant", content: "", tool_calls: [{ id: "call_1", name: "read", args: {...} }] },
  { role: "tool",      tool_call_id: "call_1", content: <file_contents> },
  { role: "assistant", content: "", tool_calls: [{ id: "call_2", name: "write", args: {...} }] },
  { role: "tool",      tool_call_id: "call_2", content: "OK" },
  { role: "assistant", content: <final_answer> }
]
```

### Шаги цикла

```
1. BUILD_MESSAGES
   - Load applicable skills and project rules for current context (separate prompt sections)
   - Build system prompt (template + TemplateData incl. TodoList snapshot)
   - Skill bodies are already in the history: on Run entry, before the user turn is persisted, Run appends the body of each skill the typed text invokes as `/name` to that message as a `<foxxycode_attachment kind="skill">` element (`invokedSkillBlocks`), so later requests replay the same bytes and the prefix cache holds. Surfaces leave the element out of the transcript (`mention.ForDisplay`, `stripFoxxyCodeAttachments.ts`); queued follow-ups get their skill bodies the same way.
   - Prepend system to session history (user turn already persisted on Run entry)

2. LLM_CALL
   - Send messages + tool definitions to LLM provider
   - Receive response: may contain text + tool_calls

3. STREAM_RESPONSE
   - For each text chunk: send session/update(agent_message_chunk)
   - For each tool_call: send session/update(tool_call, status=pending)

4. EXECUTE_TOOLS (if any tool calls)
   - For each tool_call sequentially inside one assistant message:
     a. Send session/update(tool_call_update, status=in_progress)
     b. If requires permission: session/request_permission -> wait for response
     c. Execute tool (built-in or MCP)
     d. Send session/update(tool_call_update, status=completed|failed, content=result)
     e. Append tool result to conversation history

5. SEND_BOUNDARY
   - Next loop iteration repeats from step 2 with the same frozen messages[0]
   - Refresh only the trailing <turn_context> at the provider send boundary

6. CHECK_COMPLETION
   - If no tool calls in last response -> DONE (stopReason: end_turn)
   - If turn_count >= max_turns -> DONE (stopReason: max_turns;
     the turn's stop notice names the key that set the limit). max_turns defaults
     to 165; an explicit 0 disables the step limit
   - Otherwise -> back to step 2

   Loop guard (**`agent.loop_guard`**, default on) can end the turn earlier:
   - A streamed response repeating the same passage **`loop_stream_repeat_cycles`** times
     in a row (answer text or reasoning) has its stream cancelled. The repeated run is
     stripped from the stored message, so it is never replayed to the model.
   - A tool call repeated **`loop_tool_repeat_limit`** times with identical canonical
     arguments is not executed; the model gets a result explaining why.
   - A whole *sequence* of calls repeated **`loop_tool_cycle_repeats`** times is not
     executed either. This is what catches a model rotating through several calls
     (read A, read B, read A, ...), which resets the consecutive counter above and
     would otherwise run to max_turns. A lap that varies slightly still counts, and
     arguments are part of the comparison, so working through a different file each
     round is progress rather than a cycle.
   - Any of these first nudges the model to change course, up to **`loop_nudge_max`**
     times. After that, **`agent.loop_stuck_action`** decides:
     - **`quarantine`** (default): the looping calls are taken away for the rest of the
       turn - each one answered with an explanation instead of being executed - and the
       turn continues with every other tool still available. `read` and `grep` run one
       last time first and their results are pinned against eviction, because their loop
       exists precisely because that content kept disappearing. If two rounds in a row
       consist only of blocked calls, the next request is sent with **no tool
       definitions** and the model answers from what it has -> DONE (stopReason: end_turn).
     - **`stop`**: -> DONE (stopReason: agent_refused) with a notice.
   - A degenerate output stream always ends the turn, in either mode: there is
     nothing to quarantine when the output itself is the problem.

7. FINAL_RESPONSE
   - Send session/prompt response with stopReason
```

## Завершения, которые никогда не должны проходить незаметно

Два завершения достигают вызывающей стороны как обычный успех, поэтому ни одно не будет видно, если ход ничего не скажет.

- **Предел вывода.** Модель, достигшая **`models[].max_tokens`**, останавливается посреди предложения, хотя поток закрывается нормально (**`finish_reason: length`**, затем **`[DONE]`**). Ход завершается с **`stopReason: max_tokens`**, который ни один UI не рендерит, поэтому он добавляет в транскрипт уведомление с пределом, потраченными токенами и настройкой, которую нужно увеличить (**`maxTokensNotice`**, `internal/agent/max_tokens_notice.go`). В отличие от зависания, ждать нечего: модель не завершилась ошибкой, а исчерпала выданный конфигурацией бюджет. Это особенно важно для reasoning-моделей: скрытое мышление тарифицируется из того же бюджета, что видимый ответ, поэтому текст может закончиться намного раньше, чем предполагает число. На `kimi-k2.6` с `max_tokens: 8192` примерно половина бюджета ушла на рассуждения, которых пользователь никогда не видел.
- **Поток, брошенный посреди ответа.** Ограничивается **`agent.llm_stream_idle_timeout_ms`**, stall guard каждого потокового вызова (**`llm.WithStreamIdleGuard`**, `internal/llm/stream_idle_guard.go`). Он следит за чанками, которые передают читатели потока, - текстом, рассуждением и кадрами **`Progress`**, которыми становятся фрагменты аргументов вызова инструмента, - поэтому шлюз, продолжающий отправлять keepalive-комментарии для мёртвой модели, всё равно будет оборван, чего счётчик байтов никогда не сделал бы. Он находится вне retry wrapper, поэтому его часы охватывают повторно проигранную попытку. Цикл ReAct сохраняет частичный ответ и, пока включён **`agent.llm_continue`**, просит модель продолжить его не более **`agent.llm_continue_max`** раз за ход (**`llm_continue_stall_delays_ms`** между ними); при выключении ход завершается на обрыве и сообщает причину. Зависание до любого видимого вывода вместо этого относится к семейству **`agent.llm_stall_retry`**. Тот же guard ограничивает сжатие, генерацию заголовка, субагента памяти и прямые маршруты моделей. Ключи описаны в `docs/reference/config.md`.
- **Провайдер, завершившийся ошибкой посреди ответа.** 5xx, который retry wrapper не смог переждать, или поток, оборвавшийся после показанного текста, продолжается так же (**`llm.IsTransientProviderError`**, `internal/agent/provider_recovery.go`, из upstream 1.2.9): текст, который пользователь видел, сохраняется, ход ждёт **`agent.llm_continue_error_delays_ms`** (более длинный **`Retry-After`** соблюдается вплоть до **`llm_continue_retry_after_max_ms`**) и просит модель продолжить. Это расходует тот же бюджет хода, что зависание, и наблюдается тем же детектором повторов. Отказ (4xx) и лимит (429) не восстанавливаются. Сбой до любого текста использует общий бюджет **`llm_retry_max`**; ожидание зависания не может начать новый бюджет.
- **Предел шагов.** Ход, достигший **`agent.max_turns`** (165 по умолчанию; явный 0 отключает предел), завершается с уведомлением, называющим предел, которое передаётся потоком и сохраняется так же, как уведомление о пределе вывода (`internal/agent/stop_notice.go`). Менеджер сессии также возвращает текст как **`SessionPromptResult.StopNotice`**, который HTTP API передаёт как **`meta.stop_notice`**; интерфейсы, показывающие поток, не печатают его повторно.
- **Сбой lane, а не модели.** Одно имя модели у прокси обычно обозначает группу взаимозаменяемых развёртываний, и нездоровый участник завершается ошибкой для попытки, а не для диалога. Поэтому на два сбоя отвечают повторной отправкой идентичного запроса до любых других действий:
  - Потоковый вызов, который guard первого токена оборвал **без какого-либо вывода**, немедленно проигрывается повторно (**`maxFirstTokenReissues`**), раньше лестницы ожидания и под тем же переключателем **`agent.llm_stall_retry`**. Эта итерация повторяется, а не учитывается в **`max_turns`**: вызов, который ничего не произвёл, не является выбранным моделью шагом рассуждения. Это безопасно по построению: ни один чанк не достиг клиента и ни одно сообщение не было добавлено. Если повтор тоже молчит и остались попытки, лестница начинает паузы. Каждый повтор или ожидание расходует общий бюджет **`llm_retry_max`**.
  - Ход, завершившийся без текста ответа и вызова инструмента, тоже повторяется один раз (**`maxEmptyAssistantReissues`**) с тем же бюджетом без расходования шага **`max_turns`**. Пустой ход ассистента удаляется из среза сообщений для LLM, поэтому исходящий запрос побайтово совпадает с неудачным. Транскрипт сохраняет этот ход, потому что пользователь видел его потоковое рассуждение. Подталкивание формулировкой (**`maxEmptyAssistantContinuations`**) следует только если повтор тоже вернулся пустым.
  - Повторы транспорта, эти повторы и подталкивание из-за отсутствия ответа разделяют один бюджет на шаг. Шаг инструмента или новое последующее сообщение сбрасывает его. Продолжения оборванных ответов сохраняют отдельный бюджет **`llm_continue_max`**.

Каждая ошибка провайдера получает префикс с **`providers[].name`**, от которого она пришла, и адресом, которого запрос фактически достиг (`internal/llm/provider_label.go`), потому что адрес не всегда тот, который имеет в виду оператор: **`type: openai`** без **`api_base`** обращается к **`https://api.openai.com/v1`**. Метка находится **вне** resilient wrapper, поэтому классификация повторов по-прежнему читает нетронутую ошибку upstream, и она оборачивает причину, а не заменяет её, поэтому **`errors.Is`** и **`errors.As`** продолжают работать.


### Трассировка потока

**`FOXXYCODE_LLM_TRACE`** пишет покадровую трассировку OpenAI-совместимого SSE: **`1`** (или **`stderr`**) в стандартный поток ошибок, любое другое значение как путь к файлу. Каждый потоковый вызов сначала логирует форму запроса, затем по строке на *решающий* кадр - с `finish_reason`, началом вызова инструмента или паузой больше секунды, - и завершающую строку, чей **`verdict`** называет исход потока:

| verdict | значение |
| --- | --- |
| `complete` | пришли конечный маркер и finish_reason |
| `truncated-by-max-tokens` | достигнут предел вывода |
| `cut-before-terminal-marker` | поток закрылся и без `[DONE]`, и без finish_reason |
| `finish-reason-without-done` | есть finish_reason, но нет `[DONE]` (ответ всё равно завершён) |
| `done-without-finish-reason` | есть `[DONE]`, но нет finish_reason |
| `error` | сбой транспорта или кадр ошибки сервера |
| `request-failed` | вызов не дал ответа |

Завершающая строка также сообщает разделение символов content/reasoning, число кадров вызова инструмента и наибольший промежуток между кадрами - числа, которые отличают "модель пишет длинный вызов инструмента" от "соединение открыто и мертво". Кадры аргументов намеренно не логируются по одному: до этого правила один реальный ход породил 1105 строк кадров из 1143, скрыв всё важное.

## Поведение в зависимости от режима


### Режим Agent

Встроенный **`agent.md`** описывает поведение агента (качество, shell, todo, git worktree). Инструкции, связанные с todo, ссылаются на инструменты **`foxxycode_todo_plan_*`** и **`foxxycode_todo_item_*`**, предоставляемые в **`Tools`**. Раздел **Git worktrees** (**`internal/prompts/sections/agent/git_worktrees.md`**) называет **`.foxxycode/worktrees/<branch>`** местом для worktree, тем же каталогом, который использует переключение рабочей папки HTTP surface ([Сессии](../features/sessions.md#git-worktree)); без него модель выбирает собственное место и оставляет неотслеживаемую папку в корне репозитория.

Характерные встроенные инструменты (исключая инструменты с namespace MCP):

- `read`, `write`, `edit`, `glob`, `grep`, `print_tree`;
- `websearch`, `webfetch`, `http_request`;
- `run_command`, `apply_patch`, инструменты `background_*`;
- изменения файловой системы: **`mkdir`**, **`rm`**, **`rmdir`**, **`touch`**, **`mv`** (для подмножества могут требоваться пути разрешений);
- чеклист сессии: **`foxxycode_todo_plan_read`**, **`foxxycode_todo_plan_replace`**, **`foxxycode_todo_plan_archive`**, **`foxxycode_todo_item_add`**, **`foxxycode_todo_item_remove`**, **`foxxycode_todo_item_update`**, **`foxxycode_todo_item_move`**;
- все инструменты MCP-серверов (имена **`serverName__toolName`**).


### Режим Plan

Встроенный **`plan.md`** оставляет стандартную поверхность **registry** ориентированной на чтение рабочей папки: запись в неё и todo-инструменты **foxxycode** отсутствуют, а сохранение плана через **`plan_write`**, **`plan_list`** и **`plan_read`** остаётся. **`run_command`** и все инструменты **MCP** настроенных серверов по-прежнему доступны для исследования.

Характерные встроенные инструменты, предоставляемые LLM (allowlist реестра):

- `read`, `keep_result`, `glob`, `grep`, `print_tree`, `websearch`, `webfetch`;
- `run_command`, `background_list`, `background_output`, `background_wait`, `background_stop`;
- `question`, `config_get`, `config_changes`, `load_skill`, `spawn_agent`, `compact_context`, `session_describe`;
- `plan_write`, `plan_list`, `plan_read`, `plan_exit` (последний отсутствует при `tools.plan_no_self_run`), а также read-only инструменты инспекции `svn_*`.

Плюс инструменты MCP (**`serverName__toolName`**). Дочерний субагент родителя в режиме Plan остаётся в Plan. Когда пора выпускать реализацию, **`plan_exit`** переключает сессию в режим **`agent`**; при `tools.plan_no_self_run` это делает пользователь из карточки плана.


### Режим Docs

Встроенный **`docs.md`** различает запросы только на ревью и явные правки документации и считает основными подтверждениями реализованное поведение и наблюдаемые тесты. Встроенные инструменты записи ограничены **`docs_write`** и **`docs_edit`**: они принимают только пути `.md` внутри cwd сессии, отклоняют выход через симлинки и защищают **`internal/prompts/`**. **`docs_write`** требует явного флага overwrite для существующего файла, а **`docs_edit`** - непустого точного совпадения, уникального, если не задан **`replaceAll`**.

Характерные инструменты (allowlist реестра):

- `read`, `keep_result`, `glob`, `grep`;
- `websearch`, `webfetch`, `question`;
- `docs_write`, `docs_edit`, `foxxycode_docs_search`, `foxxycode_docs_read`;
- `session_describe`, `switch_model`.

Режим Docs не предоставляет **`run_command`** или инструменты MCP, потому что эти поверхности не могут гарантировать выполнение только для чтения. Для изменений кода или конфигурации промпты предлагают переключиться в режим **`agent`**.

### Режим Debug

Режим Debug имеет тот же неограниченный реестр и инструменты MCP, что Agent; его дисциплина задаётся промптом: перечислить вероятные первопричины, проверить их журналом или узким тестом, подтвердить диагноз через **`question`** и только затем внести минимальное исправление. Он может порождать субагентов.

### Режим "Чат"

Встроенный **`ask.md`** описывает ассистента, который только читает репозиторий и веб. Инструменты уровня сессии **`session_describe`** и **`switch_model`** всё же могут менять метаданные и модель текущей сессии. Разрешённый список реестра (**`internal/agent.ToolSetForMode("ask")`**) - это **`read`**, **`keep_result`**, **`glob`**, **`grep`**, **`print_tree`**, **`websearch`**, **`webfetch`**, **`question`**, **`load_skill`**, **`session_describe`**, **`switch_model`**, **`foxxycode_docs_search`** и **`foxxycode_docs_read`**; в нём нет ни оболочки, ни инструментов плана, задач или конфигурации, ни **`spawn_agent`**, а инструменты **MCP** никогда не добавляются. В отличие от режима "План", разрешённый список проверяется и при выполнении, поэтому вызов, повторённый из истории, отклоняется с уведомлением о режиме только для чтения. Упоминание плана или метаданные **`runPlanSlug`** в режиме "Чат" никогда не запускают выполнение плана, а субагент памяти только читает из памяти. Ходы Ask и Docs никогда не порождают субагентов; ходы Agent, Plan и Debug могут (**`docs/features/subagents.md`**).

## Спецификация встроенных инструментов

Примеры ниже используют текущие зарегистрированные имена и формы аргументов.

### `read`
```json
{
  "name": "read",
  "parameters": {
    "path": { "type": "string", "description": "File or directory path" },
    "offset": { "type": "integer", "description": "1-based first line for a file" },
    "limit": { "type": "integer", "description": "Maximum file lines from offset" },
    "recursive": { "type": "boolean", "description": "Recurse for a directory" },
    "show_hidden": { "type": "boolean", "description": "Include dotfiles for a directory" },
    "keep": { "type": "boolean", "description": "Pin this result against eviction" }
  },
  "required": ["path"]
}
```

### `write`
```json
{
  "name": "write",
  "parameters": {
    "path": { "type": "string", "description": "File path" },
    "content": { "type": "string", "description": "Full file content" }
  },
  "required": ["path", "content"]
}
```

### `glob`
```json
{
  "name": "glob",
  "parameters": {
    "pattern": { "type": "string", "description": "Glob such as **/*.go" },
    "path": { "type": "string", "description": "Directory to search (default: cwd)" }
  },
  "required": ["pattern"]
}
```

### `grep`
```json
{
  "name": "grep",
  "parameters": {
    "pattern": { "type": "string", "description": "Regex or literal search pattern" },
    "path": { "type": "string", "description": "File or directory to search" },
    "glob": { "type": "string", "description": "File glob filter" },
    "case_sensitive": { "type": "boolean", "default": false },
    "max_results": { "type": "integer", "default": 100 },
    "keep": { "type": "boolean", "description": "Pin these results against eviction" }
  },
  "required": ["pattern"]
}
```

### `run_command`
```json
{
  "name": "run_command",
  "parameters": {
    "command": { "type": "string", "description": "Shell command to execute" },
    "cwd": { "type": "string", "description": "Optional per-command working directory" },
    "permission_rationale": { "type": "string", "description": "Optional permission-dialog explanation" },
    "timeout_seconds": { "type": "integer", "description": "Foreground default 30; on expiry the running command is adopted by the background pool, not killed" },
    "background": { "type": "boolean", "description": "Start as a background task and return its id" },
    "notify_on_finish": { "type": "boolean", "description": "Wake the session with the outcome (default true where supported)" },
    "expected_seconds": { "type": "integer", "description": "Progress-ticker estimate only; not a timeout" }
  },
  "required": ["command"]
}
```

### `apply_patch`
```json
{
  "name": "apply_patch",
  "parameters": {
    "path": { "type": "string", "description": "File to patch" },
    "patch": { "type": "string", "description": "Validated unified diff or Codex/V4A patch" }
  },
  "required": ["path", "patch"]
}
```

`apply_patch` редактирует один существующий файл, названный в **`path`**. Многофайловый V4A-патч не отклоняется явно: заголовки секций Add/Delete/Update игнорируются, а все оставшиеся hunks сопоставляются с этим одним `path`, поэтому отправляйте ровно один файл за вызов.

## Формат обновления плана

Клиенты получают уведомления `session/update`, у которых поле **`sessionUpdate`** равно **`plan`**, со структурированными **`entries`**. Когда сохранение сессий включено, инструменты списка задач также сохраняют активный чек-лист в бандле в **`todos/active.md`** (зеркально **`FormatPlanMarkdown`** / **`ParsePlanMarkdown`**).

Пример содержимого уведомления.

```json
{
  "sessionUpdate": "plan",
  "entries": [
    { "content": "Read current auth module", "priority": "high", "status": "pending" },
    { "content": "Analyze JWT requirements", "priority": "high", "status": "pending" },
    { "content": "Write new auth implementation", "priority": "medium", "status": "pending" },
    { "content": "Update tests", "priority": "low", "status": "pending" }
  ]
}
```

По мере работы агента записи плана обновляются.
```json
{ "content": "Read current auth module", "priority": "high", "status": "completed" }
```

## Обработка ошибок в цикле ReAct

- Ошибка API LLM - попытки берутся из общего бюджета шага `agent.llm_retry_max` (по умолчанию 10, явный 0 отключает); повторы транспорта, повторная отправка после тайм-аута первого токена и восстановление после пустого ответа делят один пул; бюджет сбрасывается, когда инструменты продвигают работу, и не ограничивает все вызовы LLM за весь ход;
- Поток LLM завис или оборвался после показанного текста - частичный ответ сохраняется; при включённом `agent.llm_continue` модель продолжает его в пределах отдельного бюджета `agent.llm_continue_max` с паузами `llm_continue_stall_delays_ms` или `llm_continue_error_delays_ms`. Повтор идентичного запроса в пределах общего бюджета выполняется, только если ничего не было доставлено; при выключенном продолжении ход завершается с причиной обрыва;
- Команда на переднем плане пережила `timeout_seconds` - она не убивается: `bgtask.Pool.Adopt` переводит её в фоновый пул, а инструмент успешно возвращает id задачи и весь вывод на этот момент, поэтому повторный запуск создал бы вторую копию;
- Ошибка выполнения инструмента - ошибка возвращается как наблюдение, следующий шаг решает LLM;
- Отказ в разрешении - возвращается наблюдение "permission denied";
- Тайм-аут инструмента - после настроенного тайм-аута возвращается наблюдение "timeout";
- Слишком длинный контекст - старые сообщения сжимаются в сводку, работа продолжается со сводкой;
- Отмена - все операции прерываются, возвращается причина остановки `cancelled`.









## Общий бюджет повторов

Транспортные сбои, пустые ответы и повторные отправки без первого токена разделяют `agent.llm_retry_max` дополнительных попыток на шаг модели (по умолчанию 10). Прогресс инструмента или новое последующее сообщение начинает новый бюджет. Восстановление без ответа повторяет замороженный запрос перед добавлением одного подталкивания; оно сохраняет префиксы prompt cache и не расходует `max_turns`. Исчерпанный бюджет завершает повтор, включая недоступность провайдера. Оборванные ответы используют отдельный бюджет хода `llm_continue_max` и существующие паузы продолжений даже при нулевом `llm_retry_max`. Защита от зацикливания, Stop-хуки, цепочки fallback и ожидания сброса квоты сохраняют собственные пределы.

Кадр события, оборванный внутри JSON, проходит тот же путь усечения и продолжения, что поток, оборванный между событиями. Недекодируемый кадр, который не является усечением, окончателен. Ни один случай не разрешает выполнение незавершённых вызовов инструментов или повторное проигрывание уже отправленного текста.

<!-- docsgen:source sha256=4305a5e3ca444594 -->
