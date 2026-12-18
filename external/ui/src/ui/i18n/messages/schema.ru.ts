/**
 * Russian overlay for the config JSON Schema served by the Go backend
 * (`internal/config/ui_schema.go`, `GET /foxxycode/config/schema`). Keys are the
 * exact English `title` / `description` strings from that schema; missing entries
 * fall back to English. `schemaEnumLabelRu` maps enum *tokens* (written to config
 * verbatim) to human-readable Russian labels shown in the dropdowns.
 *
 * The `schemaStrings.test.ts` coverage test walks the committed
 * `__fixtures__/ui-schema.json` snapshot and fails if any title, description, or
 * enum token here is missing — so keep this in sync when the schema changes
 * (regenerate the fixture with `UPDATE_UI_SCHEMA_FIXTURE=1 go test ./internal/config`).
 */

export const schemaTextRu: Record<string, string> = {
  "Consecutive identical tool calls across successive ReAct responses before the loop guard steps in. Duplicates within one response count once; 0 disables the check.":
    "Одинаковые вызовы инструментов в последовательных ответах модели, после которых вмешивается защита от зацикливания. Повторы внутри одного ответа считаются один раз; 0 отключает проверку.",
  "Cap on ReAct iterations (LLM calls plus tool rounds) for one user request. Defaults to 165; explicit 0 disables the cap.":
    "Максимум итераций ReAct (вызовы модели и инструментов) на один запрос пользователя. По умолчанию 165; явный 0 отключает ограничение.",
  "Files you add to the system prompt as project instructions, after the AGENTS.md and DESIGN.md of the agent home, of the session folder and of the folders a tool enters, which are always read.":
    "Файлы, добавляемые к системному промпту после обязательных AGENTS.md и DESIGN.md из дома агента, папки сессии и папок, к которым обращаются инструменты.",
  "Extra instruction files, appended after the AGENTS.md and DESIGN.md documents in the order listed; empty by default. ${FOXXYCODE_HOME}, ${CWD} and a leading ~ expand; an absolute entry is read as it stands, a relative one resolves against the session CWD. A file the prompt already carries is not read twice.":
    "Дополнительные инструкции после AGENTS.md и DESIGN.md, в указанном порядке. По умолчанию список пуст. ${FOXXYCODE_HOME}, ${CWD} и начальная ~ раскрываются. Абсолютный путь используется как есть, относительный считается от папки сессии. Уже включённый файл повторно не читается.",
  "Extra skill directories, read after the four default folders and stronger than them. The defaults are always read, lowest priority first: ${HOME}/.agents/skills (shared with every agent, npx skills and npx skillsbd install there), the project's .agents/skills, ${FOXXYCODE_HOME}/skills (FoxxyCode's own and installed skills), the project's .foxxycode/skills; then these entries in their order. A skill found in several directories is taken from the last one in this order, and a directory named twice is read at its last place. ${FOXXYCODE_HOME} expands when the file is loaded, ${HOME} and ~ to your home folder, ${CWD} and a relative path against the session's workspace (the folder a new chat picked included).":
    "Дополнительные каталоги скилов читаются после четырёх стандартных и имеют больший приоритет. Стандартные каталоги всегда читаются: ${HOME}/.agents/skills (общий для агентов, npx skills и npx skillsbd), .agents/skills проекта, ${FOXXYCODE_HOME}/skills (собственные и установленные скилы FoxxyCode), .foxxycode/skills проекта. Затем читаются дополнительные каталоги в указанном порядке. При совпадении имён побеждает последний скил; повторно указанный каталог читается на последнем месте. ${FOXXYCODE_HOME} раскрывается при загрузке, ${HOME} и ~ указывают домашнюю папку, ${CWD} и относительные пути считаются от папки сессии или папки, выбранной для нового чата.",
  'The project\'s .foxxycode/marketplaces.json travels with the checkout. "ask": leave its sources and marketplaces out of every sync until each entry is approved for this workspace (the shield of the marketplaces list, or foxxycode plugin marketplace trust). "allow": treat them like your own ~/.foxxycode/marketplaces.json. "deny": never use them; they are listed as switched off. What they install goes to ${FOXXYCODE_HOME}/skills; the project\'s skill folders are not affected.':
    "Проектный .foxxycode/marketplaces.json приходит вместе с репозиторием. ask: источники и маркетплейсы не синхронизируются до одобрения каждой записи для этого проекта (щит в списке или foxxycode plugin marketplace trust). allow: доверять им как собственному ~/.foxxycode/marketplaces.json. deny: не использовать, показывать отключёнными. Установка всегда идёт в ${FOXXYCODE_HOME}/skills; папки скилов самого проекта не затрагиваются.",
  "Project marketplaces": "Маркетплейсы проекта",
  "Extra definition directories, read after the four default folders and stronger than them. The defaults are always read, lowest priority first: ${HOME}/.agents/agents, the project's .agents/agents, ${FOXXYCODE_HOME}/agents, the project's .foxxycode/agents; then these entries in their order. A definition found in several directories is taken from the last one in this order, and a directory named twice is read at its last place. ${FOXXYCODE_HOME} expands when the file is loaded, ${HOME} and ~ to your home folder, ${CWD} and a relative path against the session's workspace. Directories inside the workspace are project scope and follow the trust policy.":
    "Дополнительные каталоги определений читаются после четырёх стандартных и имеют больший приоритет. Стандартные каталоги всегда читаются: ${HOME}/.agents/agents, .agents/agents проекта, ${FOXXYCODE_HOME}/agents, .foxxycode/agents проекта. Затем читаются дополнительные каталоги в указанном порядке. При совпадении имён побеждает последнее определение; повторно указанный каталог читается на последнем месте. ${FOXXYCODE_HOME} раскрывается при загрузке, ${HOME} и ~ указывают домашнюю папку, ${CWD} и относительные пути считаются от папки сессии. Каталоги внутри проекта подчиняются его политике доверия.",
  'Definitions found inside the workspace travel with the checkout. "ask": load them but refuse to spawn one until it is approved for this workspace (the shield of its row in Definitions, foxxycode agents trust on the machine running foxxycode, or POST /foxxycode/subagents/{name}/trust). "allow": treat them like your own files. "deny": never read them.':
    "Определения внутри проекта приходят вместе с репозиторием. ask: читать их, но запускать только после одобрения для этого проекта (щит в списке, foxxycode agents trust на сервере или POST /foxxycode/subagents/{name}/trust). allow: доверять как собственным файлам. deny: не читать.",
  "Automatic compaction": "Автоматическое сжатие",
  "Enable the threshold trigger while keeping manual compaction available when off. Defaults to true.":
    "Автоматически сжимать контекст по порогу. При отключении ручное сжатие остаётся доступным. По умолчанию включено.",
  "Master switch for manual and automatic compaction. Defaults to true.":
    "Общий переключатель ручного и автоматического сжатия. По умолчанию включено.",

  "Background continuation delays ms": "Паузы фоновых продолжений, мс",
  "Pauses for delegated and scheduled runs; default 5000, 20000, 80000, 120000, 120000 ms. The last entry repeats.":
    "Паузы для субагентов и заданий планировщика: по умолчанию 5000, 20000, 80000, 120000, 120000 мс. Последняя пауза повторяется.",
  "Background continuation limit": "Лимит фоновых продолжений",
  "Continuations per delegated or scheduled run; default 5, zero disables. Memory children use the interactive limit.":
    "Продолжения одного запуска субагента или задания планировщика: по умолчанию 5, 0 отключает. Субагенты памяти используют обычный лимит.",
  "Finished memory runs kept in the Tasks panel per session, task record and child transcript alike; 0 keeps all (default 20).":
    "Завершённые запуски памяти, сохраняемые в панели задач для каждой сессии вместе с записью задачи и диалогом субагента; 0 сохраняет все (по умолчанию 20).",
  "When true, the model accepts image or file inputs in addition to text. The UI will offer file attachment for messages sent with this model, and read shows it the picture in a PNG, JPEG, GIF or WebP file.":
    "Модель принимает изображения и файлы вместе с текстом. Интерфейс разрешает вложения, а read передаёт модели содержимое PNG, JPEG, GIF и WebP как изображение.",
  "Policy of the http_request tool, the agent's curl: where it goes without asking and the headers every request sends. Under ask and accept_edits a request asks unless its destination is allowed here or was approved in the session; bypass never asks.":
    "Политика инструмента http_request: разрешённые адреса и общие заголовки. В режимах ask и accept_edits запрос требует разрешения, если адрес отсутствует в списке и ещё не одобрен в сессии. В режиме bypass разрешение не запрашивается.",
  "Default headers": "Заголовки по умолчанию",
  "Headers every request sends unless the call names them itself, such as a browser User-Agent for a site that turns tools away. A call's own headers win, and an empty value leaves a header out. They go to every destination, so keep credentials out unless that is the intent; Host, Content-Type, Content-Length, Transfer-Encoding, the hop-by-hop headers and Proxy-Authorization are refused, and webfetch and the model providers never send these.":
    "Общие заголовки всех запросов, например браузерный User-Agent. Заголовки вызова имеют приоритет; пустое значение убирает заголовок. Они отправляются на любой адрес, поэтому добавляйте учётные данные только намеренно. Host, Content-Type, Content-Length, Transfer-Encoding, hop-by-hop заголовки и Proxy-Authorization запрещены. webfetch и провайдеры моделей эти заголовки не используют.",

  "Queue mode": "Режим очереди",
  "Preferred action for Enter while a turn runs. Choose steer for the next ReAct step or after_turn for a new turn after the answer.":
    "Режим отправки во время работы: steer уточняет текущую задачу на следующем шаге, after_turn запускает новый ход после ответа.",

  "User-Agent": "User-Agent",
  "Client identity for OpenAI-compatible and Anthropic-compatible requests. The provider SDK is the default (OpenAI/Go or Anthropic/Go); Foxxycode uses the running application version.":
    "Идентификатор клиента для OpenAI-совместимых и Anthropic-совместимых запросов. По умолчанию используется SDK провайдера (OpenAI/Go или Anthropic/Go); Foxxycode передаёт версию запущенного приложения.",
  "ReAct loop": "Цикл ReAct",
  "Memory copilot": "Помощник памяти",
  "Show this provider's account usage (the usage section and banner in the web UI, the footer line and /usage in the console) and read the provider's usage endpoint for it. Turn off to hide the panel and stop those reads for this row; only providers with a usage source (NeuralDeep, Codex, Devin) are affected.":
    "Показывать лимиты аккаунта этого провайдера (раздел и баннер в веб-интерфейсе, строка футера и /usage в консоли) и обращаться ради них к его эндпоинту лимитов. Выключите, чтобы скрыть панель и прекратить эти запросы для данной строки; поддерживаются NeuralDeep, Codex и Devin.",
  "Extra attempts shared by transport retries, empty-answer recovery, first-token re-issues and output-limit recovery (a step cut off at max_tokens) until tool progress or a new follow-up. 0 disables these retries. Loop guards, Stop hooks, fallback models and quota-reset waits have separate limits.":
    "Общий лимит повторов после ошибок соединения, пустых ответов, тайм-аута первого токена и упора в предел вывода (шаг оборвался по max_tokens). Сбрасывается после вызова инструмента или нового сообщения. 0 отключает эти повторы. Защита от циклов, Stop-хуки, резервные модели и ожидание квоты имеют отдельные лимиты.",

  "Address the server binds, without a port (default 127.0.0.1). Anything that is not loopback exposes the served directory.":
    "Адрес, на котором слушает сервер, без порта (по умолчанию 127.0.0.1). Любой адрес, кроме loopback, открывает отдаваемый каталог наружу.",
  "Bind host": "Адрес привязки",
  "Host written into the URL the agent hands out, when the browser is on another machine. Empty uses the bind host.":
    "Хост, который подставляется в выдаваемую агентом ссылку, когда браузер находится на другой машине. Пусто - используется адрес привязки.",
  "Offer the preview_server tool (default true). Turning background tasks off turns it off as well.":
    "Предлагать инструмент preview_server (по умолчанию включено). Отключение фоновых задач отключает и его.",
  "Preview server": "Сервер предпросмотра",
  "Public host": "Публичный хост",
  "The preview_server tool: a static file server the agent starts over a project directory, on a free port, so you can open the work in a browser.":
    "Инструмент preview_server: статический файловый сервер, который агент поднимает над каталогом проекта на свободном порту, чтобы работу можно было открыть в браузере.",

  // Root
  "FoxxyCode config": "Конфигурация FoxxyCode",
  "Runtime configuration edited via the Settings UI. Secrets are included in GET responses.":
    "Конфигурация времени выполнения, редактируемая через интерфейс настроек. Секреты включаются в ответы GET.",

  // Providers
  "LLM providers": "Провайдеры LLM",
  "API credentials and transport selection for upstream LLM vendors.":
    "Учётные данные API и выбор транспорта для внешних поставщиков LLM.",
  "Provider name": "Имя провайдера",
  "Logical id used in model ids (provider/model-id). ASCII letters, digits, hyphen, and underscore only; must start with a letter. When api_key is empty, the runtime reads the key from the environment variable NAME_API_KEY (NAME is this field in uppercase with hyphens mapped to underscores).":
    "Логический идентификатор, используемый в id моделей (provider/model-id). Только латинские буквы, цифры, дефис и подчёркивание; должен начинаться с буквы. Если api_key пуст, ключ читается из переменной окружения NAME_API_KEY (NAME — это поле в верхнем регистре, дефисы заменены на подчёркивания).",
  "Provider type": "Тип провайдера",
  "Wire protocol for this provider entry.":
    "Протокол обмена для этой записи провайдера.",
  "API base URL": "Базовый URL API",
  "Optional override of the default API base URL for this provider. For neuraldeep it selects the deployment - https://api.neuraldeep.ru/v1 (Russia) or https://api.neuraldeep.tech/v1 (the international mirror) - and any other value falls back to the first; ignored for codex and devin, which use their official endpoints.":
    "Необязательная замена базового URL API. Для neuraldeep выбирает площадку — https://api.neuraldeep.ru/v1 (Россия) или https://api.neuraldeep.tech/v1 (международное зеркало); любое другое значение откатывается к первой. Игнорируется для codex и devin: они используют свои официальные адреса.",
  "API key": "API-ключ",
  "You may set a literal key, reference ${ENV} in YAML (expanded when the file is loaded), or leave empty so the process reads the conventional NAME_API_KEY variable derived from the provider name (see provider name description).":
    "Можно задать ключ напрямую, сослаться на ${ENV} в YAML (подставляется при загрузке файла) или оставить пустым — тогда процесс прочитает стандартную переменную NAME_API_KEY, производную от имени провайдера (см. описание имени провайдера).",
  "API key command": "Команда получения API-ключа",
  "Optional credential-helper command. When api_key is empty it is run via the detected host shell (pwsh, powershell, or cmd on Windows; bash or sh elsewhere) and its trimmed stdout is used as the key (like git/docker credential helpers or AWS credential_process), letting the provider fetch short-lived or login-issued keys without storing a static secret. On failure resolution falls back to the conventional NAME_API_KEY variable.":
    "Необязательная команда-помощник для получения учётных данных. Если api_key пуст, она запускается через определённый шелл хоста (pwsh, powershell или cmd в Windows; bash или sh в остальных системах), а её обрезанный stdout используется как ключ (как credential helpers в git/docker или AWS credential_process), позволяя получать короткоживущие или выданные при входе ключи без хранения статического секрета. При ошибке разрешение откатывается к стандартной переменной NAME_API_KEY.",
  "Request timeout ms": "Таймаут запроса (мс)",
  "Optional bound on each LLM HTTP request to this provider, including the streamed body read. 0 (the default) sets no client timeout.":
    "Необязательное ограничение на каждый HTTP-запрос к этому провайдеру, включая чтение потокового тела ответа. 0 (по умолчанию) означает отсутствие клиентского таймаута.",
  "HTTP or SOCKS proxy": "HTTP- или SOCKS-прокси",
  "Optional per-provider outbound proxy. Use http:// or https:// for an HTTP proxy, or socks5:// / socks5h:// for SOCKS5 (socks5h resolves hostnames via the proxy). It overrides any proxy inherited from the environment or the editor. NO_PROXY is still honored and local addresses always connect directly. Leave empty to use the environment/editor proxy (HTTP_PROXY/HTTPS_PROXY), or the operating system proxy settings when there is none (on Windows including a PAC script or automatic detection); with neither the connection is direct. Special characters in the login or password must be percent-encoded - the … button next to the field builds the URL for you.":
    "Необязательный исходящий прокси для конкретного провайдера. Используйте http:// или https:// для HTTP-прокси либо socks5:// / socks5h:// для SOCKS5 (socks5h разрешает имена хостов через прокси). Он переопределяет прокси, унаследованный из окружения или из настроек редактора. NO_PROXY по-прежнему учитывается, а локальные адреса всегда подключаются напрямую. Оставьте пустым, чтобы использовать прокси окружения/редактора (HTTP_PROXY/HTTPS_PROXY), а если его нет — системные настройки прокси (в Windows в том числе PAC-скрипт и автоопределение); без них соединение прямое. Спецсимволы в логине и пароле нужно кодировать (percent-encoding) — кнопка … рядом с полем соберёт адрес сама.",

  // Models
  "Logical models": "Логические модели",
  "Named model entries the agent and UI can select; ids reference provider prefixes.":
    "Именованные записи моделей, доступные для выбора агенту и интерфейсу; id ссылаются на префиксы провайдеров.",
  "Model id": "Идентификатор модели",
  "Logical id in the form provider/api-model-id; must match a provider name prefix.":
    "Логический id в виде provider/api-model-id; должен совпадать с префиксом имени провайдера.",
  "Max tokens": "Макс. токенов",
  "Upper bound on completion tokens the model may emit for one assistant message.":
    "Верхняя граница токенов ответа, которые модель может выдать в одном сообщении ассистента.",
  "Upper bound on completion tokens the model may emit for one assistant message. Ignored by Codex because its backend does not accept max_output_tokens.":
    "Верхняя граница токенов одного ответа ассистента. Игнорируется Codex, потому что его backend не принимает max_output_tokens.",
  Temperature: "Температура",
  "Sampling temperature for this logical model (0 = deterministic, higher = more random).":
    "Температура сэмплирования для этой логической модели (0 = детерминированно, выше = более случайно).",
  "Context window (tokens)": "Окно контекста (токены)",
  "The model's context window: what the composer context ring and automatic compaction measure against. 0 reads it from the provider's model listing when it reports one, else 128000.":
    "Окно контекста модели: по нему считаются индикатор контекста в композере и автоматическое сжатие. 0 — взять из списка моделей провайдера, если он сообщает окно, иначе 128000.",
  Multimodal: "Мультимодальность",
  "When true, the model accepts image or file inputs in addition to text. The UI will offer file attachment for messages sent with this model.":
    "Если включено, модель принимает изображения или файлы в дополнение к тексту. Интерфейс предложит прикрепление файлов для сообщений, отправляемых этой моделью.",
  "Reasoning levels": "Уровни рассуждения",
  "Optional override of the reasoning levels offered for this model (e.g. low, medium, high). Leave empty to auto-detect from the model id; an explicit empty list hides the reasoning selector.":
    "Необязательная замена уровней рассуждения для этой модели (например, low, medium, high). Оставьте пустым для автоопределения по id модели; явно пустой список скрывает выбор уровня рассуждения.",
  "Default reasoning level": "Уровень рассуждения по умолчанию",
  "Reasoning level pre-selected for new chats with this model. Must be one of the resolved reasoning levels; ignored otherwise.":
    "Уровень рассуждения, выбранный по умолчанию для новых чатов с этой моделью. Должен быть одним из доступных уровней; иначе игнорируется.",
  "Stream responses": "Потоковая выдача ответа",
  "Leave on to receive the answer token by token over SSE. Turn off to send one blocking request and wait for the whole answer, for servers or proxies that handle event streams badly; the transcript then fills in at once instead of typing out. Not available for codex models, whose backend is streaming-only.":
    "Оставьте включённым, чтобы получать ответ по токенам через SSE. Выключите, чтобы отправлять один блокирующий запрос и ждать ответ целиком — для серверов и прокси, которые плохо работают с потоками событий; тогда транскрипт заполняется разом, а не печатается. Недоступно для моделей codex: их бэкенд работает только потоком.",

  // Subagents
  Subagents: "Субагенты",
  "User-defined child agents the model can delegate to with spawn_agent. Definitions are markdown files with YAML frontmatter; each run is a background task of the parent session with its own child session and transcript.":
    "Дочерние агенты, которым модель делегирует задачи через spawn_agent. Определения — markdown-файлы с YAML-frontmatter; каждый запуск — фоновая задача родительской сессии со своей дочерней сессией и транскриптом.",
  "Register the spawn_agent tool and list the subagent catalog in the system prompt (default true).":
    "Регистрировать инструмент spawn_agent и перечислять каталог субагентов в системном промпте (по умолчанию включено).",
  "Definition directories": "Каталоги определений",
  "Lowest priority first; later entries override earlier ones by name. ${FOXXYCODE_HOME} and ${CWD} expand. Directories inside the workspace are project scope and follow the trust policy.":
    "Сначала наименее приоритетные; более поздние записи переопределяют ранние по имени. ${FOXXYCODE_HOME} и ${CWD} раскрываются. Каталоги внутри рабочей области относятся к проектной области и подчиняются политике доверия.",
  "Project definitions": "Проектные определения",
  'Definitions found inside the workspace travel with the checkout. "ask": load them but refuse to spawn one until it is approved for this workspace on the machine running foxxycode (foxxycode agents trust there, or POST /foxxycode/subagents/{name}/trust). "allow": treat them like your own files. "deny": never read them.':
    "Определения из рабочей области приезжают вместе с чекаутом. «ask»: загружать, но отказывать в запуске, пока файл не одобрен для этой рабочей области на машине, где запущен foxxycode (там: foxxycode agents trust или POST /foxxycode/subagents/{name}/trust). «allow»: считать своими файлами. «deny»: никогда не читать.",
  "How many subagent runs the whole process may have in flight at once (default 4). Extra spawns are refused, not queued.":
    "Сколько запусков субагентов процесс может вести одновременно (по умолчанию 4). Лишние запуски отклоняются, а не ставятся в очередь.",
  "Max depth": "Глубина вложенности",
  "How deep spawning may nest: 1 lets a session spawn subagents that cannot spawn further (default), 0 forbids spawning everywhere.":
    "Насколько глубоко можно вкладывать запуски: 1 — сессия запускает субагентов, которые сами запускать не могут (по умолчанию), 0 — запуск запрещён везде.",
  "Hard limit for one run whose definition and call give no timeout (default 1800); capped by the background max timeout.":
    "Жёсткий лимит одного запуска, если ни определение, ни вызов не задают таймаут (по умолчанию 1800); ограничен максимальным таймаутом фоновых задач.",
  "ReAct rounds a child may take; 0 follows agent.max_turns.":
    "Сколько раундов ReAct может сделать дочерний агент; 0 — как agent.max_turns.",

  // MCP servers (+ env / headers)
  "MCP servers": "Серверы MCP",
  "Model Context Protocol servers started or contacted for new sessions.":
    "Серверы Model Context Protocol, запускаемые или используемые для новых сессий.",
  "Server type": "Тип сервера",
  "stdio runs a local command; http speaks streamable HTTP to the url (with legacy-SSE fallback); sse forces the legacy HTTP+SSE transport.":
    "stdio запускает локальную команду; http использует Streamable HTTP по указанному URL (с откатом на legacy SSE); sse принудительно использует legacy-транспорт HTTP+SSE.",
  "Server name": "Имя сервера",
  "Stable id referenced by the agent; must be unique in this list.":
    "Стабильный id, на который ссылается агент; должен быть уникальным в этом списке.",
  Command: "Команда",
  "Executable for stdio transport (leave empty when using http url). ${CWD} expands to the session cwd.":
    "Исполняемый файл для транспорта stdio (оставьте пустым при использовании http url). ${CWD} раскрывается в cwd сессии.",
  Arguments: "Аргументы",
  "Argv passed after command for stdio MCP servers. ${CWD} expands to the session cwd.":
    "Аргументы (argv), передаваемые после команды для stdio-серверов MCP. ${CWD} раскрывается в cwd сессии.",
  Environment: "Окружение",
  "Extra environment variables for the stdio child process. ${CWD} in a value expands to the session cwd.":
    "Дополнительные переменные окружения для дочернего stdio-процесса. ${CWD} в значении раскрывается в cwd сессии.",
  "Variable name": "Имя переменной",
  "Environment variable name passed to the MCP process.":
    "Имя переменной окружения, передаваемой процессу MCP.",
  Value: "Значение",
  "Variable value.": "Значение переменной.",
  "MCP URL": "URL MCP",
  "HTTP(S) endpoint when type selects an HTTP-based MCP server. ${CWD} expands to the session cwd.":
    "HTTP(S)-эндпоинт, когда выбран тип HTTP-сервера MCP. ${CWD} раскрывается в cwd сессии.",
  "HTTP headers": "HTTP-заголовки",
  "Optional headers sent with MCP HTTP requests. ${CWD} in a value expands to the session cwd.":
    "Необязательные заголовки, отправляемые с HTTP-запросами MCP. ${CWD} в значении раскрывается в cwd сессии.",
  "Header name": "Имя заголовка",
  "HTTP header name for MCP HTTP transports.":
    "Имя HTTP-заголовка для HTTP-транспортов MCP.",
  "Header value": "Значение заголовка",
  "HTTP header value.": "Значение HTTP-заголовка.",
  "Ignore SSL certificate errors": "Игнорировать проверку SSL",
  "Connect to this http/sse server without verifying its TLS certificate, so a self-signed or expired certificate works. Removes the protection against a man in the middle; use only on trusted networks.":
    "Подключаться к этому http/sse-серверу, не проверяя его TLS-сертификат, — чтобы работал самоподписанный или просроченный сертификат. Снимает защиту от подмены соединения; используйте только в доверенной сети.",
  Disabled: "Отключён",
  "Skip connecting this server without removing its definition.":
    "Не подключать этот сервер, сохранив его описание.",
  "Disabled tools": "Отключённые инструменты",
  "Tool names of this server hidden from the agent.":
    "Названия инструментов этого сервера, скрытых от агента.",

  // Agent
  "ReAct agent": "Агент ReAct",
  "Defaults for the main agent loop (model id and safety caps).":
    "Настройки по умолчанию для основного цикла агента (id модели и предохранительные лимиты).",
  "Default model": "Модель по умолчанию",
  "Logical model id from the models list used when the client omits a model.":
    "Логический id модели из списка моделей, используемый, когда клиент не указывает модель.",
  "Max turns": "Макс. шагов",
  "Cap on ReAct iterations (LLM calls plus tool rounds) for one user request; 0 means no limit.":
    "0 отключает лимит итераций ReAct (вызовы LLM плюс раунды инструментов) на один запрос пользователя.",
  "Max tokens per turn": "Макс. токенов за шаг",
  "Upper bound on total tokens (prompt + completion) the model may use in one agent step.":
    "Верхняя граница суммарных токенов (промпт + ответ), которые модель может использовать за один шаг агента.",
  "LLM retry max": "Макс. повторов LLM",
  "Retries after retryable LLM errors such as HTTP 429 before failing the turn (an explicit 0 disables retries).":
    "Число повторов после устранимых ошибок LLM (например, HTTP 429) до провала шага (явный 0 отключает повторы).",
  "LLM retry base ms": "Базовая задержка повтора LLM (мс)",
  "Initial backoff between LLM retries in milliseconds; a server-provided pause (Retry-After) overrides it.":
    "Начальная задержка между повторами LLM в миллисекундах; пауза, заданная сервером (Retry-After), имеет приоритет.",
  "LLM min interval ms": "Мин. интервал LLM (мс)",
  "Minimum gap between consecutive LLM calls in milliseconds, retries included (0 disables pacing).":
    "Минимальный промежуток между последовательными вызовами LLM в миллисекундах, включая повторы (0 отключает ограничение).",
  "LLM first token timeout ms": "Таймаут первого токена LLM (мс)",
  "How long a streamed LLM call may stay silent before the turn cancels it (an explicit 0 disables the guard).":
    "Сколько потоковый вызов LLM может молчать, прежде чем ход его отменит (явный 0 отключает защиту).",
  "LLM stream idle timeout ms": "Таймаут простоя потока LLM (мс)",
  "How long a streamed LLM call that has already delivered something may deliver nothing more before the stream is cut as stalled; the partial answer is kept. Keep-alive comments do not count as delivery (an explicit 0 disables the guard).":
    "Сколько потоковый вызов LLM, уже выдавший часть ответа, может больше ничего не присылать, прежде чем поток будет оборван как зависший; начатый ответ сохраняется. Keep-alive-комментарии не считаются (явный 0 отключает защиту).",
  "Retry a failed provider call": "Повторять неудавшийся запрос к провайдеру",
  "When a model call fails without producing any output - silence, a dropped connection, a provider timeout, a 5xx - wait and send the same request again instead of failing the turn. A request the endpoint refused (4xx) is not retried, and neither is a call that already streamed something, so nothing can be duplicated. Off restores the immediate error.":
    "Если вызов модели упал, не выдав ничего — молчание, обрыв соединения, таймаут провайдера, 5xx — подождать и отправить тот же запрос снова, вместо того чтобы завалить ход. Запрос, отвергнутый сервером (4xx), не повторяется, равно как и вызов, успевший что-то выдать, — так что текст не задваивается. Выключено — сразу ошибка, как раньше.",
  "Retry delays ms": "Задержки перед повторами (мс)",
  "Pause before each retry, in milliseconds. The last entry repeats for every later attempt, so 60000, 180000, 300000 means one minute, then three, then five minutes forever.":
    "Пауза перед каждым повтором при молчании провайдера, в миллисекундах. Последнее значение повторяется для всех дальнейших попыток: 60000, 180000, 300000 — это минута, затем три, затем каждые пять минут.",
  "Retry budget ms": "Бюджет повторов (мс)",
  "Total time that may be spent waiting between retries of one call before the turn gives up and shows the error. An explicit 0 retries until the model answers or you press Stop.":
    "Сколько всего времени можно потратить на паузы между повторами одного вызова, прежде чем ход сдастся и покажет ошибку. Явный 0 — повторять, пока модель не ответит или пока вы не нажмёте «Стоп».",
  "Continue a cut answer": "Продолжать оборванный ответ",
  "When the provider cuts an answer that already has text - the stream stalls, drops or fails with a 5xx - keep the text and ask the model to carry on from where it stopped. Off, the turn ends at the cut, keeps the text and says why.":
    "Если провайдер оборвал ответ, в котором уже есть текст (поток завис, прервался или вернул 5xx), текст сохраняется, и модель просят продолжить с места обрыва. Выключено — ход завершается на обрыве, сохраняет текст и объясняет причину.",
  "Continuation limit": "Лимит продолжений",
  "How many times one turn may carry on a cut answer before it ends with a notice (0 ends the turn at the first cut).":
    "Сколько раз за один ход можно продолжить оборванный ответ, прежде чем ход завершится с уведомлением (0 — завершать ход при первом обрыве).",
  "Continuation delays after an error ms":
    "Паузы перед продолжением после ошибки (мс)",
  "Pause before each continuation after a provider failure cut the answer (a 5xx, a dropped stream), in milliseconds. The last entry repeats.":
    "Пауза перед каждым продолжением после того, как сбой провайдера оборвал ответ (5xx, обрыв потока), в миллисекундах. Последнее значение повторяется.",
  "Longest Retry-After ms": "Предел Retry-After (мс)",
  "Longest pause a provider may ask for (Retry-After) before a cut answer is carried on (an explicit 0 ignores Retry-After).":
    "Самая длинная пауза, которую провайдер может запросить (Retry-After) перед продолжением оборванного ответа (явный 0 — не учитывать Retry-After).",
  "Continuation delays ms": "Паузы перед продолжением (мс)",
  "Pause before each continuation after a stall, in milliseconds. The last entry repeats; the default 0 carries on at once, because the guard has already waited out the silence.":
    "Пауза перед каждым продолжением после зависания, в миллисекундах. Последнее значение повторяется; по умолчанию 0 — продолжать сразу, потому что защита уже выждала тишину.",
  "Loop guard": "Защита от зацикливания",
  "Stop a response that degenerates into repeating itself, block a tool called over and over with identical arguments, and block a sequence of calls the model keeps rotating through.":
    "Останавливать ответ, выродившийся в повтор самого себя, блокировать инструмент, который вызывают снова и снова с теми же аргументами, и блокировать последовательность вызовов, которую модель крутит по кругу.",
  "Loop tool repeat limit": "Лимит повторов инструмента",
  "Consecutive identical tool calls before the loop guard steps in (0 disables the check).":
    "Сколько одинаковых вызовов инструмента подряд допускается до вмешательства защиты (0 отключает проверку).",
  "Loop stream repeat cycles": "Циклов повтора в потоке",
  "Identical back-to-back output cycles inside one streamed response before it is cut (0 disables the check).":
    "Сколько одинаковых циклов вывода подряд внутри одного потокового ответа допускается до его обрыва (0 отключает проверку).",
  "Loop tool cycle repeats": "Повторов цикла вызовов",
  "Repetitions of the same sequence of tool calls before the loop guard steps in, which is what catches a model rotating through several calls instead of repeating one (0 disables the check).":
    "Сколько раз подряд может повториться одна и та же последовательность вызовов до вмешательства защиты; именно это ловит модель, которая крутит несколько вызовов по кругу, а не повторяет один (0 отключает проверку).",
  "Loop stuck action": "Действие при зацикливании",
  'What the guard does once a tool loop has survived every nudge. "quarantine" (default) blocks the looping calls for the rest of the turn and lets it continue to a real answer; "stop" ends the turn with a notice.':
    'Что делает защита, когда цикл вызовов пережил все подсказки. "quarantine" (по умолчанию) блокирует зациклившиеся вызовы до конца хода и даёт ходу дойти до настоящего ответа; "stop" завершает ход уведомлением.',
  "Loop nudge max": "Макс. подсказок при зацикливании",
  "How many times one turn may be nudged back on track before the loop guard stops it.":
    "Сколько раз за один шаг модель можно подтолкнуть вернуться к задаче, прежде чем защита остановит шаг.",

  // Autocomplete
  Autocomplete: "Автодополнение",
  "LLM-backed inline code completion in the editor plugins: the greyed suggestion drawn ahead of the caret and accepted with Tab.":
    "Автодополнение кода на базе LLM в плагинах редакторов: серая подсказка перед курсором, принимаемая клавишей Tab.",
  "Turns on inline suggestions in the editor plugins. Off by default, unlike the other optional passes: a suggestion is requested as you type, so this spends tokens on every keystroke.":
    "Включает встроенные подсказки в плагинах редакторов. По умолчанию выключено, в отличие от остальных необязательных проходов: подсказка запрашивается по мере набора, то есть расходует токены на каждое нажатие клавиши.",
  "Completion model": "Модель автодополнения",
  "Model override for the suggestion pass; empty uses the ReAct agent model. Speed matters more than cleverness here, because a suggestion is worthless once you have typed past it.":
    "Модель для прохода подсказок; при пустом значении берётся модель агента ReAct. Здесь важнее скорость, чем сообразительность: подсказка бесполезна, если вы уже набрали текст дальше.",
  "Prompt mode": "Режим промпта",
  'How the hole in the code reaches the model. "auto" uses native fill-in-the-middle tokens through a raw completion when the model family (Qwen-Coder, DeepSeek-Coder, CodeLlama, StarCoder, Codestral) and provider allow it, and a chat prompt otherwise. "chat" always sends a chat prompt. "fim" always sends FIM tokens and reports an error when that is not possible.':
    "Как пропуск в коде попадает в модель. «auto» отправляет родные токены fill-in-the-middle через raw completion, если семейство модели (Qwen-Coder, DeepSeek-Coder, CodeLlama, StarCoder, Codestral) и провайдер это позволяют, иначе — chat-промпт. «chat» всегда отправляет chat-промпт. «fim» всегда отправляет FIM-токены и сообщает об ошибке, если это невозможно.",
  "Sampling temperature for suggestions. 0 (the default) is greedy: the same context yields the same suggestion, which is what lets a suggestion survive the next keystroke.":
    "Температура сэмплирования подсказок. 0 (по умолчанию) — жадный выбор: один и тот же контекст даёт одну и ту же подсказку, благодаря чему она переживает следующее нажатие клавиши.",
  "Related files": "Связанные файлы",
  "How many other open editor tabs are excerpted (first lines: imports and signatures) into the prompt, so the model sees symbols from neighbouring files. 0 disables it (default 3).":
    "Сколько других открытых вкладок редактора попадает в промпт выдержками (первые строки: импорты и сигнатуры), чтобы модель видела символы из соседних файлов. 0 отключает (по умолчанию 3).",
  Trigger: "Триггер",
  'When to ask the model. "auto" suggests while you type, after the debounce pause. "manual" suggests only when you press the editor shortcut.':
    "Когда обращаться к модели. «auto» подсказывает по ходу набора, после паузы дебаунса. «manual» подсказывает только по горячей клавише редактора.",
  "Debounce ms": "Дебаунс, мс",
  "How long typing must pause before an automatic request goes out. Ignored when the trigger is manual (default 350).":
    "Насколько долго должен длиться перерыв в наборе, прежде чем уйдёт автоматический запрос. Игнорируется при ручном триггере (по умолчанию 350).",
  "Suggestion max tokens": "Макс. токенов подсказки",
  "Completion token cap for one suggestion. Small values keep suggestions short and quick (default 128).":
    "Лимит токенов ответа на одну подсказку. Малые значения делают подсказки короткими и быстрыми (по умолчанию 128).",
  "How long one suggestion request may take before the editor abandons it (default 4000).":
    "Сколько может длиться один запрос подсказки, прежде чем редактор от него откажется (по умолчанию 4000).",
  "Multi-line suggestions": "Многострочные подсказки",
  "Allow one suggestion to span several lines. When off, only the first line of a suggestion is kept, so completion never grows past the caret line (default on).":
    "Разрешить подсказке занимать несколько строк. Если выключено, остаётся только первая строка подсказки, и дополнение не выходит за строку курсора (по умолчанию включено).",
  "Max prefix bytes": "Макс. байт до курсора",
  "How much of the text before the caret is sent as context (default 8000).":
    "Сколько текста перед курсором отправляется как контекст (по умолчанию 8000).",
  "Max suffix bytes": "Макс. байт после курсора",
  "How much of the text after the caret is sent as context (default 2000).":
    "Сколько текста после курсора отправляется как контекст (по умолчанию 2000).",

  // Tools
  "Tools and permissions": "Инструменты и разрешения",
  "Filesystem and shell policy for built-in tools.":
    "Политика файловой системы и шелла для встроенных инструментов.",
  "Tool output limits": "Лимиты вывода инструментов",
  "Maximum lines each tool result or error may return into the LLM context. Positive limits also apply a 64 KiB per-call byte ceiling. 0 disables both limits; unset uses the built-in default.":
    "Максимум строк результата или ошибки инструмента в контексте LLM. Положительный лимит также включает предел 64 КиБ на вызов. 0 отключает оба ограничения; пустое значение использует встроенный лимит.",
  read: "read",
  "Max lines for a read page or directory listing (default 1000).":
    "Максимум строк страницы файла или списка каталога (по умолчанию 1000).",
  grep: "grep",
  "Max grep records (default 200).":
    "Максимум записей grep (по умолчанию 200).",
  glob: "glob",
  "Max paths from glob (default 300).":
    "Максимум путей от glob (по умолчанию 300).",
  print_tree: "print_tree",
  "Max directory-tree lines (default 400).":
    "Максимум строк дерева каталогов (по умолчанию 400).",
  run_command: "run_command",
  "Max stdout and stderr lines (default 500).":
    "Максимум строк stdout и stderr (по умолчанию 500).",
  ssh_run_command: "ssh_run_command",
  "Max remote command output lines (default 500).":
    "Максимум строк вывода удалённой команды (по умолчанию 500).",
  webfetch: "webfetch",
  "Max fetched page lines (default 800).":
    "Максимум строк загруженной страницы (по умолчанию 800).",
  websearch: "websearch",
  "Max search result lines (default 200).":
    "Максимум строк результатов поиска (по умолчанию 200).",
  default: "По умолчанию",
  "Limit for unlisted and MCP tools (default 1000; 0 is unlimited).":
    "Лимит для остальных инструментов и MCP (по умолчанию 1000; 0 — без ограничений).",
  "Background tasks": "Фоновые задачи",
  "Commands the agent runs detached in the session task pool instead of blocking a turn.":
    "Команды, которые агент запускает отдельно в пуле задач сессии, вместо того чтобы занимать ход.",
  "Offer the background option on run_command and the background task tools (default true).":
    "Предлагать флаг background у run_command и инструменты фоновых задач (по умолчанию включено).",
  "Max concurrent": "Максимум одновременно",
  "How many background tasks one session may run at once (default 5).":
    "Сколько фоновых задач сессия может выполнять одновременно (по умолчанию 5).",
  "Default timeout (s)": "Таймаут по умолчанию (с)",
  "Hard limit for a task started without a timeout or a duration estimate (default 900).":
    "Жёсткий предел для задачи, запущенной без таймаута и без оценки длительности (по умолчанию 900).",
  "Max timeout (s)": "Максимальный таймаут (с)",
  "Ceiling applied to any requested or estimated timeout (default 3600).":
    "Потолок для любого запрошенного или рассчитанного таймаута (по умолчанию 3600).",
  "Output buffer (bytes)": "Буфер вывода (байты)",
  "How much of each task's output stays in memory for the ticker; the full log still goes to the session bundle (default 262144).":
    "Сколько вывода каждой задачи хранится в памяти для индикатора; полный лог всё равно пишется в бандл сессии (по умолчанию 262144).",
  "Permission mode": "Режим разрешений",
  'Controls when the agent asks for user approval before running tools. "ask": approve commands and writes. "accept_edits": auto-approve writes, approve commands. "bypass": skip all prompts.':
    "Определяет, когда агент запрашивает подтверждение перед запуском инструментов. «ask»: подтверждать команды и запись. «accept_edits»: автоматически подтверждать запись, спрашивать про команды. «bypass»: пропускать все запросы.",
  "Command allowlist": "Белый список команд",
  "If non-empty, only these shell command prefixes may run without extra policy.":
    "Если список не пуст, без дополнительной политики могут выполняться только эти префиксы команд шелла.",
  "Permission timeout (s)": "Таймаут запроса разрешения (с)",
  "How long a permission prompt may wait for the operator before the tool call is cancelled instead (0 waits forever).":
    "Сколько запрос разрешения может ждать оператора, прежде чем вызов инструмента будет отменён (0 — ждать бесконечно).",
  "Forbid the model from running the plan itself":
    "Запретить модели самой начать выполнять план",
  "In plan mode, hide plan_exit and refuse any tool outside the plan allowlist, so only you can start the implementation from the plan card. Off by default; editor plugins turn it on.":
    "В режиме плана скрывает plan_exit и отклоняет любой инструмент вне списка плана, поэтому реализацию запускаете только вы — кнопкой на карточке плана. По умолчанию выключено; плагины редакторов включают его сами.",

  // Skills
  Skills: "Скилы",
  "Slash commands and skill packs discovered from these directories.":
    "Слэш-команды и наборы скилов, обнаруживаемые в этих каталогах.",
  "Skill directories": "Каталоги скилов",
  "Search paths for skills. Defaults: ~/.agents/skills (global, shared with npx skills / npx skillsbd), ${FOXXYCODE_HOME}/skills (foxxycode-specific), ${CWD}/.foxxycode/skills (project-local). ${FOXXYCODE_HOME} expands when the file is loaded; ${CWD} stays in the entry and expands per session against that session's workspace.":
    "Пути поиска скилов. По умолчанию: ~/.agents/skills (глобально, общий с npx skills / npx skillsbd), ${FOXXYCODE_HOME}/skills (для foxxycode), ${CWD}/.foxxycode/skills (в проекте). ${FOXXYCODE_HOME} подставляется при загрузке файла; ${CWD} остаётся в записи и раскрывается для каждой сессии против её рабочей папки.",
  "Remote skill sources": "Удалённые источники скилов",
  "Remote skill sources to install from: GitHub owner/repo[@ref], a git URL, or an http(s) URL to an agents-standard marketplace.json. Fetched on demand via Sync (never automatically) into the managed skills dir. EvilFreelancer/rpa-skills, the marketplace the bundled rpa-* skills are published from, is always in effect as a system source and is not part of this list.":
    "Удалённые источники для установки скилов: GitHub owner/repo[@ref], git-URL или http(s)-ссылка на marketplace.json стандарта agents. Загружаются по требованию через Sync (не автоматически) в управляемый каталог скилов. EvilFreelancer/rpa-skills — каталог, из которого опубликованы встроенные скилы rpa-*, — всегда действует как системный источник и в этот список не входит.",
  "Auto-discovery": "Авто-обнаружение",
  "Offer the model-driven load_skill tool so the agent can pull a catalogued skill's instructions into a turn on its own. Unset defaults to true.":
    "Предлагать инструмент load_skill: агент сам подтягивает инструкции подходящего скила в ход. По умолчанию включено.",

  // Memory
  Memory: "Память",
  "Long-term memory": "Долговременная память",
  "Optional memory subagent (requires the memory build tag and a provider).":
    "Необязательный агент памяти (требует сборки с тегом memory и провайдера).",
  "Runs the memory subagent on every user turn (memory build tag).":
    "Запускает агента памяти на каждом ходе пользователя (требуется тег memory).",
  "Memory model": "Модель памяти",
  "Logical model the memory subagent runs on; empty uses the session's model.":
    "Логическая модель агента памяти; если поле пусто, используется модель сессии.",
  "Memory root": "Корень памяти",
  "Filesystem root for memory markdown; empty uses ${FOXXYCODE_HOME}/memory.":
    "Корневой каталог файловой системы для markdown памяти; пусто — ${FOXXYCODE_HOME}/memory.",
  "Recall max turns": "Макс. шагов извлечения",
  "Bounds the memory subagent's rounds together with persist_max_turns; the cap is the larger of the two.":
    "Ограничивает шаги агента памяти вместе с persist_max_turns; действует большее из двух значений.",
  "Persist max turns": "Макс. шагов сохранения",
  "Bounds the memory subagent's rounds together with recall_max_turns; the cap is the larger of the two.":
    "Ограничивает шаги агента памяти вместе с recall_max_turns; действует большее из двух значений.",
  "Max tokens per call": "Макс. токенов на вызов",
  "Completion token cap for the memory model's calls.":
    "Лимит токенов ответа для вызовов модели памяти.",
  "Wait for the report (seconds)": "Ожидание отчёта (с)",
  "How long a turn waits for the memory subagent's report before its first model call; 0 never waits (default 20).":
    "Сколько ход ждёт отчёта агента памяти перед первым вызовом модели; 0 — не ждать (по умолчанию 20).",
  "Run timeout (seconds)": "Лимит времени запуска (с)",
  "Hard limit of one memory run, capped by tools.background.max_timeout_seconds (default 300).":
    "Жёсткий лимит одного запуска памяти с учётом tools.background.max_timeout_seconds (по умолчанию 300).",
  "Runs kept per session": "Запусков на сессию",
  "Finished memory runs kept in the Tasks drawer per session, task record and child transcript alike; 0 keeps all (default 20).":
    "Число завершённых запусков памяти в панели задач на сессию вместе с журналами и дочерними транскриптами; 0 сохраняет все (по умолчанию 20).",
  "Additional instructions": "Дополнительные инструкции",
  "Your own instructions for the memory subagent, a section of its system prompt; the main agent never sees them.":
    "Ваши инструкции для агента памяти в его системном запросе; основной агент их не видит.",
  "Additional instructions cap (characters)":
    "Лимит дополнительных инструкций (символы)",
  "Longer instructions are cut at this many characters, with a warning in the log; 0 means no cap.":
    "Более длинные инструкции обрезаются до указанного числа символов с предупреждением в журнале; 0 снимает лимит.",
  "Max search hits": "Макс. результатов поиска",
  "Maximum snippets returned by memory search tools.":
    "Максимальное число фрагментов, возвращаемых инструментами поиска по памяти.",
  "Note size cap (characters)": "Предел размера заметки (символы)",
  "Longest body one saved note may have, in characters; 0 means no cap (default 900).":
    "Наибольшая длина тела одной сохраняемой заметки в символах; 0 без предела (по умолчанию 900).",

  // Compaction
  "Automatic context compaction": "Автоматическое сжатие контекста",
  "Summarize older turns when the conversation approaches the model context window.":
    "Сжимает старые шаги диалога в сводку, когда контекст приближается к пределу окна модели.",
  "Turns on auto-compaction; only fires near the context window.":
    "Включает авто-сжатие; срабатывает только у предела окна контекста.",
  "Compaction model": "Модель сжатия",
  "Model override for the summary pass; empty uses agent model.":
    "Замена модели для прохода сводки; пусто — используется модель агента.",
  "Fallback summarizer models": "Запасные модели сводки",
  "Summarizer models tried in order when the one before them fails. The session's own model is the last resort whether or not it is listed here.":
    "Модели сводки, которые пробуются по порядку, когда предыдущая не ответила. Модель самой сессии остаётся последним вариантом, даже если её нет в списке.",
  "Fallback memory models": "Запасные модели памяти",
  "Models the memory subagent tries in order when the one before them fails before answering. The session's own model is the last resort whether or not it is listed.":
    "Модели, которые агент памяти пробует по порядку при сбое до начала ответа. Модель сессии остаётся последним вариантом, даже если её нет в списке.",
  "Threshold percent": "Порог, %",
  "Trigger at this percent of the model context window: its max_context_tokens, else the window its provider reports, else 128000. Default 80.":
    "Порог срабатывания в процентах от окна контекста модели. Размер окна берётся из max_context_tokens, из данных провайдера или равен 128000. По умолчанию 80 %.",
  "Keep recent turns": "Сохранять последних шагов",
  "Most recent user turns preserved verbatim (default 2). With no more turns than that, automatic compaction keeps only the prompt being answered and the manual command keeps none.":
    "Сколько последних шагов пользователя сохраняется без изменений (по умолчанию 2). Если шагов не больше этого числа, автоматическое сжатие оставляет только текущий запрос, а ручная команда — ничего.",
  "Read/grep result eviction": "Вытеснение результатов read/grep",
  "Collapse superseded read/grep results to placeholders when building the LLM request; the persisted transcript remains untouched.":
    "Заменяет устаревшие результаты read/grep плейсхолдерами в запросе LLM; сохранённая история не изменяется.",
  "Master switch for result eviction. Defaults to true.":
    "Главный переключатель вытеснения результатов. По умолчанию включён.",
  "Keep recent results": "Сохранять последние результаты",
  "Most recent evictable results kept as a working window (default 2).":
    "Количество последних вытесняемых результатов в рабочем окне (по умолчанию 2).",
  "Min result bytes": "Минимальный размер результата",
  "Results at or below this size are never evicted (default 2000; 0 makes every result a candidate).":
    "Результаты этого размера или меньше не вытесняются (по умолчанию 2000; 0 делает кандидатами все результаты).",
  "Start at (%)": "Начинать с (%)",
  "Evict only once the estimated context reaches this percent of the model's context window (default 50; 0 evicts from the first result). Below it the history is sent untouched so the provider's prompt cache holds.":
    "Вытеснять, только когда оценка контекста достигла этого процента окна модели (по умолчанию 50; 0 — с первого результата). До порога история уходит без правок, и кэш промпта у провайдера сохраняется.",

  // Title
  "Automatic session title": "Автоматический заголовок сессии",
  "Generate a short LLM thread title after the first exchange in a fresh, non-pinned session.":
    "Генерирует короткий заголовок диалога после первого обмена в новой, не закреплённой сессии.",
  "Turns on backend auto-title generation for all clients.":
    "Включает генерацию заголовка на бэкенде для всех клиентов.",
  "Title model": "Модель заголовка",
  "Model override for the title pass; empty uses agent model. A small, cheap model is a good choice.":
    "Замена модели для прохода заголовка; пусто — используется модель агента. Хорошо подойдёт маленькая дешёвая модель.",
  "Title max tokens": "Макс. токенов заголовка",
  "Completion token cap for the title generation.":
    "Лимит токенов ответа для генерации заголовка.",

  // Scheduler
  Scheduler: "Планировщик",
  "Cron-style scheduled jobs (requires scheduler build tag). A run is a background agent task under the job's own session, the job's run history.":
    "Задачи по расписанию в стиле cron (требует сборки с тегом scheduler). Каждый запуск — фоновая агентная задача в постоянной сессии задания, где хранится история запусков.",
  "When true, this process may run the scheduler daemon and REST.":
    "Если включено, этот процесс может запускать демон планировщика и REST.",
  "Project jobs": "Проектные задания",
  'Jobs in a workspace\'s .foxxycode/scheduler travel with the checkout. "ask": list them but run nothing until that exact job is approved for this workspace (the shield in the scheduler drawer). "allow": run them like your own jobs. "deny": never run them.':
    "Задания в .foxxycode/scheduler рабочей папки приходят вместе с репозиторием. ask: показывать их, но не запускать, пока задание не одобрено для этой папки (щит в панели планировщика). allow: запускать как свои. deny: никогда не запускать.",
  "Jobs directory": "Каталог задач",
  "Directory of job markdown definitions.":
    "Каталог с markdown-описаниями задач.",
  "Max queue": "Макс. очередь",
  "Runs in flight across all jobs at once; a due slot past the cap is skipped, a manual run refused.":
    "Максимум одновременных запусков всех заданий. Превышающий лимит запуск по расписанию пропускается, а ручной отклоняется.",
  "Run timeout": "Таймаут запуска",
  "Wall-clock limit of one run, e.g. 30m or 1h30m (the task pool caps it at tools.background.max_timeout_seconds).":
    "Ограничение времени одного запуска, например 30m или 1h30m (с учётом предела tools.background.max_timeout_seconds).",
  "Retain runs": "Хранить запуски",
  "Finished runs kept per job (task records and transcripts); older ones are removed when a run finishes.":
    "Число завершённых запусков на каждое задание (записи задач и транскрипты). Более старые удаляются при завершении нового запуска.",

  // Prompts
  Prompts: "Промпты",
  "Built-in system prompt files relative to dir.":
    "Встроенные файлы системных промптов относительно каталога.",
  "Prompts directory": "Каталог промптов",
  "Optional override directory for prompt markdown files.":
    "Необязательный каталог-замена для markdown-файлов промптов.",
  "Agent prompt file": "Файл промпта агента",
  "Filename for the main agent system prompt.":
    "Имя файла основного системного промпта агента.",
  "Plan prompt file": "Файл промпта плана",
  "Filename for plan-mode system prompt.":
    "Имя файла системного промпта режима планирования.",
  "Ask prompt file": "Файл промпта вопросов",
  "Filename for ask-mode system prompt.":
    "Имя файла системного промпта режима вопросов.",
  "Per-provider prompts": "Промпты по провайдеру",
  "Select a system prompt tuned to the active model family (falls back to the shared prompt).":
    "Выбирать системный промпт под семейство активной модели (с откатом на общий промпт).",
  "Use a per-family prompt file (agent.<family>.md) when available.":
    "Использовать файл промпта под семейство (agent.<family>.md), когда он есть.",

  // Instructions
  Instructions: "Инструкции",
  "Files read from the session working directory and appended to the system prompt as project instructions (AGENTS.md-compatible).":
    "Файлы, читаемые из рабочего каталога сессии и добавляемые к системному промпту как инструкции проекта (совместимо с AGENTS.md).",
  "Instruction files": "Файлы инструкций",
  'Instruction files, read in the order listed. ${FOXXYCODE_HOME}, ${CWD} and a leading ~ expand; an absolute entry is read as it stands, a relative one resolves against the session CWD. Defaults to ["AGENTS.md", "DESIGN.md"]; the agent home has its own pair, read ahead of this list whenever it exists.':
    'Файлы инструкций, читаются в указанном порядке. ${FOXXYCODE_HOME}, ${CWD} и ведущая ~ раскрываются; абсолютный путь читается как есть, относительный — от CWD сессии. По умолчанию ["AGENTS.md", "DESIGN.md"]; у домашнего каталога агента своя пара этих файлов, она читается перед списком, если существует.',

  // Logger
  Logger: "Логирование",
  "Process log level, outputs, and rotation.":
    "Уровень логов процесса, выводы и ротация.",
  Level: "Уровень",
  "Minimum severity written to configured outputs.":
    "Минимальная важность, записываемая в настроенные выводы.",
  Outputs: "Выводы",
  "Where log lines are written.": "Куда записываются строки логов.",
  "Log file path": "Путь к файлу лога",
  "Destination file when outputs include file.":
    "Файл назначения, когда в выводах указан file.",
  Format: "Формат",
  "text for human logs; json for structured logs.":
    "text — для человекочитаемых логов; json — для структурированных.",
  Rotation: "Ротация",
  "Size-based rotation when logging to a file.":
    "Ротация по размеру при записи логов в файл.",
  "Max file size (MB)": "Макс. размер файла (МБ)",
  "Rotate after the file reaches this size; 0 uses logger defaults.":
    "Ротировать после достижения файлом этого размера; 0 — значения логгера по умолчанию.",
  "Max files": "Макс. файлов",
  "How many rotated segments to retain; 0 uses logger defaults.":
    "Сколько ротированных сегментов хранить; 0 — значения логгера по умолчанию.",

  // Debug (раздел диагностики). Не «Отладка»: эта метка уже занята режимом сессии
  // (composer.modeDebug) и уровнем лога — три одинаковых подписи в одном UI неразличимы.
  Debug: "Диагностика",
  "Master switch for verbose diagnostics: debug-level logs, raw LLM capture, and per-session debug trace. --debug forces this on at startup.":
    "Главный переключатель подробной диагностики: логи уровня debug, сырой дамп LLM и посессионная отладочная трасса. Флаг --debug включает это на старте.",
  "Turn on the whole diagnostics layer (forces debug log level, LLM capture, and debug trace).":
    "Включить весь диагностический слой (форсирует уровень лога debug, дамп LLM и отладочную трассу).",
  "Capture LLM bodies": "Дамп тел LLM",
  "Log raw LLM HTTP request/response bodies at debug level. Defaults to following Enabled; unset means on when Enabled.":
    "Записывать сырые HTTP request/response тела LLM на уровне debug. По умолчанию следует за Enabled; пусто означает «включено», когда Enabled.",

  // Sessions
  Sessions: "Сессии",
  "Where persisted chat bundles are stored.":
    "Где хранятся сохранённые наборы чатов.",
  "Sessions directory": "Каталог сессий",
  "Override sessions root; empty resolves under FOXXYCODE_HOME.":
    "Замена корня сессий; пусто — разрешается внутри FOXXYCODE_HOME.",

  // Gateways / Telegram
  "Messenger gateways": "Шлюзы мессенджеров",
  "Telegram bot gateway (requires the gateway or gateway.telegram build tag).":
    "Шлюз Telegram-бота (требует сборки с тегом gateway или gateway.telegram).",
  Telegram: "Telegram",
  "Telegram bot adapter settings.": "Настройки адаптера Telegram-бота.",
  Enabled: "Включено",
  "Run the Telegram bot (requires the gateway or gateway.telegram build tag).":
    "Запускать Telegram-бота (требует сборки с тегом gateway или gateway.telegram).",
  "Bot token": "Токен бота",
  "BotFather token. Optional here — leave empty to read it from the TELEGRAM_BOT_TOKEN environment variable (e.g. via .env). Secret: when set it is stored in config.yaml and shown in full.":
    "Токен от BotFather. Здесь необязателен — оставьте пустым, чтобы читать из переменной окружения TELEGRAM_BOT_TOKEN (например, через .env). Секрет: если задан, хранится в config.yaml и показывается полностью.",
  "Rich messages": "Rich-сообщения",
  "Use Bot API 10.1 Rich Messages: the agent's native Markdown renders verbatim, tool activity streams as a Thinking placeholder, and executed tools show in a collapsible block. Falls back to legacy formatting if unsupported.":
    "Использовать Rich Messages из Bot API 10.1: родной Markdown агента отображается как есть, активность инструментов стримится как заглушка «Размышление», а выполненные инструменты показываются в сворачиваемом блоке. При отсутствии поддержки — откат к устаревшему форматированию.",
  Proxy: "Прокси",
  "Optional outbound proxy for Telegram API requests. Use http, https, socks5, or socks5h.":
    "Необязательный исходящий прокси для запросов к Telegram API. Используйте http, https, socks5 или socks5h.",
  Admins: "Администраторы",
  "Telegram user IDs with elevated rights; admins always pass access checks.":
    "ID пользователей Telegram с повышенными правами; администраторы всегда проходят проверки доступа.",
  "Default access": "Доступ по умолчанию",
  "Fallback access level for chats without an override: all, admins, or group:<name>.":
    "Уровень доступа по умолчанию для чатов без переопределения: all, admins или group:<name>.",
  "Default isolation": "Изоляция по умолчанию",
  "Fallback session isolation for group chats.":
    "Изоляция сессий по умолчанию для групповых чатов.",
  "User groups": "Группы пользователей",
  "Named sets of user IDs referenced by access as group:<name>.":
    "Именованные наборы ID пользователей, на которые ссылается доступ как group:<name>.",
  "Group name": "Имя группы",
  "Name referenced by access as group:<name>.":
    "Имя, на которое ссылается доступ как group:<name>.",
  "User IDs": "ID пользователей",
  "Telegram numeric user IDs that belong to this group.":
    "Числовые ID пользователей Telegram, входящих в эту группу.",
  "Per-chat overrides": "Переопределения для чатов",
  "Override isolation and access for specific chats.":
    "Переопределить изоляцию и доступ для конкретных чатов.",
  "Chat ID": "ID чата",
  "Telegram chat id; negative for groups and supergroups.":
    "ID чата Telegram; отрицательный для групп и супергрупп.",
  Isolation: "Изоляция",
  "Per-chat session isolation override.":
    "Переопределение изоляции сессий для чата.",
  Access: "Доступ",
  "Per-chat access override: all, admins, or group:<name>.":
    "Переопределение доступа для чата: all, admins или group:<name>.",

  // UI
  UI: "Интерфейс",
  "Embedded SPA preferences for desktop and HTTP UI.":
    "Настройки встроенного SPA для десктопа и HTTP-интерфейса.",
  "Serve the SPA": "Отдавать веб-интерфейс",
  "Serve the embedded web UI at GET /. Turn off to run foxxycode http as an API-only server; /v1/* and /foxxycode/* stay available.":
    "Отдавать встроенный веб-интерфейс на GET /. Выключите, чтобы запустить foxxycode http только как API-сервер; /v1/* и /foxxycode/* остаются доступны.",
  "UI language": "Язык интерфейса",
  "UI locale for the embedded SPA. Empty means auto-detect from the system or browser locale.":
    "Локаль интерфейса встроенного SPA. Пусто — автоопределение из системы или локали браузера.",
  "Sending messages": "Отправка сообщений",
  'How the main chat composer submits a message. "enter": Enter sends (Shift/Ctrl+Enter insert a newline). "ctrl_enter": Ctrl/Cmd+Enter sends (Enter inserts a newline). "off": disable keyboard send (Send button only).':
    "Как основное окно чата отправляет сообщение. «enter»: отправка по Enter (Shift/Ctrl+Enter — перенос строки). «ctrl_enter»: отправка по Ctrl/Cmd+Enter (Enter — перенос строки). «off»: отправка с клавиатуры отключена (только кнопкой «Отправить»).",
  "Status line": "Строка статуса",
  "Show a live status line next to the typing dots while the agent works: the current tool and its target, waiting for the model, and elapsed time. Turn off to show only the animated dots.":
    "Показывать рядом с анимированными точками строку статуса: текущий инструмент и над чем он работает, ожидание ответа модели и прошедшее время. Выключите, чтобы остались только точки.",
  "Animations and translucency": "Анимации и прозрачность",
  "Show the web UI's visual effects: the long-lived animations and the translucent frosted-glass panels (off, the panels turn opaque in their own colour). Written by the switch in Settings > Appearance and shared by every client. Unset means each client's default: off in the IntelliJ panel, which renders off-screen and copies every frame into the IDE (that slows the IDE down, especially without a GPU), on everywhere else.":
    "Показывать визуальные эффекты интерфейса: долгие анимации и полупрозрачные панели с размытием (без них панели становятся непрозрачными своего цвета). Значение пишет переключатель в Настройки → Оформление, оно общее для всех клиентов. Если ключ не задан, действует умолчание клиента: в панели IntelliJ эффекты выключены (она рисуется вне экрана и копирует каждый кадр в IDE, а это тормозит IDE, особенно без GPU), в остальных — включены.",

  // Browser tool
  "Working with screenshots": "Работа со скриншотами",
  "Screenshot handling mode": "Режим работы со скриншотами",
  "Choose which screenshots reach the model. Replacing older screenshots can reduce prompt cache reuse. A separate session runs one visual check per screenshot.":
    "Выберите, какие скриншоты увидит модель. Замена старых кадров описаниями может снизить эффективность кэша запросов. В отдельной сессии каждый кадр проверяется отдельно.",
  "Maximum screenshots per request": "Максимум скриншотов на запрос",
  "User image attachments also count. Zero disables the limit. Leave blank to send every screenshot the selected mode keeps.":
    "Изображения во вложениях тоже учитываются. Если указать 0 или оставить поле пустым, модель получит все скриншоты, которые сохраняет выбранный режим.",
  "Take screenshots at the model's discretion":
    "Делать скриншоты по усмотрению модели",
  "Capture when the model asks for a screenshot. Omit a capture on other browser actions.":
    "Кадр снимается по запросу модели. Остальные действия браузера выполняются без скриншота.",
  "Browser tool": "Инструмент браузера",
  Screenshots: "Скриншоты",
  "Capture a screenshot after each action and show it to the model. Enabled by default. Turn it off to drive the browser text-only: actions still report the URL and the page log, and the read-page and evaluate tools read the page as text.":
    "Снимать экран после каждого действия и показывать модели. По умолчанию включено. Выключите для текстового режима: действия по-прежнему сообщают URL и журнал страницы, а инструменты чтения страницы и evaluate читают её текстом.",
  "Interactive browser automation tool (requires the browser build tag; drives a local Chrome/Chromium via chromedp).":
    "Интерактивный инструмент автоматизации браузера (требует build-тег browser; управляет локальным Chrome/Chromium через chromedp).",
  "Turns on the interactive browser tools (navigate, click, fill, screenshot, ...) for eligible builds.":
    "Включает интерактивные инструменты браузера (navigate, click, fill, screenshot, ...) для поддерживаемых сборок.",
  Headless: "Без окна (headless)",
  "Run the browser without a visible window. Enabled by default; disable to watch the automated session.":
    "Запускать браузер без видимого окна. Включено по умолчанию; отключите, чтобы наблюдать за сессией.",
  "Browser executable": "Исполняемый файл браузера",
  "Optional path to a specific Chrome/Chromium binary. Empty lets chromedp auto-detect an installed browser.":
    "Необязательный путь к конкретному бинарю Chrome/Chromium. Пусто — chromedp сам найдёт установленный браузер.",
  "Action timeout (seconds)": "Таймаут действия (секунды)",
  "Per-action timeout for navigation, clicks, and other browser operations.":
    "Таймаут на каждое действие: навигацию, клики и прочие операции браузера.",

  // Version control
  "Version control": "Система контроля версий",
  "Version control integration. Git works out of the box; Subversion adds the SVN chip next to the git chip and the svn_* tools when a working copy is detected.":
    "Интеграция с системами контроля версий. Git работает из коробки; Subversion добавляет чип SVN рядом с чипом git и инструменты svn_*, когда обнаружена рабочая копия.",
  Subversion: "Subversion",
  "Subversion support for SVN working copies and branch folders.":
    "Поддержка Subversion для рабочих копий SVN и папок-веток.",
  "Turns Subversion support on. Enabled by default; turning it off hides the SVN chip and removes every svn_* tool from the model.":
    "Включает поддержку Subversion. Включено по умолчанию; при отключении чип SVN скрывается, а все инструменты svn_* перестают передаваться модели.",
  "SVN client path": "Путь к клиенту SVN",
  'Optional path to the svn client. Empty resolves "svn" on PATH; set it when the client is installed outside PATH.':
    "Необязательный путь к клиенту svn. Пусто — команда «svn» ищется в PATH; укажите путь, если клиент установлен вне PATH.",
  "Command timeout (seconds)": "Таймаут команды (секунды)",
  "Per-command timeout for svn invocations such as update, commit, and merge.":
    "Таймаут на каждую команду svn: update, commit, merge и остальные.",
  "List repository branches": "Список веток репозитория",
  "Allows listing trunk and branches/ for the SVN chip menu. This contacts the server; turn it off on slow links.":
    "Разрешает получать список trunk и branches/ для меню чипа SVN. Требует обращения к серверу; отключите на медленном канале.",

  // Hooks
  Hooks: "Хуки",
  "Operator commands run at lifecycle points of a session: before and after a tool call, when a prompt is submitted, when the agent stops, on session start and around compaction. Definitions are JSON files in the Claude Code shape; files found inside the workspace follow the trust policy.":
    "Ваши команды в точках жизненного цикла сессии: до и после вызова инструмента, при отправке промпта, при остановке агента, на старте сессии и вокруг сжатия контекста. Определения лежат в JSON-файлах формата Claude Code; файлы внутри рабочей папки подчиняются политике доверия.",
  "Load and run hooks at all (default true).":
    "Загружать и запускать хуки вообще (по умолчанию включено).",
  "Definition files": "Файлы определений",
  "Lowest priority first; every matching hook runs. ${FOXXYCODE_HOME} and ${CWD} expand. Files inside the workspace are project scope and follow the trust policy; only the hooks key of a Claude Code settings file is read.":
    "Сначала файлы с низшим приоритетом; выполняется каждый подходящий хук. ${FOXXYCODE_HOME} и ${CWD} раскрываются. Файлы внутри рабочей папки считаются проектными и подчиняются политике доверия; из файла настроек Claude Code читается только ключ hooks.",
  "Project hooks": "Проектные хуки",
  'Hook files found inside the workspace travel with the checkout. "ask": list them but run nothing until the file is approved for this workspace on the machine running foxxycode (foxxycode hooks trust there, or POST /foxxycode/hooks/trust). "allow": treat them like your own file. "deny": never read them.':
    "Файлы хуков внутри рабочей папки приходят вместе с checkout. «ask»: показывать их, но ничего не запускать, пока файл не одобрен для этой папки на машине, где работает foxxycode (foxxycode hooks trust там или POST /foxxycode/hooks/trust). «allow»: считать их своими. «deny»: никогда не читать.",
  "Hard limit for one hook process whose definition gives no timeout (default 60).":
    "Жёсткий лимит для процесса хука, у которого в определении нет своего таймаута (по умолчанию 60).",
  "Stop loop limit": "Лимит цикла Stop",
  "How many times per turn a Stop hook may send the agent back to work (default 5).":
    "Сколько раз за ход хук Stop может вернуть агента к работе (по умолчанию 5).",
  "Max output chars": "Максимум символов вывода",
  "Cap on the context, messages and reasons one hook may hand to the model or the user; longer values are truncated with a marker (default 10000).":
    "Предел для контекста, сообщений и причин, которые один хук передаёт модели или пользователю; более длинные значения обрезаются с пометкой (по умолчанию 10000).",

  // agent.wait_for_limit_reset
  "Wait for limit reset": "Ждать сброса лимита",
  "Wait for a hit usage limit to lift and re-issue the call instead of ending the turn with the provider's error; the turn and the client stream stay open meanwhile.":
    "Дождаться снятия упёртого лимита и повторить вызов, вместо того чтобы завершить ход ошибкой провайдера; ход и поток клиента всё это время остаются открытыми.",
  "Wait for limit reset max ms": "Максимум ожидания сброса, мс",
  "Longest pause the turn waits for in milliseconds (default four hours); a longer one ends the turn at once, 0 never waits.":
    "Самая долгая пауза, которую ход готов ждать, в миллисекундах (по умолчанию четыре часа); более длинная завершает ход сразу, 0 — не ждать никогда.",

  // providers[].usage_limits_panel
  "Usage limits panel": "Панель лимитов аккаунта",
  "Show this provider's account usage (the usage section and banner in the web UI, the footer line and /usage in the console) and read the provider's usage endpoint for it. Turn off to hide the panel and stop those reads for this row; only providers with a usage source (neuraldeep) are affected.":
    "Показывать лимиты аккаунта этого провайдера (раздел и баннер в веб-интерфейсе, строка футера и /usage в консоли) и обращаться ради них к его эндпоинту лимитов. Выключите, чтобы скрыть панель и прекратить эти запросы для данной строки; затрагивает только провайдеров, у которых есть источник лимитов (neuraldeep).",
  "Web search": "Веб-поиск",
  'Which search engines the websearch tool asks, in what order their results merge, and what it may spend asking them. Each engine reports its own outcome next to the results, so a backend that was turned away is named rather than counted as "nothing found".':
    "Какие поисковые движки опрашивает инструмент websearch, в каком порядке сливаются их результаты и сколько на это можно потратить. Каждый движок сообщает свой исход рядом с результатами, поэтому отказавший бэкенд назван по имени, а не посчитан за «ничего не найдено».",
  Engines: "Движки",
  'Search engines to ask, in merge order (default: brave, bing). "ddg" and "google" are not asked by default: from a server DuckDuckGo answers with an anti-bot page and Google renders its results in the browser. "searxng" needs the address below.':
    "Поисковые движки в порядке слияния результатов (по умолчанию: brave, bing). «ddg» и «google» по умолчанию не опрашиваются: с сервера DuckDuckGo отвечает антибот-страницей, а Google отрисовывает результаты в браузере. Для «searxng» нужен адрес ниже.",
  "Engine timeout (s)": "Таймаут движка (с)",
  "Seconds one engine may take before it is reported as unavailable (default 8).":
    "Сколько секунд отводится одному движку, прежде чем он будет отмечен как недоступный (по умолчанию 8).",
  "Total timeout (s)": "Общий таймаут (с)",
  "Seconds the whole search may take, however many engines it asks (default 20).":
    "Сколько секунд отводится всему поиску, сколько бы движков он ни опрашивал (по умолчанию 20).",
  "Max concurrent engines": "Движков одновременно",
  "How many engines are asked at once (default 4).":
    "Сколько движков опрашивается одновременно (по умолчанию 4).",
  "Snippet length": "Длина фрагмента",
  "Maximum characters of one result description (default 320).":
    "Максимальная длина описания одного результата в символах (по умолчанию 320).",
  "Cache TTL (s)": "Время жизни кэша (с)",
  "Seconds one engine answer is reused before the engine is asked again (default 300; negative turns caching off).":
    "Сколько секунд ответ движка переиспользуется, прежде чем движок опросят снова (по умолчанию 300; отрицательное значение выключает кэш).",
  "SearXNG URL": "Адрес SearXNG",
  "Base address of your own SearXNG instance, asked over its JSON API (enable the json format in its settings.yml). localhost and LAN addresses are allowed.":
    "Базовый адрес вашего экземпляра SearXNG, к которому обращаются по JSON API (включите формат json в его settings.yml). Адреса localhost и локальной сети разрешены.",
  "Brave Search API key": "Ключ Brave Search API",
  "With a subscription token the brave engine uses the official JSON API instead of reading the public result page. Leave empty to read BRAVE_API_KEY from the environment or ~/.foxxycode/.env.":
    "С токеном подписки движок brave использует официальный JSON API вместо чтения публичной страницы результатов. Оставьте пустым, чтобы взять BRAVE_API_KEY из окружения или из ~/.foxxycode/.env.",
  "HTTP requests": "HTTP-запросы",
  "Policy of the http_request tool, the agent's curl. Under ask and accept_edits a request asks unless its destination is allowed here or was approved in the session; bypass never asks.":
    "Политика инструмента http_request — curl-а агента. В режимах ask и accept_edits запрос спрашивает разрешения, если его назначение не разрешено здесь и не было одобрено в этой сессии; bypass не спрашивает никогда.",
  Allowlist: "Список разрешённых",
  'Destinations reached without asking: a host (api.github.com), *.example.com, an origin (http://localhost:8080) or an address prefix (https://api.example.com/v1/); "*" allows all. Covers uploads and an unchecked certificate; a proxy needs its own entry, and a saved response follows the write policy.':
    "Назначения, к которым обращаются без вопроса: хост (api.github.com), *.example.com, origin (http://localhost:8080) или префикс адреса (https://api.example.com/v1/); «*» разрешает всё. Запись покрывает и загрузку файлов, и непроверенный сертификат; для прокси нужна своя запись, а сохранение ответа в файл подчиняется политике записи.",
  "Proxy URL": "URL прокси",
  "Optional per-provider HTTP, HTTPS, SOCKS5 or SOCKS5h proxy URL. A URL overrides an inherited proxy; NO_PROXY and loopback still bypass it. Leave empty to follow the environment or operating system proxy. The Ignore system proxy switch connects directly. The URL editor protects proxy credentials.":
    "Необязательный URL прокси HTTP, HTTPS, SOCKS5 или SOCKS5h для провайдера. URL заменяет унаследованный прокси; NO_PROXY и локальные адреса обходят его. Пустое поле использует прокси окружения или системы. Переключатель игнорирования системного прокси подключает напрямую. Редактор URL защищает учётные данные.",
  "Optional HTTP, HTTPS, SOCKS5 or SOCKS5h proxy URL for Telegram. Leave empty to follow the environment or operating system proxy. The Ignore system proxy switch connects directly.":
    "Необязательный URL прокси HTTP, HTTPS, SOCKS5 или SOCKS5h для Telegram. Пустое поле использует прокси окружения или системы. Переключатель игнорирования системного прокси подключает напрямую.",
  "Provider id": "ID провайдера",
  "my-provider": "my-provider",
  "Prefix of this provider's model ids, as in provider/model-id. Letters, digits, hyphen and underscore, starting with a letter.":
    "Префикс идентификаторов моделей этого провайдера, как в provider/model-id. Латинские буквы, цифры, дефис и подчёркивание, первая буква.",
  "https://api.openai.com/v1": "https://api.openai.com/v1",
  "Optional override of the provider's default API base URL. For neuraldeep it picks the deployment (Russia or the international mirror); ignored by codex and devin, which use their official endpoints.":
    "Необязательное переопределение базового URL API провайдера. Для neuraldeep выбирает развёртывание (Россия или международное зеркало); для codex и devin игнорируется, у них официальные адреса.",
  "A literal key, a ${ENV} reference expanded when the file is loaded, or empty to read the environment variable the placeholder names at call time.":
    "Ключ напрямую, ссылка ${ENV}, которая разворачивается при загрузке файла, или пусто, чтобы в момент вызова читать переменную окружения из подсказки в поле.",
  "pass show foxxycode/api-key": "pass show foxxycode/api-key",
  "Optional credential helper, run through the host shell when the API key is empty; its trimmed stdout is the key, like git or docker credential helpers. On failure the environment variable is read instead.":
    "Необязательная команда получения ключа, запускается через шелл хоста, когда API-ключ пуст; её вывод без краевых пробелов становится ключом, как у git или docker credential helpers. При ошибке читается переменная окружения.",
  "Optional proxy for this provider only: http:// or https:// for an HTTP proxy, socks5:// or socks5h:// for SOCKS5 (with SOCKS the proxy resolves host names). A URL here replaces the system proxy for this provider. Left empty, the provider follows the system proxy (HTTPS_PROXY, HTTP_PROXY, NO_PROXY).":
    "Необязательный прокси только для этого провайдера. Для HTTP-прокси подходят http:// и https://, для SOCKS5 подходят socks5:// и socks5h://, в обоих случаях имена хостов разрешает сам прокси. Указанный URL заменяет системный прокси для этого провайдера. Пока поле пустое, провайдер ходит через системный прокси (HTTPS_PROXY, HTTP_PROXY, NO_PROXY).",
  "Show the account usage of this NeuralDeep, Codex or Devin provider here, in the console footer and in /usage, reading its usage endpoint for it. Off hides the panel and stops those reads for this row.":
    "Показывать расход лимитов аккаунта этого провайдера NeuralDeep, Codex или Devin здесь, в футере консоли и в /usage, читая для этого его эндпоинт лимитов. Выключено скрывает панель и прекращает эти запросы для данной строки.",
  "medium when offered, else the first level":
    "medium, если он есть, иначе первый уровень",
  "How long a streamed LLM response may send nothing after its first bytes before it is cut as stalled, the delivered text kept (an explicit 0 disables the guard).":
    "Как долго потоковый ответ LLM может ничего не присылать после первых байтов, прежде чем поток будет обрезан как зависший с сохранением уже полученного текста (явный 0 отключает защиту).",
  "Stop a response that degenerates into repeating itself, and block a tool called over and over with identical arguments.":
    "Останавливает ответ, вырождающийся в повторение самого себя, и блокирует инструмент, вызываемый раз за разом с одинаковыми аргументами.",
  'Controls when the agent asks for user approval before running tools. "ask": approve commands and writes. "accept_edits": auto-approve writes, approve commands. "bypass": skip all prompts. A session may switch its own mode until the process restarts (/permissions, the composer chip, the permission dialog); the switch is never saved here.':
    "Определяет, когда агент запрашивает одобрение перед запуском инструментов. «ask» — подтверждать команды и запись файлов. «accept_edits» — автоматически принимать правки, подтверждать команды. «bypass» — не спрашивать вовсе. Сессия может сменить свой режим до перезапуска процесса (/permissions, чип в композере, диалог разрешений), сюда эта смена не записывается.",
  "Maximum lines each tool result or error may return into the LLM context. Enabled limits also apply a 64 KiB per-call byte safety ceiling. 0 disables both limits; unset uses the built-in default.":
    "Максимум строк, которые результат или ошибка инструмента может вернуть в контекст LLM. Включённые лимиты также накладывают страховочный потолок 64 КиБ на вызов. 0 отключает оба лимита; не задано — встроенное значение по умолчанию.",
  "Max lines for a read file page or directory listing (default 1000).":
    "Максимум строк страницы чтения файла или листинга каталога (по умолчанию 1000).",
  "Max path:line:content records from grep (default 200).":
    "Максимум записей path:line:content от grep (по умолчанию 200).",
  "Max lines of a directory tree (default 400).":
    "Максимум строк дерева каталогов (по умолчанию 400).",
  "Max stdout+stderr lines of a shell command (default 500).":
    "Максимум строк stdout+stderr команды шелла (по умолчанию 500).",
  "Max stdout+stderr lines of a remote SSH command (default 500).":
    "Максимум строк stdout+stderr удалённой SSH-команды (по умолчанию 500).",
  "Max lines of fetched page markdown (default 800).":
    "Максимум строк markdown загруженной страницы (по умолчанию 800).",
  "Max lines of search results (default 200).":
    "Максимум строк результатов поиска (по умолчанию 200).",
  "Applies to any unlisted tool, including MCP (default 1000; 0 = unlimited).":
    "Применяется к любому не перечисленному инструменту, включая MCP (по умолчанию 1000; 0 = без лимита).",
  "127.0.0.1": "127.0.0.1",
  "The bind host": "Адрес привязки",
  "Read from BRAVE_API_KEY": "Берётся из BRAVE_API_KEY",
  "http://localhost:8888": "http://localhost:8888",
  "Your own commands run at lifecycle points of a session: before and after a tool call, when a prompt is submitted, when the agent stops, on session start and around compaction. Definitions are JSON files in the Claude Code shape; files found inside the workspace follow the trust policy.":
    "Ваши команды в точках жизненного цикла сессии: до и после вызова инструмента, при отправке промпта, при остановке агента, на старте сессии и вокруг сжатия контекста. Определения лежат в JSON-файлах формата Claude Code; файлы внутри рабочей папки подчиняются политике доверия.",
  "Search paths for skills. Defaults: ~/.agents/skills (global, shared with npx skills / npx skillsbd), ${FOXXYCODE_HOME}/skills (foxxycode-specific), ${CWD}/.foxxycode/skills (project-local). ${FOXXYCODE_HOME} and ${CWD} expand at runtime.":
    "Пути поиска скилов. По умолчанию: ~/.agents/skills (глобальные, совместно с npx skills / npx skillsbd), ${FOXXYCODE_HOME}/skills (специфичные для foxxycode), ${CWD}/.foxxycode/skills (проектные). ${FOXXYCODE_HOME} и ${CWD} разворачиваются во время выполнения.",
  "Let the agent load a matching skill's full instructions on its own (model-driven load_skill tool), instead of only when you type /name. Defaults to on.":
    "Разрешить агенту самостоятельно загружать полные инструкции подходящего скила (инструмент load_skill, управляемый моделью), а не только по команде /скил. По умолчанию включено.",
  "Runs the memory subagent on every user turn (binaries built with the memory tag).":
    "Запускает субагента памяти на каждом ходе пользователя (сборки с тегом memory).",
  "Model the memory subagent runs on; empty uses the session's model.":
    "Модель, на которой работает субагент памяти; пусто - модель сессии.",
  "Tried in order when the model before them fails before answering; the session's own model is the last resort.":
    "Пробуются по порядку, когда предыдущая модель отказала до ответа; модель сессии остаётся последним вариантом.",
  "${FOXXYCODE_HOME}/memory": "${FOXXYCODE_HOME}/memory",
  "Hard limit of one memory run, capped by the background task pool's maximum (default 300).":
    "Жёсткий предел одного прогона памяти, не больше максимума пула фоновых задач (по умолчанию 300).",
  "Bounds the memory subagent's rounds together with persist max turns; the cap is the larger of the two.":
    "Ограничивает раунды субагента памяти вместе с максимумом раундов сохранения; действует большее из двух.",
  "Bounds the memory subagent's rounds together with recall max turns; the cap is the larger of the two.":
    "Ограничивает раунды субагента памяти вместе с максимумом раундов выборки; действует большее из двух.",
  "Save what I decide about this project's architecture":
    "Сохраняй решения по архитектуре этого проекта",
  "Master switch for compaction (manual command and automatic trigger). Defaults to true.":
    "Главный выключатель сжатия (ручная команда и автоматический триггер). По умолчанию включено.",
  "Auto threshold (%)": "Порог авто-сжатия (%)",
  "Auto-compact when the estimated context reaches this percent of the model's context window (1..100, default 80): its max_context_tokens, else the window its provider reports, else 128000.":
    "Авто-сжатие, когда оценка контекста достигает этой доли от окна контекста модели (1..100, по умолчанию 80): её max_context_tokens, иначе окно, которое сообщает провайдер, иначе 128000.",
  "How many most recent user turns stay verbatim after compaction (default 2; 0 summarizes everything). With no more turns than that, automatic compaction still folds the older ones and keeps the prompt being answered.":
    "Сколько последних ходов пользователя остаются дословными после сжатия (по умолчанию 2; 0 — суммируется всё). Если ходов не больше, автоматическое сжатие всё равно сворачивает более ранние, а запрос, на который идёт ответ, оставляет дословным.",
  "Summarizer model": "Модель суммаризации",
  "Optional models[].model for the summarization call; empty uses the session model.":
    "Необязательный models[].model для вызова суммаризации; пусто — модель сессии.",
  "Collapse superseded read/grep results to placeholders when building the LLM request; the persisted transcript is untouched. Only marked (keep_result / keep:true) or most-recent results survive.":
    "Свёртывает устаревшие результаты read/grep в плейсхолдеры при сборке запроса LLM; сохранённый транскрипт не меняется. Выживают только помеченные (keep_result / keep:true) или самые свежие результаты.",
  "Master switch for read/grep result eviction. Defaults to true.":
    "Главный выключатель вытеснения результатов read/grep. По умолчанию включено.",
  "How many most recent evictable results stay intact as a working window (default 2 — enough to hold a read and a grep at once; 0 keeps none).":
    "Сколько самых свежих вытесняемых результатов остаются целыми как рабочее окно (по умолчанию 2 — достаточно для одновременных read и grep; 0 — не сохранять ничего).",
  "Maximum concurrent scheduled agent runs.":
    "Максимум одновременных запусков агента по расписанию.",
  "Job timeout": "Таймаут задания",
  "Per-job wall-clock limit, e.g. 30m or 1h30m.":
    "Предельное время выполнения задания, например 30m или 1h30m.",
  "Retain sessions": "Хранить сессий",
  "How many completed scheduler session folders to keep per job id.":
    "Сколько папок завершённых сессий планировщика хранить на каждый идентификатор задания.",
  "Prompt templates": "Шаблоны промптов",
  "Built-in prompts": "Встроенные промпты",
  'Filenames relative to session CWD to read as instructions. Defaults to ["AGENTS.md"].':
    'Имена файлов относительно рабочего каталога сессии, читаемые как инструкции. По умолчанию ["AGENTS.md"].',
  "Component levels": "Уровни компонентов",
  "Raise or lower one subsystem on its own. A parent name covers what is nested under it (gateway reaches gateway.telegram), and the longest match wins.":
    "Повышает или понижает уровень одной подсистемы отдельно от остальных. Родительское имя покрывает вложенные (gateway действует и на gateway.telegram), побеждает самое длинное совпадение.",
  "${FOXXYCODE_HOME}/logs/foxxycode.log":
    "${FOXXYCODE_HOME}/logs/foxxycode.log",
  "${FOXXYCODE_HOME}/sessions": "${FOXXYCODE_HOME}/sessions",
  "Optional proxy for the Bot API requests: http:// or https:// for an HTTP proxy, socks5:// or socks5h:// for SOCKS5 (with SOCKS the proxy resolves host names). A URL here replaces the system proxy for the bot. Left empty, the bot follows the system proxy (HTTPS_PROXY, HTTP_PROXY, NO_PROXY).":
    "Необязательный прокси для запросов к Bot API. Для HTTP-прокси подходят http:// и https://, для SOCKS5 подходят socks5:// и socks5h://, в обоих случаях имена хостов разрешает сам прокси. Указанный URL заменяет системный прокси для бота. Пока поле пустое, бот ходит через системный прокси (HTTPS_PROXY, HTTP_PROXY, NO_PROXY).",

  "Telegram and Pachca bots (require the gateway build tag, or gateway.telegram / gateway.pachca for one of them).":
    "Боты Telegram и Пачки (нужен тег gateway или gateway.telegram / gateway.pachca для одного из них).",
  Pachca: "Пачка",
  "Pachca integration bot settings.": "Настройки бота интеграции Пачки.",
  "Pachca user IDs with elevated rights; admins always pass access checks.":
    "Идентификаторы пользователей Пачки с расширенными правами; администраторы всегда проходят проверку доступа.",
  "Pachca chat id: a conversation, a channel, a direct chat or a thread's own chat.":
    "Идентификатор чата Пачки: беседы, канала, личного чата или собственного чата треда.",
  "Run the Pachca bot (requires the gateway or gateway.pachca build tag).":
    "Запускать бота Пачки (нужен сборочный тег gateway или gateway.pachca).",
  "Poll interval, seconds": "Интервал опроса, секунды",
  "How often the bot reads its events history, 1 to 60 seconds (default 2).":
    "Как часто бот читает журнал событий, от 1 до 60 секунд (по умолчанию 2).",
  "Optional proxy for the Pachca API requests: http:// or https:// for an HTTP proxy, socks5:// or socks5h:// for SOCKS5. A URL here replaces the system proxy for the bot. Left empty, the bot follows the system proxy (HTTPS_PROXY, HTTP_PROXY, NO_PROXY); none connects directly.":
    "Необязательный прокси для запросов к API Пачки. Для HTTP-прокси подходят http:// и https://, для SOCKS5 подходят socks5:// и socks5h://. Указанный URL заменяет системный прокси для бота. Пока поле пустое, бот ходит через системный прокси (HTTPS_PROXY, HTTP_PROXY, NO_PROXY); none отключает его.",
  "The access token of a Pachca integration bot. Optional here: leave empty to read it from the PACHCA_BOT_TOKEN environment variable (e.g. via .env). Secret: when set it is stored in config.yaml and shown in full.":
    "Токен доступа бота интеграции Пачки. Необязателен: если оставить пустым, токен берётся из переменной окружения PACHCA_BOT_TOKEN (например, через .env). Секрет: если задан, хранится в config.yaml и показывается целиком.",
  "Pachca user IDs that belong to this group.":
    "Идентификаторы пользователей Пачки, входящие в эту группу.",
  "Mini App": "Mini App",
  "Open this web UI as the bot's Telegram Mini App: the menu button and /app open it on the chat's own conversation. Telegram opens Mini Apps over https only: publish the web UI behind a TLS proxy and keep sign-in on.":
    "Открыть этот веб-интерфейс как Mini App бота в Telegram: кнопка меню и /app открывают его на текущем разговоре. Telegram открывает Mini App только по https: опубликуйте веб-интерфейс через TLS-прокси и оставьте вход включённым.",
  "Menu button": "Кнопка меню",
  "Make the bot's menu button open the web UI. Turned off, with the address emptied or while the web UI asks for no sign-in, the bot puts back the button it replaced, as long as that button still opens the address the bot set.":
    "Открывать веб-интерфейс кнопкой меню бота. Если выключить её, очистить адрес или оставить веб-интерфейс без входа, бот вернёт прежнюю кнопку, если она всё ещё открывает назначенный им адрес.",
  "Web UI address": "Адрес веб-интерфейса",
  "The public https address the web UI is served at, for example https://foxxycode.example.com/. No fragment. Empty: the bot offers no Mini App and leaves a menu button set in @BotFather alone.":
    "Публичный https-адрес веб-интерфейса, например https://foxxycode.example.com/. Без фрагмента. Пусто: бот не предлагает Mini App и не меняет кнопку, заданную в @BotFather.",
  "Session supervisor": "Цель сессии",
  "Checks goals with a second model and watches for stalled or looping turns.":
    "Проверяет цели второй моделью и следит за зависшими или зацикленными ходами.",
  "Check every turn": "Проверять каждый ход",
  "Check ordinary turns against the latest request even when no /goal is set. A session goal is checked regardless of this switch.":
    "Сверять обычные ходы с последним запросом и без /goal. Цель сессии проверяется независимо от этого переключателя.",
  "Loop repeat": "Повтор операций",
  "How many times a repeating cycle of identical tool operations may come round. 0 disables loop detection.":
    "Сколько раз может повториться цикл одинаковых операций инструментов. 0 отключает поиск циклов.",
  "Max continuations": "Максимум продолжений",
  "Automatic follow-up turns one goal may use before it stops as limited.":
    "Сколько автоматических ходов может занять одна цель, после них идёт завершающий ход и остановка.",
  "Max nudges": "Максимум восстановлений",
  "Recovery turns after a stall, a tool loop or a failed turn.":
    "Ходы восстановления после зависания, зацикливания инструментов или сбойного хода.",
  "Supervisor model": "Модель надзора",
  "Configured model that checks the work. Empty uses the session model, which then grades its own work; a model of another family is the better judge.":
    "Настроенная модель, которая проверяет работу. Пустое поле берёт модель сессии, и тогда она оценивает саму себя; модель другого семейства судит лучше.",
  "Stall seconds": "Простой, с",
  "Silence before goal recovery. Permission prompts and foreground tools pause the timer. Background work that can wake the session gives at most one extra interval. 0 disables stall detection.":
    "Время без активности до восстановления цели. Запросы разрешения и инструменты текущего хода приостанавливают таймер. Фоновая работа, которая может пробудить сессию, даёт не больше одного дополнительного интервала. 0 отключает контроль простоя.",
  "Token budget": "Бюджет токенов",
  "Uncached input plus output tokens one goal may spend. 0 means no cap.":
    "Некэшированные входные и выходные токены на одну цель. 0 снимает ограничение.",
  "Verify before closing": "Подтверждать перед закрытием",
  "Before a goal is closed, a read-only subagent opens the workspace and confirms every requirement the check found met.":
    "Прежде чем закрыть цель, субагент с инструментами только на чтение открывает рабочую папку и подтверждает каждое требование, которое проверка сочла выполненным.",
  "Command safety (decisions)": "Безопасность команд (decisions)",
  "Ask the NeuralDeep decisions API whether a shell command is safe before the permission gate decides: a safe command runs without a prompt, an unsafe one is asked about in every mode, bypass included, and rejected where nobody can answer.":
    "До проверки разрешения спрашивать у API decisions NeuralDeep, безопасна ли shell-команда. Безопасная выполняется без запроса; для небезопасной запрашивается подтверждение даже в режиме bypass. Если ответить некому, команда отклоняется.",
  "Check run_command and ssh_run_command calls you did not allow explicitly before the permission gate decides: a safe command runs without a prompt, an unsafe one is asked about in every mode, bypass included, and rejected where nobody can answer. The allowlist, a session grant of exactly that command, a hook's allow and commands you approved in a prompt are not checked.":
    "Проверять вызовы run_command и ssh_run_command, которые вы не разрешили явно, до проверки разрешения. Безопасная команда выполняется без запроса; для небезопасной запрашивается подтверждение даже в режиме bypass. Если ответить некому, команда отклоняется. Команды из списка разрешённых, с разрешением на эту конкретную команду в сессии, с allow от хука или одобренные вами в запросе не проверяются.",
  "Decisions model": "Модель decisions",
  "frida-decisions: encoder pass, up to 512 tokens of command text, ~20 ms per request. clef-flash: up to 8192 tokens, ~150 ms.":
    "frida-decisions: проход энкодера, до 512 токенов текста команды, около 20 мс на запрос. clef-flash: до 8192 токенов, около 150 мс.",
  "Unsafe threshold": "Порог небезопасности",
  "The probability of the unsafe option at or above which a command counts as unsafe. 0 uses the default (0.5); lower is stricter, higher lets borderline commands through.":
    "Вероятность варианта unsafe, начиная с которой команда считается небезопасной. 0 использует значение по умолчанию (0,5); меньший порог строже, больший пропускает пограничные команды.",
  "Allow disabling reasoning": "Разрешить отключение рассуждения",
  "Expose Off in the reasoning selector for this model. Enable it only when this provider/model deployment honours FoxxyCode's provider-specific request that disables reasoning; FoxxyCode cannot verify that capability automatically.":
    "Показывает Off в селекторе рассуждения этой модели. Включайте только если это развёртывание провайдера и модели выполняет запрос FoxxyCode на отключение рассуждения; FoxxyCode не может проверить это автоматически.",

  "Process log level, per-component overrides, outputs, and rotation.":
    "Уровень журнала процесса, переопределения для компонентов, выводы и ротация.",
  Component: "Компонент",
  "Dotted name, for example gateway.telegram.":
    "Имя через точку, например gateway.telegram.",
  "Severity for this component; empty inherits the parent level.":
    "Уровень для этого компонента; пусто - наследуется от родителя.",

  "Context compaction": "Сжатие контекста",
  "Summarize older conversation history so long sessions keep fitting the model context window.":
    "Суммаризировать старую историю диалога, чтобы длинные сессии помещались в окно контекста модели.",
  "Compact on its own: fold older turns at the threshold, or the earlier steps of a long turn when there is no earlier turn, and compact and ask again once when the provider refuses a request as larger than its context window. Off keeps manual compaction available. Defaults to true.":
    "Сжимать самостоятельно: сворачивать старые ходы на пороге, а если их нет, более ранние шаги длинного хода, и один раз сжать и повторить запрос, который провайдер отклонил как слишком большой для окна контекста. При выключении ручное сжатие остаётся доступным. По умолчанию включено.",
  "Tool result eviction": "Вытеснение результатов инструментов",
  "Collapse superseded tool results (read pages, grep dumps, and the listings of glob, print_tree, websearch and webfetch) to placeholders when building the LLM request; the persisted transcript is untouched. Read and grep results survive when marked (keep_result / keep:true) or among the most recent; listings survive within the latest three steps.":
    "Сворачивать устаревшие результаты инструментов (страницы read, выдачи grep и списки glob, print_tree, websearch и webfetch) в плейсхолдеры при сборке запроса LLM; сохранённый транскрипт не меняется. Результаты read и grep сохраняются, если помечены (keep_result / keep:true) или входят в число самых свежих; списки сохраняются в трёх последних шагах.",
  "Master switch for tool result eviction. Defaults to true.":
    "Главный выключатель вытеснения результатов инструментов. По умолчанию включено.",
  "How many most recent read and grep results stay intact as a working window (default 2 - enough to hold a read and a grep at once; 0 keeps none).":
    "Сколько самых свежих результатов read и grep остаются целыми как рабочее окно (по умолчанию 2 - достаточно для одновременных read и grep; 0 - не сохранять ничего).",
  "Evict only once the estimated context reaches this percent of the model's context window (default 50; 0 evicts from the first result). Below it the history is sent untouched so the provider's prompt cache holds. Read and grep results of a model without max_context_tokens are evicted from the first result.":
    "Вытеснять, только когда оценка контекста достигла этого процента окна контекста модели (по умолчанию 50; 0 - с первого результата). Ниже порога история отправляется без изменений, и кэш промптов провайдера сохраняется. Результаты read и grep модели без max_context_tokens вытесняются с первого результата.",
  "Threshold (%)": "Порог (%)",
  "Compact when the estimated context reaches this percent of the model's context window (1..100, default 80): its max_context_tokens, else the window its provider reports, else 128000.":
    "Сжимать, когда оценка контекста достигает этого процента окна контекста модели (1..100, по умолчанию 80): её max_context_tokens, иначе окно, которое сообщает провайдер, иначе 128000.",
  Metrics: "Метрики",
  "Prometheus exporter on a port of its own. It takes effect only in a binary built with the metrics tag.":
    "Экспортёр Prometheus на отдельном порту. Работает только в сборке с тегом metrics.",
  "Serve /metrics from this process.": "Отдавать /metrics из этого процесса.",
  "Listen host": "Адрес прослушивания",
  "Address to bind. Empty falls back to 127.0.0.1, which only this machine can reach.":
    "Адрес для привязки. Пусто - 127.0.0.1, он доступен только с этой машины.",
  "Listen port": "Порт прослушивания",
  "Port to bind. 0 falls back to 12347.": "Порт для привязки. 0 - порт 12347.",
  Token: "Токен",
  "Bearer credential a scrape must present. Write-only: leave it empty to keep the one set. With none set the exporter asks for no credential.":
    "Bearer-токен, который нужно предъявить при сборе метрик. Только для записи: оставьте пустым, чтобы сохранить заданный токен. Без токена экспортёр не требует учётных данных.",
  Toolset: "Набор инструментов",
  "The toolset a session on this model is offered its tools by, unless the session picks another. Empty offers every tool the mode would. Spares a small-context local model the schemas of tools it never calls.":
    "Набор, из которого сессия на этой модели получает инструменты, если сама не выбрала другой. Пусто - все инструменты, которые даёт режим. Избавляет локальную модель с небольшим контекстом от схем инструментов, которые она не вызывает.",
  "Max chain sessions": "Сессий в цепочке",
  "Sessions one goal chain (/goal --then-file) may open one after another. 0 turns goal chains off.":
    "Сколько сессий одна цепочка целей (/goal --then-file) может открыть одну за другой. 0 отключает цепочки.",
  Canvas: "Холст",
  "The canvas of the web UI: a .canvas file of the workspace shown in the Files window as a board of live frames, each a page of the workspace running in a sandbox.":
    "В окне файлов холст из файла .canvas отображается как доска с активными фреймами. В каждом фрейме открывается страница проекта в песочнице.",
  "Allow common CDNs": "Разрешить общие CDN",
  "Let a frame load libraries, styles and fonts from jsDelivr, unpkg, cdnjs, the Tailwind CDN and Google Fonts (default true).":
    "Разрешить фрейму загружать библиотеки, стили и шрифты из jsDelivr, unpkg, cdnjs, Tailwind CDN и Google Fonts (по умолчанию включено).",
  "Allowed sources": "Разрешённые источники",
  "Further hosts a frame may load from and connect to: https://host or https://*.host. A page on the canvas can send what it reads to any of them.":
    "Дополнительные хосты, с которыми фрейм может загружать данные и соединяться: https://host или https://*.host. Страница на холсте может отправлять прочитанные данные на любой из них.",
  "Offer the canvas_show and canvas_inspect tools and show the canvas (default true).":
    "Предлагать инструменты canvas_show и canvas_inspect и показывать холст (по умолчанию включено).",
  Toolsets: "Наборы инструментов",
  "Named presets of the tools a session is offered. A model names one as its own; a session picks one with /toolset.":
    "Именованные пресеты инструментов, доступных сессии. Модель выбирает пресет в своих настройках, сессия - командой /toolset.",
  "Disallowed tools": "Запрещённые инструменты",
  "Tools removed from this toolset, applied after the allowed tools, with the same names and patterns. A call to a removed tool is refused.":
    "Инструменты, которые убираются из набора после разрешённых; имена и шаблоны те же. Вызов убранного инструмента отклоняется.",
  Name: "Имя",
  "What models and the /toolset command call it: letters, digits, '.', '_' and '-'. default is reserved: it means every tool the mode offers.":
    "Как набор называют модели и команда /toolset: латинские буквы, цифры, '.', '_' и '-'. Имя default зарезервировано: оно значит все инструменты режима.",
  "Allowed tools": "Разрешённые инструменты",
  "Tools offered with this toolset: tool names, * or a prefix* (context7__* is every tool of that MCP server). Empty offers every tool the mode would. It only narrows, and a call to an unlisted tool is refused.":
    "Инструменты этого набора: имена, * или префикс* (context7__* - все инструменты этого MCP-сервера). Пусто - все инструменты, которые даёт режим. Список только сужает набор, а вызов инструмента не из списка отклоняется.",
};

/**
 * Human-readable Russian labels for enum tokens. The token itself remains the
 * value written to config; only the dropdown label changes. Tokens are globally
 * unique across the schema, so a flat token→label map is unambiguous.
 */
export const schemaEnumLabelRu: Record<string, string> = {
  steer: "Уточнить текущую задачу",
  after_turn: "После ответа",

  keep: "Сохранять скриншоты в контексте",
  latest: "Удалять промежуточные скриншоты",
  replace_old: "Заменять старые скриншоты описаниями",
  separate_session: "Обрабатывать скриншоты в отдельной сессии",

  // provider.type
  openai: "OpenAI",
  anthropic: "Anthropic",
  neuraldeep: "NeuralDeep",
  codex: "Codex",
  devin: "Devin",
  // tools.permission_mode / mcp.project_trust / subagents.project_trust
  ask: "Спрашивать",
  allow: "Разрешать",
  deny: "Запрещать",
  accept_edits: "Авто-подтверждение правок",
  bypass: "Без запросов",
  // isolation
  individual: "Индивидуальная",
  shared: "Общая",
  admin: "Администратор",
  // logger.level
  debug: "Отладка",
  info: "Инфо",
  warn: "Предупреждение",
  error: "Ошибка",
  warning: "Предупреждение (warning)",
  // logger.outputs
  stdout: "stdout",
  stderr: "stderr",
  file: "Файл",
  // logger.format
  text: "Текст",
  json: "JSON",
  // ui.locale
  "": "Авто",
  en: "English",
  ru: "Русский",
  // ui.send_mode
  enter: "Enter",
  ctrl_enter: "Ctrl+Enter",
  off: "Отключено",
  // autocomplete.trigger
  auto: "Авто",
  manual: "Вручную",
  // autocomplete.mode
  chat: "Чат",
  fim: "FIM",
  // agent.loop_stuck_action
  quarantine: "Карантин вызовов",
  stop: "Остановить ход",
  foxxycode: "foxxycode",
  brave: "Brave",
  bing: "Bing",
  ddg: "DuckDuckGo",
  google: "Google",
  searxng: "SearXNG",
  "frida-decisions": "frida-decisions",
  "clef-flash": "clef-flash",
};
