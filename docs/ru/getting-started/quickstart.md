# Быстрый старт

Эта страница ведёт от чистой машины до первого ответа: установите бинарник, подключите одну модель, проверьте файл, затем поговорите с агентом из терминала, браузера и панели редактора. Все остальные страницы предполагают, что эти шаги уже сделаны. Понадобятся пять минут и один ключ API.

## 1. Установка

Скачайте архив для своей платформы из [GitHub Releases](https://github.com/hijera/foxxy-agent/releases) (`foxxycode_X.Y.Z_linux_amd64.tar.gz`, `..._darwin_arm64.tar.gz`, `..._windows_amd64.zip` и другие), распакуйте его и поместите `foxxycode` в `PATH` (`~/.local/bin` в Unix, `%LOCALAPPDATA%\Programs\foxxycode` в Windows). [Руководство по установке](install.md) описывает пакеты Linux, Homebrew и ручное размещение. Проверьте бинарник из нового терминала.

```bash
foxxycode -v
```

Работаете внутри редактора? Плагин IntelliJ и расширение VS Code содержат бинарник и не требуют ничего из этого - см. шаг 6.

В Debian, Ubuntu, Fedora и родственных системах можно вместо этого использовать `.deb` или `.rpm`, а контейнер запускает тот же бинарник как `foxxycode serve` ([Docker](docker.md)). Если команда не найдена, см. [Устранение неполадок](troubleshooting.md#бинарник-не-находится-после-установки).

## 2. Подключение модели

Всё, что нужно знать FoxxyCode, находится в `~/.foxxycode/config.yaml` (`%USERPROFILE%\.foxxycode\config.yaml` в Windows). Создайте его с тремя блоками, минимальными для OpenAI-совместимого провайдера ([config.example.yaml](../../../config.example.yaml) в репозитории объясняет каждый раздел в комментариях).

```yaml
providers:
  - name: openai
    type: openai
    api_key: "${OPENAI_API_KEY}"

models:
  - model: "openai/gpt-5.6-terra"
    max_tokens: 8192
    reasoning_default: medium

agent:
  model: "openai/gpt-5.6-terra"
```

Блоки связаны тремя правилами. `name` провайдера становится префиксом id каждой модели, поэтому `models[].model` имеет вид `<provider name>/<model id as the API knows it>`. `agent.model` должен быть одной из записей `models`. А `api_key` - либо сам секрет, либо ссылка `${VAR}`, раскрываемая при загрузке файла, либо пустое значение, и тогда при вызове читается `OPENAI_API_KEY` (имя провайдера в верхнем регистре плюс `_API_KEY`).

Поместите ключ там, где его найдёт ссылка: в оболочке или в `~/.foxxycode/.env`, который читается до разбора файла и никогда не перекрывает уже заданную оболочкой переменную.

```bash
export OPENAI_API_KEY="sk-..."
# or, once and for all:
echo 'OPENAI_API_KEY=sk-...' >> ~/.foxxycode/.env
```

Любой OpenAI-совместимый сервер работает с `type: openai` и `api_base`, включающим `/v1`; локальному Ollama или llama.cpp настоящий ключ не нужен.

```yaml
providers:
  - name: local
    type: openai
    api_base: "http://localhost:11434/v1"
    api_key: "~"
```

Anthropic, NeuralDeep (`foxxycode providers login neuraldeep` вместо ключа) и Codex (ChatGPT OAuth) описаны в [Конфигурации](configuration.md); аккаунт Devin входит через `foxxycode providers login devin` ([Devin](../features/devin.md)).

## 3. Проверка файла

Два флага сообщают, правилен ли файл, до запуска чего-либо, и каждая команда, загружающая файл, принимает их.

```bash
foxxycode -t          # the file against the schema and the loader's rules
foxxycode --dry-run   # the same, then the world it points at
```

`-t` печатает `<path>: valid` или каждую проблему как `file:line:column: what is wrong` со строкой `fix:` под ней и возвращает 1 при ошибках. `--dry-run` затем запрашивает у каждого провайдера список моделей, что одним запросом проверяет адрес и учётные данные, и сверяет с ним каждую запись `models[]`; правильная настройка отвечает одной строкой `dry run: 0 errors, 0 warnings, N ok`. Подробности: [Проверка файла](configuration.md#проверка-файла-из-командной-строки) и [Пробный запуск](configuration.md#пробный-запуск---проверка-того-на-что-указывает-файл).

## 4. Консоль

В каталоге проекта выполните команду без аргументов.

```bash
cd ~/src/my-project
foxxycode
```

Откроется интерактивная консоль: введите запрос, нажмите Enter и наблюдайте потоковое появление блоков инструментов, блока рассуждения и ответа. В режиме разрешений по умолчанию агент спрашивает перед выполнением команды или записью файла. Escape прерывает ход, `/quit` (или Ctrl-C дважды) выходит, а `foxxycode -c` повторно открывает последнюю сессию этой папки.

Тот же агент работает без терминала, для скрипта или задания cron.

```bash
foxxycode -p "Explain in three sentences how tasks are saved in this repository"
foxxycode --mode ask -p "Which files read config.yaml?"
git diff | foxxycode --mode ask -p "Review this change"
foxxycode -i brief.md
```

`-p` передаёт ответ потоком в stdout, диагностику - в stderr, возвращает ненулевой код при ошибке и сохраняет ход как обычную сессию; `--mode ask` оставляет ход read-only. Данные, переданные в `foxxycode -p "..."` через pipe, присоединяются к промпту, а слишком длинный для командной строки промпт берётся из файла через `-i` или stdin через `-p -` ([Одноразовый режим печати](../surfaces/console.md#одноразовый-режим-печати--p--prompt)). Все возможности консоли описаны в [Console (TUI)](../surfaces/console.md).

## 5. Браузер

```bash
foxxycode serve
```

```text
foxxycode serve X.Y.Z
  httpserver  http://127.0.0.1:12345  (no auth)
```

Откройте **http://127.0.0.1:12345/**. Пустой экран - новый чат: выберите режим, модель, уровень рассуждения и режим разрешений в композере, введите текст и отправьте. Сессии живут в одном `~/.foxxycode` независимо от создавшего их интерфейса, поэтому консоль и браузер разделяют одну историю. Settings находятся на `#/settings`, OpenAI-совместимый API - на `/v1/*`, а его Swagger UI - на `/docs/`.

Сервер намеренно привязывается к loopback. Для доступа с другой машины сначала используйте SSH-туннель: `ssh -N -L 12345:127.0.0.1:12345 user@server.example.com` и откройте `http://127.0.0.1:12345/`. Для сетевого развёртывания используйте HTTPS-прокси и задайте и `httpserver.auth_token` для API-клиентов, и `httpserver.login` для входа в браузер; одного bearer-токена браузеру недостаточно, и он получит 401. `foxxycode serve --daemon` оставляет его работать в фоне, а `foxxycode serve status | stop | restart` управляют им; см. [foxxycode serve и демон](../operate/serve.md). В Windows `foxxycode desktop` открывает тот же UI в нативном окне вместо вкладки браузера.

## 6. Панель редактора

Установите плагин FoxxyCode в IDE на базе IntelliJ (**Settings | Plugins | Install Plugin from Disk**) или расширение в VS Code (**Extensions: Install from VSIX**), оба из артефактов релиза, и откройте проект. Панель запускает собственный `foxxycode http` для этого проекта и показывает веб-интерфейс шага 5 с подключёнными открытыми файлами, терминалами IDE и нативными inline diff; при первом запуске она проводит через ту же настройку модели из шага 2, если в `config.yaml` её ещё нет. Подробности: [Редакторы](../surfaces/editors.md#плагины-intellij-и-vs-code).

## 7. Редактор через ACP

`foxxycode acp` говорит Agent Client Protocol через stdio, который используют Zed, VS Code, Obsidian и скрипты. Для Zed добавьте в `settings.json` одну запись с абсолютным путём бинарника (тем, который печатает `which foxxycode`; редакторы не всегда наследуют ваш `PATH`).

```json
"agent_servers": {
  "FoxxyCode": {
    "type": "custom",
    "command": "/home/you/.local/bin/foxxycode",
    "args": ["acp"]
  }
}
```

Затем выберите **FoxxyCode** в *External Agents* меню нового треда на панели агента. Режимы FoxxyCode (`agent`, `plan`, `docs`, `ask`, `debug`), настроенные модели и политика разрешений появляются в композере Zed, а скилы - как slash-команды. Сессии снова те же, что в `~/.foxxycode`. VS Code, другие ACP-клиенты и эталонный скрипт-клиент описаны в [Редакторах](../surfaces/editors.md); сам протокол - в [Протоколе ACP](../reference/acp-protocol.md), с выполняемыми примерами в `examples/acp/`.

## Что дальше

- [Конфигурация](configuration.md) - каждый тип провайдера, файл `.env`, переменные окружения и удалённое выполнение SSH;
- [Режимы работы](../features/modes.md) - что разрешают agent, plan, docs, ask и debug и как переключать их на каждом интерфейсе;
- [Скилы](../features/skills.md), [Правила](../features/rules.md) и [MCP-серверы](../features/mcp.md) - как проект сообщает агенту свои соглашения и инструменты;
- [Telegram-шлюз](../surfaces/gateway.md) - те же сессии из мессенджера;
- [Обновление](update.md) - `foxxycode update` и что происходит, когда бинарником владеет пакетный менеджер;
- [Устранение неполадок](troubleshooting.md) - когда шаг выше не сработал как написано.

<!-- docsgen:source sha256=9a939066f9e8dbbb -->
