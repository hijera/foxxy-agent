# Диагностика (`debug`)

Когда ход завершается неправильно, транскрипт редко объясняет почему. Модель запросила инструмент, который ей не предлагали, провайдер отклонил тело запроса, ход потратил четыре минуты на один вызов - ничего этого не видно в ответе пользователю. Слой диагностики делает ход исследуемым: он записывает, что FoxxyCode действительно отправил LLM, что получил в ответ и каждую границу вызова инструмента между ними.

По умолчанию слой **выключен** и в таком состоянии ничего не стоит.

> **Не путайте с режимом Debug.** `debug` - также название *режима сессии*, персоны, которая сначала ищет причину и только затем чинит и выбирается через `model: "debug"` (см. [`docs/contributing/react-agent.md`](../contributing/react-agent.md) и список режимов в [`docs/contributing/architecture.md`](../contributing/architecture.md)). Это разные вещи: режим меняет поведение **модели**, а слой диагностики - то, что **записывает FoxxyCode**. Каждый работает без другого: сессия в режиме Debug может иметь выключенную диагностику, а сессию в режиме Agent можно исследовать с включённой диагностикой.

## Включение

```yaml
debug:
  enable: true      # master switch for the whole layer
  capture_llm: true  # optional; omit to follow `enable`
```

`enable: true` делает четыре вещи одновременно: переводит логгер процесса на уровень **debug** независимо от `logger.level`, включает захват сырого HTTP LLM, трассирует каждое соединение LLM по шагам (см. [Трассировку соединения](#трассировка-соединения)) и начинает писать трассировку каждой сессии.

`capture_llm` - единственный параметр, который отключает часть слоя. Если он не задан, следует за `enable`. Задайте явно `false`, чтобы оставить журналы уровня debug, трассировку соединения и трассировку сессии, но не записывать тела запросов и ответов. Это подходит для диалога, содержимое которого не должно попадать на диск (см. [Приватность](#приватность-что-попадает-на-диск)).

### Флаг `--debug`

| Точка входа | Флаг `--debug` | Учитывает `debug.enable` из конфигурации |
|---|---|---|
| `foxxycode acp` | да | да |
| `foxxycode http` | да | да |
| `foxxycode gateway` (тег `gateway`) | да | да |
| `foxxycode desktop` (тег `desktop`) | нет | да |
| `foxxycode` / `foxxycode cli` (тег `cli`) | нет | да |

Флаг может только **включить** диагностику. Передача `--debug=false` не выключает слой, включённый конфигурацией: флаг читается только при явной передаче, поэтому значение false по умолчанию никогда незаметно не перекроет `config.yaml`. Семантика та же, что у `--plan-no-self-run`.

### Переключение во время работы

`PUT /foxxycode/config` с изменённым `debug.enable` действует **сразу, без перезапуска процесса**. Логгер один раз построен над общим `slog.LevelVar` (`internal/logger`), поэтому `ReplaceConfig` меняет уровень существующего handler вместо его пересоздания, а переключатели захвата и трассировки соединения являются atomic-флагами, читаемыми на каждый запрос (`llm.ApplyDebugConfig`, `internal/llm/debug_capture.go`). Выключение во время сессии останавливает новый захват и новые события трассировки; уже записанное остаётся.

Так можно поймать проблему, которую нельзя воспроизвести по требованию: оставьте сервер работать, включите диагностику, когда пользователь сообщит о плохом ходе, и выключите её после сбора данных.

## Что создаётся

Намеренно есть три разных вывода: объёмные сырые тела попадают в журнал процесса, а лёгкая структурированная временная шкала доступна UI.

| Вывод | Где | Управляется |
|---|---|---|
| Фрагменты сырых HTTP-запросов и ответов LLM | журнал процесса (`logger.outputs` / `logger.file`), уровень `DEBUG` | `capture_llm` |
| Трассировка соединения LLM (строки `llm net: ...`) | журнал процесса, уровень `DEBUG` | `enable` |
| Одна строка на вызов модели (`llm call started` / `llm call finished`) | журнал процесса, уровень `DEBUG` | `enable` |
| Структурированная временная шкала хода | `<session bundle>/debug_trace.jsonl` | `enable` |
| Та же шкала в реальном времени | SSE `event: debug` в потоке композера | `enable` |
| Та же шкала по запросу | `GET /foxxycode/sessions/{id}/debug` | `enable` |

## Временная шкала трассировки

`internal/agent/debug_emit.go` создаёт по одному событию на каждую границу цикла ReAct. Трассировка работает best-effort: ошибка записи попадает в журнал, а ход продолжается, потому что диагностика не должна ломать ход.

| Фаза | Когда создаётся | Поля `meta` |
|---|---|---|
| `turn_start` | один раз за итерацию цикла | `mode`, `model`, `messages`, `tools` |
| `llm_request` | перед каждым вызовом провайдера | `model`, `messages` |
| `llm_response` | после каждого вызова провайдера | `stop_reason`, `input_tokens`, `output_tokens`, `tool_calls` |
| `tool_start` | перед выполнением каждого инструмента | `tool_call_id`, `kind` |
| `tool_finish` | после возврата каждого инструмента | `tool_call_id`, `kind`, `status`, `ok` |

Каждое событие также содержит `turn` (итерацию цикла) и `at` (RFC3339 UTC). Настоящий ход с шестью вызовами выглядит так.

```
 0 turn=0 turn_start    debug        messages=2 mode=debug model=neuraldeep/qwen3.6-35b-a3b
 1 turn=0 llm_request                messages=2 model=neuraldeep/qwen3.6-35b-a3b
 2 turn=0 llm_response               input_tokens=13003 output_tokens=112 stop_reason=tool_use
 3 turn=0 tool_start    grep         kind=read tool_call_id=chatcmpl-tool-b420d311e714a53a
 4 turn=0 tool_finish   grep         kind=read ok=true status=completed
 5 turn=1 turn_start    debug        messages=5 mode=debug model=neuraldeep/qwen3.6-35b-a3b
```

Обычно этого достаточно для ответа на основные вопросы: сколько было обращений к модели, куда ушли токены, какой инструмент завершился ошибкой и продолжала ли модель запрашивать инструменты в конце хода.

### Чтение

```bash
curl -s localhost:12345/foxxycode/sessions/<id>/debug
```

```json
{ "object": "foxxycode.session_debug", "sessionId": "sess_...", "events": [ ... ] }
```

Сессия без трассировки отвечает `"events": null`, а не 404: "ничего не собрано" - нормальное состояние, а не ошибка. Endpoint только читает файл напрямую, поэтому работает с сессией, которую этот процесс никогда не запускал.

Клиенты получают те же записи в реальном времени как кадры `event: debug` из `GET /foxxycode/sessions/{id}/composer-stream` (а по ACP - как session update `debug`, `internal/acp/types.go`).

### Эксплуатационные заметки

- Файл **только дополняется и никогда не обрезается**. Длинная диагностическая сессия активного агента растит его без ограничения; он удаляется вместе с bundle сессии, а выключение `enable` останавливает рост.
- Неправильные строки при чтении пропускаются вместо сбоя всего запроса, поэтому обрезанная запись (процесс убит во время append) не делает endpoint непригодным.

## Захват сырого LLM

`internal/llm/debug_transport.go` оборачивает HTTP-клиент каждого провайдера. Обёртка установлена в `HTTPClientForOptionalProxy`, поэтому openai, anthropic, codex и neuraldeep покрыты одинаково, напрямую или через прокси.

Каждый вызов записывает одну строку `llm http request` (метод, URL, тело запроса) и одну `llm http response` (тело) на уровне `DEBUG`.

Важны две детали.

- **Тела ограничены 16 КБ**, после которых добавляется маркер усечения. Payload LLM содержит весь диалог и все схемы инструментов, поэтому неограниченный дамп переполнил бы журнал. *Провайдер* по-прежнему получает полное тело - ограничение относится только к журналу.
- **Поток остаётся потоком.** Тело ответа копируется по мере чтения, а не буферизуется, поэтому SSE-поток не задерживается ради записи. Фрагмент ответа записывается при закрытии тела, поэтому строка ответа появляется *после* того, как ход уже передан клиенту.

### Приватность: что попадает на диск

**Заголовки запросов никогда не записываются**, поэтому API-ключи провайдеров не попадают в журнал. Проверено: в сессии захвата с реальным провайдером файл журнала не содержит ни одного вхождения ключа.

**Тела запросов записываются**, а тело запроса LLM содержит полный диалог - системный промпт, сообщения пользователя и содержимое каждого файла, который агент прочитал в контекст. Считайте, что журнал с включённым `capture_llm` содержит всё, что видел агент. Если это неприемлемо для рабочей папки, задайте `capture_llm: false` и оставьте трассировку, которая содержит только счётчики и идентификаторы.

## Трассировка соединения

`internal/llm/net_trace.go` следит за каждым HTTP-запросом LLM на сетевом уровне через ту же обёртку, что и захват сырых данных. Она не записывает тела и заголовки, поэтому остаётся включённой при `capture_llm: false`. Она нужна для зависшего хода: за прокси запрос может погибнуть в туннеле прокси, в TLS, на уже мёртвом соединении из пула или на upstream, который принял запрос и замолчал. Из цикла агента всё это выглядит одинаково.

Каждая строка содержит `req=<n>`, номер запроса в этом процессе. Вызов модели из хода также содержит `session`, `turn` и `call`, поэтому запрос можно сопоставить с ожидавшим его ходом.

| Строка | Когда | Поля |
|---|---|---|
| `llm net: request` | запрос начинается | `method`, `url` (только scheme и host), `route`: `direct`, `direct (proxy bypassed: loopback or NO_PROXY)`, `proxy http://...`, `socks socks5h://...`, `env-proxy http://...` (прокси из `HTTP(S)_PROXY`), `system-proxy http://...` или `system-pac http://...` (системный прокси Windows или его PAC-сценарий, см. [Работу через прокси](proxy.md)), либо `direct (system proxy: ...)` с причиной прямого маршрута. Учётные данные в URL прокси заменяются на `redacted`. |
| `llm net: dns` | имя разрешено (за прокси - имя прокси) | `addrs`, `took`, error |
| `llm net: dialed` | TCP-соединение открыто или не удалось (за прокси - до него) | `addr`, `took`, error |
| `llm net: socks dial` | рукопожатие SOCKS завершено | `proxy`, `target`, `local`, `took`, error |
| `llm net: proxy CONNECT answered` | HTTP-прокси ответил на туннель к цели `https` | `proxy`, `target`, `status`, `since_dial` |
| `llm net: tls` | рукопожатие TLS завершено | `server_name`, `version`, `alpn` (`h2` = HTTP/2), `resumed`, `took`, error |
| `llm net: conn` | запрос получил соединение | `reused`, `was_idle`, `idle_for`, `local`, `remote` |
| `llm net: request sent` | запрос записан | error |
| `llm net: first response byte` | сервер начал отвечать | `elapsed` |
| `llm net: response` | получены заголовки | `status`, `proto`, `content_type`, `content_length`, `request_id` |
| `llm net: no activity` | ничего не произошло 15 с, затем снова каждые 15 с, пока длится тишина | `phase`, `idle`, `elapsed`, `bytes` |
| `llm net: activity resumed` | данные пришли после зарегистрированной тишины | `phase`, `silence` |
| `llm net: request context ended` | вызывающая сторона отменила запрос до завершения | `phase`, `idle`, `cause`: кто его оборвал, например `agent: no first token within agent.llm_first_token_timeout_ms` |
| `llm net: body read failed` | поток ответа оборвался | `phase`, `idle`, `bytes`, error |
| `llm net: done` / `llm net: request failed` | запрос завершён | `outcome` (`eof`, `closed_early`, `read_error`, `request_failed`), `phase`, `elapsed`, `bytes`, `reads`, `first_body_after`, `max_gap`, error |

`phase` - этап, на котором находился запрос: `get_conn`, `dns`, `dial`, `socks_dial`, `socks_handshake`, `proxy_connect`, `connected`, `tls`, `sending_request`, `awaiting_response`, `reading_headers`, `streaming`. Ошибки содержат `error`, `error_kind` (`conn_refused`, `conn_reset`, `conn_aborted`, `timeout`, `dns`, `proxy_connect`, `socks`, `tls`, `tls_timeout`, `response_header_timeout`, `http2`, `unexpected_eof`, `eof`, `canceled`, `deadline`, `other`) и, при сбое операции сокета, `op`, `op_addr` и `errno`.

Рядом цикл агента записывает `llm call started` для каждого вызова модели с моделью, числом сообщений и инструментов и обоими тайм-аутами защиты. `llm call finished` содержит `took`, `first_progress_after`, `output`, `cut_by` (`first_token_timeout`, `stall_timeout`, `loop_guard`, `user`) и ошибку. Слой повторов в `internal/llm` записывает `LLM request failed; retrying`, `LLM request failed; retries exhausted` и, на уровне debug, `LLM request failed; not retrying` с причиной. Всё это попадает в журнал процесса, включая строки повторов, которые раньше шли в stderr, где плагины редакторов и desktop их отбрасывали.

Для самих SSE-кадров (пауз между кадрами, финального кадра и канала каждого содержимого) дополнительно задайте `FOXXYCODE_LLM_TRACE` (см. [переменные окружения](../reference/environment-variables.md)).

## Рецепты

**"Ход час висит на *Provider is not responding, retrying*."** Этот статус относится к лестнице stall (`agent.llm_stall_retry_*`): каждая молчаливая попытка ждёт `llm_first_token_timeout_ms`, затем цикл делает паузу перед следующей. Включите `debug.enable`, воспроизведите проблему и читайте журнал с начала хода.

1. Повторяющийся `llm call finished ... cut_by=first_token_timeout` означает, что каждая попытка ничего не получила. Строки `llm net:` с теми же `turn` и `call` показывают, где остановилась каждая попытка.
2. `no activity phase=proxy_connect` или `phase=socks_handshake` означает, что прокси не создал туннель. `phase=dial` или `phase=dns` означает, что сам прокси недоступен.
3. `phase=awaiting_response` означает, что запрос прошёл, но ответа нет. Посмотрите строку `llm net: conn` этого запроса. `reused=true` с тем же локальным портом, что у предыдущих запросов, поверх `alpn=h2` указывает на объединённое HTTP/2-соединение, которое прокси больше не пересылает: каждый новый запрос попадает на него и ждёт.
4. `phase=streaming` с растущим, а затем застывшим `bytes` означает остановку upstream посреди ответа (случай stall guard), а не прокси.
5. `request_failed` и `body read failed` содержат `error_kind`. `conn_reset` или `unexpected_eof` означает, что что-то на маршруте закрыло соединение.

**"Модель вызвала инструмент, которого не должна была."** Прочитайте трассировку: `turn_start` содержит `tools` для этой итерации, а `tool_start` - имя и `kind`. Если число выглядит неправильно, проверьте набор инструментов режима (`internal/agent/toolsets.go`).

**"Провайдер отклонил запрос."** Включите `capture_llm` и прочитайте строку `llm http request`: в ней точное тело, которое отправил FoxxyCode, включая то, к чему придрался провайдер. Парная строка ответа содержит его ошибку дословно.

**"Ход был медленным."** Сравните `at` между `llm_request` и `llm_response` и между `tool_start` и `tool_finish`, чтобы понять, время ушло на модель или на инструмент.

**"Токены стремительно расходуются."** `llm_response.input_tokens` по ходам показывает рост контекста от вызова к вызову; скачок обычно указывает на большой результат инструмента, который следовало разбить на страницы или вытеснить (см. вытеснение результатов в [`docs/contributing/react-agent.md`](../contributing/react-agent.md)).

## Где находится код

| Область | Файл |
|---|---|
| Раздел конфигурации и семантика `--debug` | `internal/config/debug.go` |
| Уровень журнала во время работы (`slog.LevelVar`) | `internal/logger/format.go`, `internal/logger/builder.go` |
| Захват сырого HTTP | `internal/llm/debug_transport.go`, `internal/llm/debug_capture.go` |
| Трассировка соединения | `internal/llm/net_trace.go`, `internal/llm/proxy_http_client.go` |
| Журнал вызова и причины защиты | `internal/agent/llm_call_log.go`, `internal/agent/react.go` |
| Хранилище трассировки (JSONL) | `internal/session/debug_trace.go` |
| Создание событий в цикле ReAct | `internal/agent/debug_emit.go`, `internal/agent/react.go` |
| Тип обновления ACP | `internal/acp/types.go` (`DebugUpdate`) |
| HTTP endpoint | `external/httpserver/foxxycode_foxxycode.go` |
| Повторное применение при сохранении конфигурации | `external/httpserver/server.go` (`ReplaceConfig`) |

<!-- docsgen:source sha256=ca81c81adc181015 -->
