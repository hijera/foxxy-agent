# Сборка FoxxyCode из исходников

Эта страница является подробным справочником локальных сборок. Краткая версия находится в разделе [Установка](../../../README.en.md#install) корневого **README**.

## Необходимые компоненты

- **Go** - **1.26** или новее, строка `go` в [`go.mod`](../../../go.mod). Соседняя строка `toolchain` (сейчас **`go1.26.11`**) - самый старый релиз, которым собирается любая сборка: CI и архивы релизов собирают именно им, а при стандартном `GOTOOLCHAIN=auto` более старый локальный `go` скачивает его при первом использовании. Более новый локальный Go или более новый patch в образе `golang:1.26`, с которого начинается Dockerfile, собирает сам собой, что только добавляет исправления. Повышайте его, когда patch-релиз Go исправляет уязвимость, до которой доходит код: `go mod edit -toolchain=go1.26.N` (см. [Сканирование AppSec](security-scanning.md#инструментарий-go)).
- **Git** - Makefile встраивает строку версии из тегов или `git describe`, когда они доступны.
- **Node.js и npm** - необходимы при сборке с **`http`** и **`ui`**, потому что Makefile запускает **`ui-build`** (см. [`Makefile`](../../../Makefile)) для создания ресурсов, которые подхватывает **`go:embed`**, а также для **`make test`** и **`make lint`**, запускающих vitest-набор SPA и проверку TypeScript.

Дополнительно:

- **`golangci-lint` v2.x** (собранный Go **1.26** или новее) - для **`make lint`**, который выполняет проходы без тегов, со всеми тегами кроме UI и с полным набором тегов, затем **`ui-typecheck`**; **`make lint-ui`** запускает полный проход встроенной SPA, а **`make lint-windows`** повторяет три прохода для Windows, добавляя **`desktop`**. CI устанавливает закреплённую версию через **`go install`** и вызывает те же цели, поэтому локальное и CI-покрытие не расходятся.
- **Python 3.8+** - только для интерактивного мастера сборки ([`scripts/build.py`](../../../scripts/build.py)); только stdlib, без пакетов `pip`.

## Интерактивный мастер сборки

В **Windows** (и везде без GNU Make в `PATH`) используйте русскоязычный консольный мастер [`scripts/build.py`](../../../scripts/build.py). Он оборачивает те же шаги, что **`make build`**, Gradle **`buildPlugin`** и VS Code **`vsce package`**, не дублируя логику компиляции Go.

**Интерактивно** (без аргументов - пошаговые меню цели, платформы, тегов и плагинов IDE):

```bash
python scripts/build.py
```

**Неинтерактивно** (CI или скрипты):

```bash
# Full-feature CLI for the current host (same as make build TAGS="http ui scheduler memory cli browser gateway swarm")
python scripts/build.py --target cli --preset full

# Lean ACP-only binary (no npm step)
python scripts/build.py --target cli --preset lean

# Cross-compile one release target
python scripts/build.py --target cli --goos linux --goarch arm64 --preset full --dry-run

# All five release platforms + dist/*.tar.gz|zip + SHA256SUMS
python scripts/build.py --target cli --all-release --preset full --ldflags-strip

# IntelliJ plugin zip (JDK 17+, Go, npm). The wizard auto-detects every JDK 17+
# available: $JAVA_HOME, then java on PATH, then the bundled JBR of any
# installed JetBrains IDE (IntelliJ IDEA, PyCharm, WebStorm, ...). When several
# IDEs are found it prints them all and, in interactive mode, asks which one to
# use as JAVA_HOME for Gradle — handy on Windows boxes that ship Java 8 on PATH
# but have PyCharm + PhpStorm + ... installed.
python scripts/build.py --target intellij --plugin-version 1.2.3 --production

# VS Code VSIX for one platform (scaffold extension)
python scripts/build.py --target vscode --vscode-target darwin-arm64

# CLI release matrix + IntelliJ + VS Code
python scripts/build.py --target all --preset full
```

| Выбор мастера | Результат |
|---------------|--------|
| CLI (одна платформа) | **`build/foxxycode`** или **`build/foxxycode.exe`** |
| CLI (все релизы) | **`dist/foxxycode_<version>_<os>_<arch>.{tar.gz,zip}`** + **`dist/SHA256SUMS`** |
| IntelliJ | **`editors/intellij/build/distributions/*.zip`** |
| VS Code | **`editors/vscode/*.vsix`** (по одному на **`--vscode-target`**) |

**Пресеты тегов:** **`lean`** (без тегов), **`full`** (`http ui scheduler memory cli browser gateway swarm` - набор, поставляемый архивами релизов CLI, совпадающий с **`FULL_TAGS`** **`Makefile`**), **`gateway`** (как full, но только адаптер Telegram через **`gateway.telegram`**), **`desktop`** (заменяет на **`desktop`**). Пользовательские теги: **`--tags http,scheduler`** (через запятую; **`ui`** требует **`http`**).

Выполните **`python scripts/build.py --help`** для полного списка флагов (описания на русском).

Соберите с **`memory`**, чтобы связать долговременную память (`external/memory`). Включите поведение во время выполнения через **`memory.enable`** в конфигурации (см. [`external/memory/README.md`](../../../external/memory/README.md)).

**HTTP gateway**, **встроенная SPA**, **планировщик** и **память** управляются build-тегами Go. Для одного бинарника, соответствующего стандартному образу **Docker** и включающего каждую дополнительную возможность:

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
```

Результат: **`build/foxxycode`**.

Эквивалентный **`go build`** (после `ui-build` при использовании **`ui`**, или используйте **`make build`**, который автоматически запускает **`ui-build`**, когда **`TAGS`** содержит и **`http`**, и **`ui`**):

```bash
make ui-build   # only when using -tags=...,ui,... with http; Makefile runs this for you on `make build`
VERSION="$(make -s print-version)"
go build -tags=http,ui,scheduler,memory,cli,browser,gateway,swarm \
  -ldflags "-X github.com/hijera/foxxycode-agent/internal/version.Version=${VERSION}" \
  -o build/foxxycode \
  ./cmd/foxxycode/
```

[**Dockerfile**](../../../Dockerfile) использует ту же идею: теги через запятую в **`BUILD_TAGS`** (по умолчанию **`http,scheduler,ui,memory,gateway,cli,browser,swarm`**) и удаляет отладочные символы через **`-ldflags "-s -w ..."`** в дополнение к флагу версии **`X`**.

## Стили SPA, принадлежащие форку

Общий stylesheet остаётся в `external/ui/src/styles.css`, по тому же пути, что upstream. Стили карточек SVN FoxxyCode, onboarding провайдера и обучения, элементов импорта/экспорта провайдеров и обрамления встраивания IDE находятся в `external/ui/src/styles/fork/`.

Верхнеуровневый комментарий вроде `/* foxxycode:styles svn */` отмечает исходную позицию в каскаде: `foxxycode:styles` плюс ровно одно имя, файл `styles/fork/<name>.css`. `external/ui/postcss-fork-styles.mjs` раскрывает CSS этой возможности до запуска `postcss-resolve-color-mix.mjs`. Сохраняйте маркер на месте при переносе CSS upstream; форковый стиль редактируется в файле возможности. Переносите его media query и правила состояний вместе. Более длинный комментарий, который только называет механизм, является документацией и остаётся нетронутым в составном stylesheet. Файлы возможностей не могут включать друг друга и не могут использовать `@import`. Неизвестное имя, нечитаемый файл, вложенное включение и `@import` останавливают сборку.

Та же композиция работает в разработке и production Vite. Включённые файлы регистрируются как зависимости для hot reload. Браузер получает один stylesheet без маркеров include или runtime import, а `scripts-sync-to-go.mjs` продолжает публиковать тот же встроенный `styles.css`. Все переменные тем остаются видимыми преобразованию цветов Chromium 104. Контрактные тесты CSS читают составной исходник через `readStyleSource()` из того же модуля: правила форка учитываются в контрактах phone-раскладки и reduced-effects, как любые другие, - а `forkStyles.test.ts` закрепляет, что каждый файл в `styles/fork/` имеет маркер в `styles.css`, каждый маркер - файл, а каждая возможность - правила, которые рендерит её поверхность.

Для механического извлечения сравните собранный CSS до и после переноса: байты и SHA-256 должны совпадать. Запустите `make ui-test`, `npm run test:layout` в `external/ui`, guard совместимости Chromium 104 и браузерные проверки затронутых поверхностей. Снимите before/after в узких/широких и тёмных/светлых раскладках, затем пересоберите бинарник, как описано выше.

## Установка в PATH

**`make install`** копирует **`build/foxxycode`** в ваш **`PATH`**:

- Если **`build/foxxycode`** уже существует (например, после **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`**), он устанавливается как есть без пересборки.
- Если бинарник отсутствует, **`make install`** сначала запускает **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`**.

- **root** - **`/usr/local/bin/foxxycode`**;
- **не root** - **`~/.local/bin/foxxycode`** (убедитесь, что этот каталог находится в **`PATH`**).

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
make install
```

## Обновление из GitHub Releases

См. **[docs/getting-started/update.md](../getting-started/update.md)** для **`foxxycode update`**, имён артефактов релиза и отличия от **`make install`**.

## Лёгкая сборка (сфокусированная на ACP, меньший бинарник)

Простой **`make build`** (с пустым **`TAGS`**) исключает **`external/httpserver`**, встроенный UI, **`external/scheduler`** и **`external/memory`**. Вы по-прежнему получаете **`foxxycode acp`**, основные инструменты и MCP.

```bash
make build
```

Используйте это, когда нужен только stdio ACP и вы хотите меньше зависимостей и никакого шага **`npm`**.

## Строка версии (`LDFLAGS`, `print-version`)

Makefile задаёт:

```text
LDFLAGS := -X github.com/hijera/foxxycode-agent/internal/version.Version=$(VERSION)
```

**`VERSION`** разрешается из git (тег на **HEAD**, иначе **`git describe`**, иначе **`dev`**). Напечатайте то же значение, которое встроила бы следующая **`make build`**.

```bash
make -s print-version
```

Ручная однострочная команда, согласованная с **`make build`**.

```bash
go build \
  -tags=http,ui,scheduler,memory,cli \
  -ldflags "-X github.com/hijera/foxxycode-agent/internal/version.Version=$(make -s print-version)" \
  -o build/foxxycode \
  ./cmd/foxxycode/
```

## **`TAGS` против `go build -tags`**

В **`Makefile`** **`TAGS`** разделяется **пробелами**.

```bash
make build TAGS="http ui scheduler memory cli browser gateway swarm"
```

**`go build`** ожидает список **через запятую** без пробелов.

```bash
go build -tags=http,ui,scheduler,memory,cli ...
```

Порядок этих тегов не важен.

## Android (Termux)

```bash
make android TAGS="http ui scheduler memory cli gateway swarm"   # build/foxxycode-android-arm64, -amd64
make check-android                                              # go vet with GOOS=android, test files included
```

Сборка Android использует те же исходники с **`GOOS=android`** и cgo, связанные Android NDK с Bionic для arm64 и x86_64: position-independent executable, называющий **`/system/bin/linker64`** своим интерпретатором и требующий только **`libc`**, **`libdl`** и **`liblog`**. Это единственная форма, которую Termux может запустить там, где каждая программа выполняется через linker Android, который отклоняет статический бинарник **`GOOS=linux`** с **`has unexpected e_type: 2`**, а Bionic даёт бинарнику то, что libc даёт любой программе: собственные аргументы под linker и resolver Android. **`GOOS=android`** также не позволяет Go использовать системные вызовы, запрещённые seccomp-фильтром Android. Go всё равно связывает android/amd64 только через C toolchain, а сборка без cgo запрашивала бы **`127.0.0.1:53`** для каждого хоста, поэтому **`internal/platform/android_nocgo.go`** останавливает её на этапе компиляции. Пользовательская сторона описана на [Android (Termux)](../getting-started/android.md).

**`scripts/android-cc.sh arm64|amd64`** печатает clang NDK, используемый обеими целями, для API 24 (Android 7.0, самый старый, на котором работает Termux): он берёт NDK из **`ANDROID_NDK_HOME`**, **`ANDROID_NDK_ROOT`** или **`ANDROID_NDK`**, которые задают раннеры GitHub, а иначе - новейший под SDK (**`sdkmanager "ndk;27.3.13750724"`** устанавливает версию, которую несут раннеры).

Бинарник, собранный вне Termux, не несёт ни одного патча, который Termux применяет к собственному Go, поэтому **`internal/platform`** делает оставшиеся корректировки во время выполнения. **`android_init.go`** сохраняет путь бинарника, с которого его запустил linker, поскольку тогда **`/proc/self/exe`** называет linker, и направляет **`SSL_CERT_FILE`** и **`TMPDIR`** в prefix Termux; **`platform.AdaptCommand`** запускает дочерний процесс так, как это сделал бы **`termux-exec`**, через linker, когда сам FoxxyCode запустился так, с **`/usr/bin/env`** и **`/bin/sh`** в shebang, взятыми из prefix. Каждое место, строящее **`exec.Cmd`**, вызывает **`AdaptCommand`** перед **`Start`**, а **`TestEverySpawnSiteAdaptsTheCommand`** падает на том, которое этого не делает.

Решения являются простыми функциями в **`internal/platform/android.go`**, закреплёнными на любом Unix-хосте через **`features/android_termux.feature`** и **`internal/platform/android_test.go`**. Файлы за **`//go:build android`** компилируются только **`make check-android`** и заданием **Android cross-build** проверок pull request, которое также собирает оба релизных бинарника, проверяет, что каждый position-independent, называет linker Android и не требует библиотек, которых Android не поставляет, и загружает их как артефакты **`foxxycode-android-arm64`** и **`foxxycode-android-amd64`** для проверки на устройстве до релиза.

## Справочник build-тегов

| Тег | Включает | Документация |
|-----|---------|----------------|
| **`memory`** | Copilot долговременной памяти; с **`http`** REST **`/foxxycode/sessions/{id}/memory/*`**; поведение переключается **`memory.enable`** | [`external/memory/README.md`](../../../external/memory/README.md) |
| **`http`** | **`foxxycode http`**, REST gateway формы OpenAI, **`/docs`**, **`/openapi.yaml`** | [`docs/reference/http-api.md`](../reference/http-api.md) · [`external/httpserver/`](../../../external/httpserver) |
| **`ui`** | Встроенная SPA на **`/`** (требует **`http`**; **`/`** возвращает **404** только с **`http`**) | [`docs/surfaces/web-ui.md`](../surfaces/web-ui.md) · [`DESIGN.md`](../../../DESIGN.md) |
| **`scheduler`** | Хуки демона планировщика, инструменты **`foxxycode_scheduler_*`**; с **`http`** REST **`/foxxycode/scheduler`** | [`docs/operate/scheduler.md`](../operate/scheduler.md) · [`external/scheduler/README.md`](../../../external/scheduler/README.md) |
| **`gateway.telegram`** | Подкоманда **`foxxycode gateway`** с адаптером Telegram-бота; сессии по пользователям/группам, контроль доступа | [`docs/surfaces/gateway.md`](../surfaces/gateway.md) · [`external/gateway/`](../../../external/gateway) |
| **`gateway`** | Все адаптеры мессенджеров (надмножество **`gateway.telegram`**; включает будущие адаптеры Discord, Slack) | [`docs/surfaces/gateway.md`](../surfaces/gateway.md) |
| **`desktop`** | Приложение desktop Windows WebView2 (**`foxxycode desktop`**); комбинируется с **`http`**, **`ui`** | [`docs/contributing/build.md`](build.md#desktop-windows-webview2) |
| **`cli`** | Интерактивная консоль TUI (просто **`foxxycode`**, **`foxxycode cli`**) | [`docs/surfaces/console.md`](../surfaces/console.md) · [`external/cli/`](../../../external/cli) |
| **`browser`** | Интерактивный браузерный инструмент (**`browser_action`**, chromedp) | [`docs/features/browser-tool.md`](../features/browser-tool.md) |
| **`swarm`** | Релей swarm, обслуживаемый **`foxxycode serve`**; агенты регистрируются в нём, а релеи связываются | [`docs/operate/swarm.md`](../operate/swarm.md) · [`external/swarm/`](../../../external/swarm) |

Тесты имеют две скорости. **`make test`** - express-запуск: ресурсы и набор SPA, затем один **`go test`** по всему дереву с каждым дополнительным модулем, встроенным, - то, что содержит поставляемый бинарник. Сами комбинации живут в **`TEST_TAG_SETS`** ([`Makefile`](../../../Makefile)): **`make test-matrix`** проходит их последовательно, а CI запускает по заданию на комбинацию; **`.github/workflows/tests-on-pr.yaml`** читает список через **`make print-test-tag-sets`**, поэтому он не может разойтись с Makefile. Локально используйте одну комбинацию: **`go test -tags=<set> ./...`**. Два из этих заданий также запускают собранный бинарник: `cli` управляет консолью через настоящий pty (`examples/cli/cli_e2e_startup.py`), `gateway` запускает Telegram-бота против закреплённого релиза tgfake (`examples/gateway/tg_e2e_offline.sh`; см. [Интеграционные тесты с tgfake](tgfake.md)).

В черновике пул-реквеста CI запускает тесты Go для каждой комбинации тегов сборки. После сборки встроенного интерфейса `scripts/ci_go_tests.py` выбирает доступные для этой сборки пакеты, в которых изменились исходники Go или файлы `go:embed`. Скрипт также проверяет пакеты, которые их импортируют, в том числе в тестах. Если зависимость исчезла после удаления файла или смены тега сборки, скрипт всё равно запускает тесты пакетов, которые её импортируют.
Если тест использует `go:embed`, любое изменение в каталоге пакета или его подкаталогах запускает тесты этого пакета. Это правило охватывает и внешние тесты, и удаление ресурсов.

Если меняется `go.mod`, `go.sum`, `go.work`, `go.work.sum`, файл в `testdata/`, сценарий `.feature`, исходный или заголовочный файл нативного кода, CI проверяет все пакеты Go для этой комбинации тегов. То же правило действует для общих файлов сборки. В их числе `Dockerfile`, `Makefile`, файлы в `packaging/` и `.github/workflows/`, сценарии оболочки и PowerShell в `scripts/` и все файлы в `editors/`, кроме исходников Go.

Некоторые тесты Go читают файлы репозитория напрямую. Для таких файлов таблица `TEST_INPUTS` в `scripts/ci_go_tests.py` связывает пути с пакетами, которым они нужны. Например, при изменении `.dockerignore` CI проверяет `internal/update`, а при изменении `docs/config.schema.json` проверяет `internal/config`. При изменении обработчиков входа CI запускает проверку прокси в `internal/llm` даже без тега сборки `http`. Изменения в `docs/assets/` или `external/ui/public/` запускают проверку графики в `internal/brand`. Сами по себе эти изменения не запускают тесты пакетов, которые их импортируют. Если тест начинает читать ещё один файл репозитория напрямую, добавьте его в таблицу.

В зависимости от изменённых файлов CI также проверяет SPA, сайт, форматирование, документацию, расширение VS Code и скрипты синхронизации с upstream. Событие `ready_for_review` запускает полный набор проверок, включая интеграционные и платформенные тесты, детектор гонок, сборку пакетов, образов Docker и плагинов, а также линтер. При новом коммите CI отменяет предыдущие запуски тестов и сборок плагинов для того же пул-реквеста. Релизные сборки двух плагинов выполняются независимо. Проверки безопасности могут отменять друг друга только в одном пул-реквесте. Для каждого запуска на `main`, по расписанию или вручную CI создаёт отдельную группу.

Задание **Docker image** собирает релизные варианты `linux/amd64` и `linux/arm64`.
Оно проверяет бинарник каждого варианта через **`make check-image`**. См.
[Проверку платформ образа](../getting-started/docker.md#проверка-платформ-образа).

**`make test-race`** запускает race detector над набором Go-тегов без UI за один проход. CI запускает его на pull request вне draft; тег UI только встраивает уже собранную SPA. Модульные тесты браузерного пакета работают под детектором. Тесты, запускающие Chrome, в этой цели пропускаются, потому что запуск браузера и очистка профиля могут превысить тайм-аут на раннере CI. Матрица запускает интеграционные тесты Chrome без детектора, а `go test -race -tags=browser ./internal/tools/browser` по-прежнему покрывает их на машине с рабочим Chrome.

Задания Linux CI с тегом **`browser`**, включая race detector, проверяют, что упакованный раннером Google Chrome запускается со своей sandbox. Затем они выбирают этот бинарник для Go-тестов браузера через **`FOXXYCODE_UI_BROWSER`**. Задайте эту переменную в исполняемый Chrome, чтобы выбрать его в локальном тестовом запуске. Незаданная переменная использует автоопределение браузера chromedp.

## Desktop (Windows WebView2)

Соберите GUI **`foxxycode-desktop.exe`**, который встраивает SPA в окно Edge WebView2 (без отдельного браузера и окна консоли).

```bash
make build-desktop
# -> build/foxxycode-desktop.exe
```

Или кросс-компилируйте из Linux/macOS (чистый Go, **`CGO_ENABLED=0`**).

```bash
python scripts/build.py --target cli --preset desktop
```

**Требования:** Windows 10+, [WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) (предустановлен в большинстве образов Win10/11). Журналы идут в **`~/.foxxycode/desktop.log`**, потому что **`-H=windowsgui`** скрывает stdout/stderr. Отсутствие собственной консоли также означает, что каждый консольный инструмент, запускаемый ходом (git, ripgrep, shell за **`run_command`**), получил бы собственное окно консоли, поэтому все они запускаются без окон через **`platform.HideConsoleWindow`**; см. **`docs/contributing/architecture.md`**.

**Первый запуск:** двойной click открывает **`/#/chat`** с модальным выбором провайдера (паттерн вдохновлён NeuralDeskApp). Save записывает **`config.yaml`** через **`PUT /foxxycode/config`**.

**Замечание о лицензии:** сборки desktop связывают [`github.com/jchv/go-webview2`](https://github.com/jchv/go-webview2) (лицензия **`Other/NOASSERTION`** в **`go.mod`**). Проверьте перед распространением.

**Ручной smoke:** используйте новый временный домашний каталог для обоих запусков, не затрагивая настоящую конфигурацию и сессии.

```powershell
$smokeHome = Join-Path $env:TEMP ("foxxycode-desktop-smoke-" + [guid]::NewGuid().ToString("N"))
$env:FOXXYCODE_HOME = $smokeHome
& build\foxxycode-desktop.exe
# Complete onboarding, close the app, then run it once more in this same shell.
& build\foxxycode-desktop.exe
# The onboarding modal stays closed. Remove only $smokeHome afterwards.
```

### MSI для настольного приложения

В Windows команда **`make msi`** собирает настольное приложение на WebView2 и полную версию CLI, затем создаёт
**`dist/foxxycode-desktop_<version>_windows_amd64.msi`**. Установщик помещает **`foxxycode.exe`** и
**`foxxycode-desktop.exe`** в **`%LOCALAPPDATA%\Programs\foxxycode`**, добавляет этот каталог в пользовательскую
переменную **`Path`** и создаёт ярлык приложения в меню "Пуск". Права администратора не нужны.
При удалении приложения каталог **`~/.foxxycode`** сохраняется.
Запускайте GNU Make из Git Bash или MSYS2. В **`PATH`** должны быть доступны **`env`** и Windows PowerShell.

```bash
make msi
make msi DIST_DIR=dist VERSION=0.2.63
```

Файл **`packaging/windows/product.wxs`** описывает пакет. Если запустить несколько команд **`make msi`**
в одной копии репозитория, они по очереди собирают интерфейс и встраивают его в оба бинарника.
Каждая сборка передаёт WiX v3 собственные копии файлов. Если другая сборка уже создаёт тот же MSI,
скрипт **`scripts/build-msi.ps1`** завершается с ошибкой. Оставшийся после сборки файл блокировки сам
по себе не мешает повторному запуску. Чтобы сохранить оба пакета, укажите другой **`DIST_DIR`**.

WiX записывает MSI во временный каталог внутри **`DIST_DIR`**. Скрипт переносит пакет на место только после
успешной проверки WiX и расчёта SHA-256. Если любой из этих шагов завершится ошибкой, прежний MSI сохранится.

После создания MSI скрипт обновляет оба бинарника в **`BUILD_DIR`**. Если один из них занят, скрипт
выводит предупреждение и сохраняет прежнюю пару файлов. Новый MSI готов к установке.

Укажите в **`WIX`** корень установки или каталог с **`candle.exe`** и
**`light.exe`**. Если **`WIX`** не задана, скрипт ищет обе утилиты в **`PATH`**. Если найти их не удалось,
скрипт скачивает архив переносной версии WiX 3.14.1, проверяет его SHA-256 и распаковывает в **`build/tools/wix-3.14.1`**.
При параллельной сборке архив скачивается один раз. Если исполняемый файл или один из нужных для работы
утилит файлов отсутствует или пуст, скрипт готовит
новую копию из проверенного архива и сохраняет старый каталог под именем **`build/tools/wix-3.14.1.incomplete-<id>`**.

Версия MSI берётся из начальной части **`X.Y.Z`** строки **`VERSION`**.
Для сборок разработки без версии SemVer скрипт использует **`0.0.0`**.
В имени файла сохраняется полная строка версии. Windows Installer разрешает замену при совпадении трёх чисел.
Например, установка **`1.2.3-rc1`** поверх **`1.2.3`** заменит стабильную версию предварительной.

## Пакеты распространения

**`make deb`** и **`make rpm`** собирают пакеты Linux, которые публикует релиз; **`make brew`** рендерит Homebrew cask для одного.

```bash
make deb
make rpm
```

Результат: **`dist/foxxycode_<version>_linux_<arch>.deb`** и **`.rpm`**. Параметры:

| Переменная | По умолчанию | Что |
|----------|---------|------|
| **`PKG_ARCHS`** | **`GOARCH`** хоста | архитектуры для пакетов, например **`"amd64 arm64"`** |
| **`PKG_TAGS`** | **`FULL_TAGS`** (**`http ui scheduler memory cli browser gateway swarm`**) | build-теги упакованного бинарника |
| **`DIST_DIR`** | **`dist`** | куда попадают пакеты |

```bash
make deb PKG_ARCHS="amd64 arm64"
make rpm PKG_TAGS="http cli"      # lean binary, no npm step
```

Рецептом является **`packaging/nfpm.yaml`**, управляемый **`scripts/build-packages.sh`**, который собирает в одном каталоге man page (**`packaging/man/foxxycode.1`**), shell completions (**`packaging/completions/`**), systemd user unit (**`packaging/systemd/foxxycode.service`**), maintainer-скрипты (**`packaging/scripts/postinstall.sh`**, **`preremove.sh`**), **`config.example.yaml`** и **`LICENSE`** и запускает над ним [nfpm](https://nfpm.goreleaser.com/). nfpm не является зависимостью модуля: скрипт использует **`nfpm`** из **`PATH`**, если он есть, а иначе получает закреплённую версию через **`go run`**, поэтому предварительно ничего устанавливать не нужно.

User unit устанавливается, но не включается, и post-install сообщение сообщает об этом; каждый пользователь, которому нужен сервис, выполняет **`foxxycode serve install`**. Не создаются системный сервис, системный аккаунт или файлы под **`/etc`**, потому что каждый пользователь хранит состояние в **`~/.foxxycode`**. Unit не пишется вручную: его рендерит **`serve.PackagedUnitFile()`** (**`internal/serve/systemd.go`**), та же функция, которая записывает unit при установке скриптом, а **`TestPackagedUnitIsTheRenderedOne`** падает, пока **`packaging/systemd/foxxycode.service`** не совпадает с ним побайтово. Задание CI **Distribution packages** затем проверяет, что оба формата пакетов несут этот файл и maintainer-скрипты.

Пакеты предлагают **`tmux`** и ничего не требуют. FoxxyCode работает без него, а его консоль хорошо работает внутри, где сессия переживает закрытый терминал или оборванное SSH-соединение. Предложение называется и никогда не устанавливается: **`apt`** и **`zypper`** показывают его во время установки, **`dnf`** хранит в метаданных (**`rpm -q --suggests`**), - поэтому выбор остаётся за пользователем. Задание CI **Distribution packages** проверяет, что deb и rpm предлагают его и ни один не требует и не рекомендует его.

Строки версий нормализуются для двух форматов **`scripts/package-version.sh`**: rpm запрещает **`-`** в версии, а dpkg читает последний как начало Debian-ревизии, поэтому **`0.2.59-5-gb6b7d31-dirty`** упаковывается как **`0.2.59+5.gb6b7d31.dirty`**, что оба принимают и оба сортируют после **`0.2.59`**.

### Homebrew cask

```bash
make brew VERSION=0.2.63
```

**`scripts/build-homebrew-cask.sh`** заполняет **`packaging/homebrew/foxxycode.rb.tmpl`** версией и SHA-256 обоих архивов macOS, записывая **`dist/foxxycode.rb`**. При наличии архивов в **`DIST_DIR`** скрипт вычисляет их контрольные суммы. Иначе он читает **`SHA256SUMS`** из релиза.

На macOS проверьте установку через временный tap. После проверки скрипт удалит установленный cask и временный tap.

```bash
make brew-cask-check
```

Cask связывает **`foxxycode`**, **`foxxycode.1`** и оба скрипта completion, поэтому архивы релиза **`darwin`** и **`linux`** несут эти файлы рядом с бинарником. Он рекомендует **`tmux`** в своих **`caveats`** вместо объявления: у **`depends_on`** cask нет необязательной формы, а FoxxyCode работает без tmux, поэтому cask называет его и ничего не устанавливает. Каждый релиз публикует **`foxxycode.rb`** как артефакт. Настройка публикации в tap описана в [руководстве по Homebrew](../getting-started/homebrew.md).

### Homebrew formula

```bash
make brew-formula VERSION=0.2.63
make brew-check VERSION=0.2.63
```

**`scripts/build-homebrew-formula.sh`** заполняет **`packaging/homebrew/foxxycode-formula.rb.tmpl`** версией и SHA-256 **исходного** архива этого тега, записывая **`dist/formula/foxxycode.rb`**. Он скачивает архив для хеширования, поэтому версия должна быть опубликованным тегом.

Этот файл является артефактом, который несёт pull request [homebrew/core](https://github.com/Homebrew/homebrew-core). Homebrew направляет open-source программы командной строки туда как formula, собираемую из исходников, и оставляет homebrew/cask для нативных приложений и программ только в бинарном виде, поэтому cask выше - наш собственный канал, а formula - заявка. Formula собирает набор тегов релиза, поэтому **`node`** присоединяется к **`go`** как build-зависимость: встроенная SPA генерируется, а не коммитится.

**`scripts/check-homebrew-submission.sh`** (**`make brew-check`**) является preflight: доступность токена, пороги известности, релиз и отрендеренная formula. Он возвращает ненулевой код, когда что-то блокирует заявку. Полный путь, включая арифметику известности, которая сегодня блокирует self-submission, находится в [homebrew.md](../getting-started/homebrew.md).

Что устанавливают пакеты и как они взаимодействуют с **`foxxycode update`**, документировано в [install.md](../getting-started/install.md#пакеты-для-linux-deb-rpm) и [update.md](../getting-started/update.md#установки-которыми-владеет-пакетный-менеджер).

## Проверки регрессий Windows

Запуски тестов Windows поддерживают checkout с CRLF: утверждения исходников CSS нормализуют окончания строк перед сопоставлением селекторов, а утверждения заголовков встроенной документации принимают любое окончание. Аудит исходников всей SPA имеет ограниченный 15-секундный тайм-аут для более медленного сканирования файловой системы под параллельной нагрузкой. Эти приспособления тестов не меняют поставляемый UI. Тесты reverse-tunnel также используют явно инициализированный HTTP/2-транспорт, включая реализацию Go 1.27 `x/net/http2`, вместо предположения, что транспорт с нулевым значением может принять сокет. Сценарий разрешения background-wake выбирает команду создания файла для обнаруженного shell, поэтому не требует Unix `touch` в Windows. Тест перезагрузки MCP даёт пять секунд на каждый ответ дочернего процесса, по-прежнему проверяя, что соединение переживает отмену контекста перезагрузки.

В чистом worktree команда `make test-go` по умолчанию запускает тесты Go с тегами релизной сборки.
Если среди выбранных тегов есть `ui`, команда устанавливает зависимости и собирает встроенную SPA
до загрузки пакетов Go. Через `TEST_ARGS` можно выбрать тесты и пакеты.

```bash
make test-go TEST_ARGS="-count=1 ./..."
make test-go TAGS="http ui" TEST_ARGS="-run TestEmbeddedUI -count=1 ./external/httpserver"
make test-go TAGS=cli TEST_ARGS="./external/cli/..."
```

Перед прямым вызовом `go test` с тегом `ui` выполните `make ui-build`. Go проверяет
`//go:embed` до запуска тестового кода. Команда `make test` также запускает тесты SPA.

## Подготовка порта upstream

Хелпер репозитория [scripts/upstream.py](../../../scripts/upstream.py) инвентаризирует изменения coddy-agent перед ручным портом в FoxxyCode. Ему нужны Python 3.10+, Git и PyYAML для чтения реестра портов. Установите зависимость через `python -m pip install -r scripts/requirements-upstream.txt`. Запускайте его из корня репозитория; используйте `--repo <checkout>` перед подкомандой для проверки другого checkout.

```bash
python scripts/upstream.py fetch
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py scan --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py preview --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py wave --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py overlap --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py equivalence --commit <upstream-commit> --fork-base HEAD
python scripts/upstream.py apply --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD --dry-run
python scripts/upstream.py check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha>
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected
python scripts/upstream.py resume --worktree <fork-worktree>
python scripts/upstream.py --repo <fork-worktree> close-wave --draft reviewed.json
python scripts/upstream.py ledger-check
```

Если есть файл состояния, перед сканированием удалённой ссылки запустите `python scripts/upstream.py fetch`. Команда добавляет отсутствующий `upstream` и проверяет адрес после того, как Git применил правила `url.*.insteadOf`. Она принимает SSH- и HTTPS-адреса одного репозитория GitHub. Остальные адреса и локальные пути должны совпадать полностью. Если `upstream` указывает на другой репозиторий, команда завершится с ошибкой. В отчётах и сообщениях об ошибках `fetch` скрыты учётные данные, параметры запроса и фрагмент URL.
Адреса транспортных помощников Git (`<transport>::<address>`) и сетевые URL с неверным разделителем схемы, без имени хоста или с неверным портом скрыты целиком. В адресах формата SCP скрыты имя пользователя, параметры запроса и фрагмент.
При ошибке разбора YAML или неизвестном поле верхнего уровня в файле состояния или журнале команда указывает путь к файлу и, если они известны, строку и столбец. Исходный текст и имена неизвестных полей в сообщение не попадают.

Если файла состояния нет, используйте согласованный URL без паролей и токенов. Если `upstream` ещё не настроен, добавьте его командой `git remote add upstream <agreed-url>`. Выполните `python scripts/upstream.py check-remote <agreed-url>`, чтобы проверить адрес после подстановок Git. Команда сравнивает адреса по тем же правилам, что и `fetch`, выводит только результат и не меняет репозиторий. Если проверка не прошла, остановитесь. Выполните `git fetch --no-tags --no-prune --no-prune-tags --refmap= upstream <ref>` и запишите полный SHA из вывода `git rev-parse --verify "FETCH_HEAD^{commit}"`.

`fetch` обновляет `refs/remotes/upstream/main` и хранит копии тегов в `refs/upstream/tags/*`. Очистка этой копии сохраняет все локальные теги. Для короткого имени релиза upstream скрипт сначала ищет точное совпадение в копии. Если такой тег есть, но он не указывает на коммит, скрипт сообщает об ошибке. Если на коммит указывают несколько тегов, `close-wave` предпочитает тег upstream для контрольной точки. Для выражений вроде `HEAD~1` и аргументов форка, включая `--fork-base`, действуют обычные правила Git. Скрипт отдельно запрашивает по SHA недостающие коммиты из `selective_ports`. Если сервер отклоняет запрос, получите ветку с нужным коммитом явно.

`state`, `status`, `scan`, `wave`, `overlap`, `equivalence`, `check`, `rebrand-check`, `verify`, `resume` и `ledger-check` работают только для чтения, кроме необязательного отчёта. `preview` также может записать явно запрошенный пакет артефактов, `apply` пишет рабочую копию, `verify --run` и `verify-wave --run` выполняют свои планы, а `close-wave` записывает реестр и состояние после проверки. `close-wave --draft` записывает только новый JSON-черновик. Только `fetch` обращается к remote; хелпер никогда не ставит файлы в stage, не коммитит и не пушит. `scan` требует явного диапазона предков и записывает полные ID коммитов. Его список кандидатов включает merge-коммиты (diff first-parent), поэтому связанные записи могут перекрываться. Он сохраняет пути, затронутые промежуточными коммитами, даже если более поздний коммит их отменяет, и включает старый и новый пути для переименований.

`check` сравнивает базу форка с рабочей копией, включая staged-изменения и не игнорируемые неотслеживаемые пути. Обе команды сообщают совпадающие записи реестра расхождений, названные guard-тесты и последующие проверки. Проверщик также читает реестр базы и исходные маркеры, поэтому удаление guard во время порта не скрывает требование ревью. Отчёты отображают `coddy` в `foxxycode`, `Coddy` в `FoxxyCode` и `CODDY` в `FOXXYCODE` в именах каталогов и файлов, проверяя и исходный, и отображённый пути на защищённое поведение. Например, `cmd/coddy/main.go` проверяется против `cmd/foxxycode/main.go`. JSON предоставляет `path_mappings`, `fork_files` и правила замены `branding`.

Применяйте тот же ребрендинг к импортированному коду: идентификаторы, import, строковые литералы, префиксы окружения, имена CLI и маршруты с соответствующими ссылками, тестами и документацией. Сохраняйте происхождение upstream и явные контракты совместимости; изменения владельца модуля/репозитория должны использовать фактические адреса форка. Хелпер сообщает отображения без перезаписи файлов. Другие переименования, коллизии отображений и косвенные зависимости проверяются вручную. Чистый отчёт не доказывает сохранение поведения форка.

Добавьте `--format json` для машинно-читаемого вывода и `--output <new-file>` read-only команде для записи UTF-8 отчёта. Файл сохраняет выбранный `--format`, поэтому отчёту, который будет разбирать другая команда, нужны оба флага (`--format json --output report.json`). Существующие выходные файлы никогда не перезаписываются. Код выхода 0 означает, что отчёт создан, а не что проверки прошли; ошибки ввода, Git и вывода возвращают 2. Отчёты явно указывают, что тесты не выполнялись.

Версионированный [ports.yaml](../../../ports.yaml) записывает проверенные коммиты. Исторические решения покрывают волны журнала от `bc1afb9` до `4b091359` (upstream 1.1.61), выбранные более ранние порты, определённые сообщениями коммитов форка, и частично портированный PR #351. Полные Git ID и происхождение форка проверялись при миграции. Историческая запись `adapted` описывает консолидированную волну или PR, включая намеренные отличия форка; она не утверждает ни patch-identical cherry-pick, ни свежий семантический аудит. Заметки реестра указывают его покрытие. Отсутствующая запись является `unreviewed`, но не обязательно непортированной. Не выводите статус порта из Git ancestry после ручного или адаптированного порта. Запись имеет такую форму (замените placeholders SHA настоящими полными Git ID в нижнем регистре):

```yaml
version: 1
upstream: https://github.com/coddy-project/coddy-agent
ports:
  - upstream_sha: '<full upstream SHA>'
    status: partial
    fork_commits: ['<full fork SHA>']
    reason: Recovery was adapted to the fork continuation path.
    remaining:
      - Port the provider status API.
```

Разрешённые статусы: `ported`, `adapted`, `partial`, `deferred` и `skipped`. Каждая запись требует причину. Записи ported/adapted/partial требуют коммиты форка как доказательство; записи partial/deferred требуют непустой список remaining. Завершённые/skipped записи имеют `remaining: []`. Обновляйте запись при смене статуса; повторяющиеся SHA upstream, повторяющиеся ключи YAML и неизвестные поля являются ошибками. Необязательный верхнеуровневый `notes` содержит текст о покрытии реестра.

`scan` и `wave` читают одни и те же идентификаторы коммитов независимо от настройки Git `log.showSignature`. При подготовке отчётов скрипт не проверяет подписи.
`scan` сохраняет все коммиты для ревью и добавляет их статус `port`. JSON также предоставляет `pending_commits` (SHA unreviewed/partial/deferred в диапазоне) и `backlog` (все записи partial/deferred вне его, чья релевантность цели должна проверяться вручную). Отчёты файлов и расхождений по-прежнему покрывают весь диапазон, включая записанные порты. `check` также показывает открытый backlog.

`--ledger <file>` выбирает реестр относительно проверяемого репозитория. Отсутствующий реестр по умолчанию допускается scan/check; отсутствующий явный реестр или отсутствующий реестр для `ledger-check` является ошибкой. `ledger-check` проверяет только YAML и структуру записей: он не получает и не проверяет существование коммитов, ancestry или поведение. Редактируйте реестр после проверки порта, затем запускайте валидатор. Хелпер никогда автоматически не продвигает checkpoint синхронизации.

### Фиксация и проверка синхронизационной кампании

Версионированный `upstream-state.yaml` фиксирует последний полный checkpoint upstream, коммит с доказательством форка, запрошенную цель и выборочные порты. Он намеренно отделён от `ports.yaml`: состояние отвечает, где находится кампания, а реестр записывает проверенное решение для каждого исходного коммита. Выборочный порт никогда не продвигает полный checkpoint.

```bash
python scripts/upstream.py state
python scripts/upstream.py status
python scripts/upstream.py status --worktree <fork-worktree>
```

`state` проверяет диапазон предков upstream и принадлежность коммита форка из checkpoint выбранной истории форка. `status` дополнительно читает реестр, перечисляет непроверенные и открытые коммиты в целевом диапазоне и сообщает открытый backlog вне него. Его флаг `complete` требует целевой checkpoint и отсутствие открытой или непроверенной работы. Обе команды работают только для чтения и не выполняют тесты. Если закреплённого коммита upstream нет в checkout, ошибка называет upstream из состояния и команду `python scripts/upstream.py fetch`, вместо непонятного `Cannot resolve`.

`status --worktree <fork-worktree>` добавляет раздел волны из manifest, записанного в worktree. `--manifest <path>` заменяет этот файл выбранным оператором manifest: он читается из указанного пути независимо от `--worktree`, которое по-прежнему определяет только место выполнения Git-команд. Скрипт проверяет форму manifest (обязательные поля с полными SHA), но намеренно не сверяет его с manifest, записанным в worktree, - выбор manifest остаётся решением оператора.

Поле `tag` каждой фиксации сверяется с её `upstream_sha`: тег, называющий другой коммит, ломает фиксацию и считается ошибкой обеими командами, а тег, который этот checkout не получил, даёт предупреждение, чтобы частичный clone всё равно выдавал отчёт. `close-wave` строже: он отказывается записывать тег checkpoint, который не может разрешить через Git.

По умолчанию файлы состояния и реестра берутся из рабочей копии. `--fork-base <ref>` читает реестр форка и реестр портов по умолчанию из этой закоммиченной ревизии форка, а `state` также читает из неё файл состояния; `--ledger-ref <ref>` заменяет только реестр портов. `--state` и `--ledger` выбирают другие пути. Такие чтения из коммитов исключают незакоммиченные правки. Политика путей намеренно читается из рабочей копии, и её путь указывается, поэтому dry run может проверить предложенную политику до коммита.

### Предпросмотр нормализованных трёхсторонних слияний

```bash
python scripts/upstream.py preview --from 1.2.18 --to 1.3.0 --fork-base HEAD --bundle port-preview
```

`preview` сравнивает чистый диапазон upstream с закоммиченной ревизией форка без создания ветки или worktree, применения результатов или обновления реестра. Сначала явно получите refs; база должна быть предком цели. Все три refs закрепляются полными ID коммитов в отчёте. Незакоммиченные изменения исключаются даже при `--fork-base` `HEAD`.

Проба отображает branding путей upstream, нормализует UTF-8 текст из CRLF в LF и механически ребрендирует базу и цель upstream. Существующий текст форка получает только нормализацию окончаний строк, поэтому значения совместимости форка вроде `engine: coddy` не перезаписываются только из-за появления в ours. Отображения содержимого различают Go-модуль `github.com/hijera/foxxycode-agent` и URL репозитория `https://github.com/hijera/foxxy-agent` для обоих владельцев upstream `EvilFreelancer` и `coddy-project`. Эти отображения также появляются в scan/check JSON и применяются к содержимому UTF-8 hunk в адаптированном patch `prepare`. Другие владельцы, raw/download URL, семантические значения, алиасы и происхождение по-прежнему требуют ревью.

Содержимое файлов `README` и `README.*`, включая локализованные и вложенные копии, исключено из автоматических замен branding в `preview`, `apply`, `overlap` и `prepare`. Их указание upstream, формулировки сравнения и ссылки репозитория должны продолжать называть настоящий проект upstream. Изменения README по-прежнему участвуют в обычном трёхстороннем слиянии; названия продуктов и примеры команд проверяются вручную. Это исключение не отключает branding исходного кода, импортов модулей или путей файлов. `rebrand-check` также принимает имена upstream во всех этих README-файлах вместо просьбы участникам удалить их.

`merge-file --diff3` Git сливает обычные текстовые blob с явной базой upstream. Отчёты Markdown и JSON различают чистые слияния, текстовые конфликты, чистые добавления/удаления, конфликты add/add, конфликты modify/delete, коллизии назначения rename, конфликты файл/каталог, двоичные файлы, содержимое не UTF-8 и специальные записи Git вроде symlink и submodule. Rename использует определение сходства Git; сохраняются оба пути, ID входных объектов и режимы. Предлагаемый executable-режим записывается для объединённых кандидатов. Rename upstream, у которого старый и целевой пути существуют в форке, требует ручного ревью. Внешний декодер для blob Git не используется; недекодируемое содержимое сохраняется как сырые байты.

Строки `path_conflict` называют файлы форка, блокирующие назначение, в `blocking_paths` и не имеют объединённого кандидата. Чистые удаления и rename могут освободить место для перехода файл/каталог; изменённые или заблокированные источники остаются блокерами. Отображения branding, превращающие файл upstream в родителя другого файла upstream, отклоняются до создания любого пакета или worktree.

Без `--bundle` команда пишет только отчёт в stdout или эксклюзивный файл `--output`. С `--bundle` она создаёт новый каталог относительно проверяемого репозитория (или по абсолютному пути), содержащий `preview.json`, `preview.md` и нумерованные каталоги `files/`. Каждая строка называет нормализованные артефакты base/ours/theirs и объединённого кандидата, когда он доступен. Неподдерживаемое содержимое сохраняется как `.raw`; специальные записи никогда не материализуются как ссылки. Нумерованные пути артефактов не интерпретируют имена файлов репозитория как выходные пути. Существующие пути пакета или отчёта, назначения в метаданных Git (для `--bundle` и `--output`) и коллизии путей branding upstream отклоняются до создания пакета. Неудачная запись сообщает расположение неполного пакета и оставляет его для проверки.

Код выхода 0 означает завершённый предпросмотр, включая конфликты, требующие ревью; ошибки Git, ввода или вывода возвращают 2. Числа конфликтов измеряют текстовое перекрытие, а не усилие порта или семантическую правильность. Чистый диапазон включает ранее записанные порты; перед использованием любого кандидата проверьте реестр и отчёт scan о расхождениях/guard. Не применяйте одновременно patch merge-коммита и перекрывающиеся patch его составных коммитов. Предпросмотр не получает, не запускает тесты, не продвигает checkpoint и не доказывает, что политика форка сохранилась.

### Планирование волн

```bash
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-commits 60 --max-tags 5
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-files 150 --max-changed-lines 12000
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --fork-base HEAD --max-conflict-blocks 100
```

Диапазон из нескольких сотен коммитов непригоден для ревью как один чистый patch. `wave` разрезает `--from..--to` на последовательные волны, заканчивающиеся на границах тегов релизов upstream, поэтому каждую волну можно представить как один checkpoint. Волна закрывается на теге после достижения `--max-commits` или покрытия `--max-tags`; участок без тегов разрезается после двукратного бюджета коммитов, и отчёт сообщает об этом. `to` одной волны является `from` следующей, поэтому план покрывает диапазон ровно один раз. Точки разреза остаются на first-parent истории цели после базы диапазона, а коммиты объединённой ветки остаются с merge-checkpoint. Теги побочной ветки не разделяют эту группу, поэтому каждый сообщённый диапазон можно напрямую передать `preview`.

Каждая волна сообщает свои теги, число коммитов и merge, число изменённых файлов, записи реестра расхождений, которых она касается, и сколько коммитов реестр ещё не проверил. `pull_requests` группирует коммиты `Merge pull request #N` с их составными коммитами и распознаёт squash-коммит, заканчивающийся на `(#N)`, как один PR. Это явно показывает перекрытие merge и его ветки: не портируйте оба.

`--max-files`, `--max-changed-lines`, `--max-conflict-blocks` и `--max-divergences` задают лимиты для разбиения на волны по тегам релизов. При подсчёте файлов и строк планировщик учитывает итоговую разницу между ревизиями и исключает распознанные медиафайлы и пути с `cost: false` в `upstream-policy.yaml`. Рекомендуем 150 файлов и 12 000 изменённых строк. Используйте `--max-divergences`, только если хотите ограничить число расхождений, которые нужно проверить. Даже небольшой релиз может затронуть сразу несколько расхождений в общих файлах. Подсчёт блоков конфликтов использует то же нормализованное трёхстороннее слияние, что и `preview`, поэтому занимает больше времени и требует закоммиченной базы форка.

Планировщик оценивает объём изменений на подходящих тегах релизов и в конце волны. В пределах запуска он кеширует разницу между коммитами и объекты Git. Если волна ровно достигает лимита, она завершается. Если следующий релиз или последний диапазон без тега превысит лимит, планировщик завершает волну на предыдущем допустимом теге и пересчитывает остаток от него. Если промежуточного тега нет и объём превышает лимит, волна получает `over_budget: true` и предупреждение. Без этих параметров планировщик использует число коммитов и тегов и не запускает предпросмотр слияний. Планирование не запрашивает данные из сети, не применяет и не записывает изменения и не выполняет проверки.

### Сравнение с форком

```bash
python scripts/upstream.py overlap --from 1.2.27 --to 1.3.0 --fork-base HEAD
```

`overlap` отвечает на один вопрос для каждого изменённого файла: форк уже совпадает с нормализованной целью upstream? Он сравнивает только содержимое без слияния и сообщает `identical` (уже портировано), `mode_only`, `differs`, `absent` (нет аналога в форке), `remains_in_fork` (upstream удалил, форк сохранил), `already_absent` и неопределённые dispositions `binary`, `non_utf8` и `special_entry`. Пути отображаются теми же правилами branding, что `preview`, а текст upstream ребрендируется, тогда как текст форка получает только нормализацию окончаний строк.

`identical` означает совпадение байтов после механической нормализации, а не проверенный порт. Используйте его, чтобы убрать уже поглощённые файлы из списка ревью, а не как доказательство.

### Оценка эквивалентности от upstream

```bash
python scripts/upstream.py equivalence --commit <upstream-commit> --fork-base HEAD
```

По умолчанию на похожую возможность форка отвечают `adapt_upstream`: берут реализацию upstream с минимальными намеренными изменениями форка и адаптируют её тесты. Не пропускайте источник только потому, что в FoxxyCode уже есть сопоставимая возможность. Так будущие порты остаются близки к upstream и не сохраняют случайные расхождения.

`identical_upstream` - строгое исключение. Каждый файл реализации и тестов, изменённый коммитом, должен совпадать после обычной нормализации branding и окончаний строк репозитория, включая удаления и executable-режимы. При rename должен совпадать пункт назначения, а старый путь форка должен отсутствовать, если пути различаются. Двоичное, не UTF-8, структурное или различающееся содержимое не даёт такой рекомендации. Редакторские файлы сообщаются отдельно и не определяют идентичность кода. Отчёт предлагает `ported` только для этого случая и `adapted` в остальных. Он никогда не пишет реестр, не убирает расхождение и не заменяет необходимые поведенческие тесты.

Для пакета, который импортируется напрямую, `equivalence` всегда рекомендует `adapt_upstream`. Файл со статусом `already_absent` в форке может оставаться в версии модуля, закреплённой в `go.mod`. Проверьте эту версию вручную. Перед записью результата посмотрите предлагаемые изменения через `pin-imports` и выполните `make test-imports`.

### Применение чистых слияний

```bash
python scripts/upstream.py apply --from 1.2.27 --to 1.3.0 --fork-base HEAD --dry-run
```

`apply` выполняет ту же трёхстороннюю пробу, что `preview`, и записывает в рабочую копию только чистые dispositions: `clean`, `add_clean`, `delete_clean` и `add_add_equal`. Rename записывается в целевой путь, а старый путь форка удаляется. Ничего не ставится в stage, не коммитится и не пушится; `git status` показывает результат для ревью, а `--dry-run` сообщает тот же план без изменения checkout. `--fork-base` должен разрешаться в `HEAD` текущего checkout; для применения к другой ревизии форка используйте отдельный worktree. Удаления и источники rename удаляются до записи назначений, позволяя чистые переходы файл/каталог.

Конфликтующие и структурные строки никогда не записываются, даже с маркерами конфликтов. Они остаются в отчёте как `skipped` со своим disposition, чтобы их можно было разрешить вручную из пакета preview. Пути с незакоммиченными локальными правками, включая игнорируемые файлы, пропускаются как `local_edits` вместо перезаписи. Перенаправленные пути (symlink или junction) пропускаются как `unsafe_path`. Пропущенное удаление сохраняет источник как блокер для зависимых записей. Весь план проверяется до любых записей, и каждая применённая строка записывает предлагаемый executable-режим. Назначения отчёта проверяются до изменения checkout.

`upstream-policy.yaml` добавляет второй барьер после текстового слияния. Его упорядоченные правила используют glob относительно репозитория; последнее совпавшее правило побеждает. Disposition `manual`, `generated` и `skip` никогда не записываются, даже когда Git сообщает чистое слияние. Пути `generated` пересобираются из адаптированных источников, а `manual` требуют явного ревью. Правила могут задавать `cost: false`, чтобы не учитывать сгенерированные, медиа и редакторские пути в бюджетах волн, не разрешая их применение. `--policy <file>` выбирает другой manifest.

Каждый совпавший сайт реестра расхождений или маркер `fork(...)` также блокирует автоматическое применение этого файла. Отчёты preview и apply называют ID и причины политики. `--include <glob>` и повторяемый `--exclude <glob>` сужают выбранные пути; они не могут перекрыть пропуск политикой или расхождением. Rename является одной строкой, поэтому оба фильтра видят его источник и назначение: `--exclude` не даёт запустить файл, переехавший из исключённого каталога, а `--include` выбирает строку, чей источник совпал, даже когда запись идёт в назначение. `--dry-run` сообщает те же решения барьеров без записи.

Применение остаётся механическим шагом: затем проверьте семантические значения, алиасы совместимости и происхождение и запустите `rebrand-check`, `verify-wave` и regression-гейты перед записью порта.

### Проверка оставшегося branding

```bash
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --all --strict
python scripts/upstream.py rebrand-check <path>...
```

`rebrand-check` сканирует текст на branding upstream. Областью являются явные пути, `--base` (файлы, изменённые с этой ревизии форки, плюс не игнорируемые неотслеживаемые пути) или `--all` (каждый отслеживаемый файл). Находки несут вид и серьёзность:

- **ошибки** - `path` (путь сохраняет токен branding), `link` (URL) и `reference` (путь import, имя модуля или владелец репозитория проекта upstream). Они ломают ссылки, import и пути, поэтому блокируют: код выхода 1 при любой оставшейся;
- **заметки** - простые упоминания имени upstream в тексте, идентификаторах и прозе. Форк сохраняет их намеренно: значение совместимости `engine: coddy`, движок compaction, client id хаба и ссылки происхождения на issue upstream. Они перечисляются для ревью и блокируют только с `--strict`.

Другие проекты тех же владельцев не являются branding upstream; `EvilFreelancer` и маркетплейс `rpa-skills` остаются. Пути, которые должны продолжать называть проект upstream, полностью пропускаются: реестр и журнал, реестр расхождений в `.cursor/rules/` и `.claude/rules/`, собственные скрипты хелпера, `docs/`, указание `README*` и история `CHANGELOG*`. Это только механический gate; семантические значения и алиасы по-прежнему требуют ревью.

### Планирование guard-тестов

```bash
python scripts/upstream.py verify --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha> --run
```

`verify` превращает ревью расхождений в выполняемый чеклист: один `go test ./internal/forkguard -count=1` для целостности реестра плюс одна команда на каждое затронутое расхождение, запускающая его названные guard-тесты в пакетах сайтов реестра. Расхождение без названных guard-тестов получает набор пакета. Без `--run` отчёт является планом, а `tests_executed` остаётся false.

`--run` выполняет каждую команду и классифицирует её как `passed`, `failed`, `no_tests` или `unavailable`; код выхода 0 только когда каждая команда прошла. Успешный запуск, не нашедший тестов, является `no_tests`, что не является валидацией. Команда не получает и никогда самостоятельно не принимает порт: перед записью запустите полный regression и lint-гейты.

### Проверка всей волны

Подготовленный worktree несёт достаточно сведений о происхождении, чтобы построить план проверки из своего manifest и отчёта scan.

```bash
python scripts/upstream.py --repo <fork-worktree> verify-wave --level guards
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run
python scripts/upstream.py --repo <fork-worktree> verify-wave --level full --run --format json --output verification.json
```

- `guards` запускает целостность реестра и затронутые поведенческие guard-тесты;
- `affected` собирает SPA перед проверкой затронутых пакетов Go с тегами релизной сборки, даже если изменился только код Go. При изменениях интерфейса также запускаются тесты SPA. По необходимости выполняются проверки документации, схемы, Windows, редакторов и скриптов синхронизации с upstream.
  Если волна затрагивает пакет Go, который проект импортирует напрямую из upstream, проверка один раз запускает `make test-imports` для всех таких пакетов на закреплённой ревизии. Эта команда задаёт `GOWORK=off` для своих тестов Go, чтобы локальный файл `go.work` не мог подменить закреплённую версию. Для локальных подпакетов по-прежнему запускаются их собственные тесты Go.
- `full` использует стандартные гейты `make test`, `make lint` и `make docs-check`, сохраняет названные guard-тесты и добавляет применимые проверки профилей. Только прошедший отчёт `full` может закрыть волну.

При запуске `make test` и проверке затронутых пакетов Go строки `[no test files]` допустимы, если хотя бы один пакет прошёл тесты или получил успешный результат из кэша. Если тестов нет ни в одном пакете, проверка возвращает `no_tests`. Для проверок по имени по-прежнему требуется запуск указанных тестов.

Команды guard по умолчанию выводятся из имён тестов реестра. Версионированный `upstream-guards.yaml` может заменить отдельную выведенную команду, когда её настоящий runner, теги сборки или платформа не выводятся.

```yaml
version: 1
guards:
  - id: composer-send-mode
    commands:
      - command: [go, test, ./internal/config, -run, '^TestUIConfigSendModeValidate$', -count=1]
        reason: Exercise the configured shortcut through its real package.
        platforms: [windows, linux]
        timeout_seconds: 600
```

`cwd` указывается относительно репозитория. `platforms` принимает `windows`, `linux` и `darwin`; команда для другой платформы является явно неприменимой `skipped`, а не выполненным тестом. `timeout_seconds` ограничивает выполнение. Команды являются argv-массивами и запускаются напрямую, без оболочки. `failed`, `no_tests`, `unavailable` и `timeout` никогда не считаются успехом. Пустой список guard сохраняет выведенные из реестра значения по умолчанию.

Для `verify-wave` относительные пути `--output` и `--baseline-report` разрешаются внутри проверяемого worktree. Относительные пути `--verification` в `close-wave` используют тот же worktree.

Чтобы отличить регрессию от существующего сбоя, запустите тот же уровень на подготовленной базе форка до правок и сохраните JSON, а после порта сравните с ним.

```bash
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run --format json --output baseline.json
# Port and commit the wave, then:
python scripts/upstream.py --repo <fork-worktree> verify-wave --level affected --run --baseline-report baseline.json --format json --output compared.json
```

Сравнение классифицирует новые, существовавшие ранее и исправленные сбои по команде и cwd. Существовавшие ранее сбои остаются сбоями текущего результата; они никогда не делают полный отчёт пригодным для закрытия.

### Подготовка worktree и patch

```bash
python scripts/upstream.py prepare --wave recovery --from <upstream-base> --to <target> --fork-base HEAD --worktree worktrees/recovery --dry-run
```

Уберите `--dry-run`, чтобы создать новую ветку `codex/upstream-recovery` и worktree. Путь worktree относителен к проверяемому репозиторию, если не абсолютен. Существующие пути или ветки и коллизии путей branding отклоняются до создания. Исходный checkout может быть грязным: проверяется только закоммиченный `--fork-base` (по умолчанию `HEAD`), а локальные правки не копируются и не отбрасываются.

Возвращённый путь `bundle` находится внутри частного каталога Git нового worktree, поэтому отчёты не появляются как изменения исходников. Он содержит `original.patch`, `adapted.patch`, `scan.json`, `scan.md` и `manifest.json` с закреплёнными SHA плюс каталог `preview/` с трёхсторонними входами, кандидатами и отчётами, описанными выше. Manifest включает disposition preview и числа конфликтов. `--dry-run` не вычисляет и не записывает трёхстороннюю пробу. Patch описывают чистый диапазон upstream, включая записанные порты; выбирайте нужные hunk после ревью записей partial/completed. Адаптированный patch механически ребрендирует пути и UTF-8 текст, оставляя двоичные и не UTF-8 payload неизменными с предупреждениями. Это кандидат для ревью, а не семантический порт: исправьте значения совместимости, происхождение и любые адреса репозитория вне явных отображений владельцев до применения.

После ревью выполните `git apply --check <bundle>/adapted.patch` в новом worktree. Адаптированные текстовые patch опускают устаревшие ID blob и не должны использовать `--3way`. Ни один patch не применяется автоматически. Ошибка записи пакета оставляет новый worktree и ветку на месте и сообщает их расположение вместо удаления возможной работы. Применяется обычный жизненный цикл worktree Git; сохраните нужный пакет до удаления worktree.

### Продолжение и закрытие волны

`resume` находит существующий manifest в частном каталоге Git подготовленного worktree и сообщает закреплённый диапазон, предпросмотр, грязное состояние, ожидающие записи реестра и следующие команды. Он не создаёт ветку или worktree и никогда не применяет patch заново.

```bash
python scripts/upstream.py resume --worktree <fork-worktree>
python scripts/upstream.py status --worktree <fork-worktree>
```

После ревью диапазона создайте черновик решений из manifest.

```bash
python scripts/upstream.py --repo <fork-worktree> close-wave --draft reviewed.json
```

Черновик содержит каждый составной и merge-коммит. Merge с двумя родителями получает предложение `skipped`, когда чистый Git-merge его родителей воспроизводит точное дерево и все боковые коммиты принадлежат диапазону. При закрытии хелпер может сгенерировать эту запись, если для каждого бокового коммита есть завершённое решение. Merge с конфликтами или правками только merge проверяйте явно. Любой другой записи нужно завершённое решение.

После коммита порта и получения прошедшего полного отчёта проверки ровно для этого `HEAD` закройте волну.

```bash
python scripts/upstream.py --repo <fork-worktree> close-wave   --decisions reviewed.json --verification verification.json --dry-run
python scripts/upstream.py --repo <fork-worktree> close-wave   --decisions reviewed.json --verification verification.json
```

Закрытие требует чистое отслеживаемое дерево, совпадающие manifest, состояние и диапазон, коммиты доказательств в текущей истории форка и отсутствие решений `partial` или `deferred` в диапазоне. Отчёт проверки должен иметь `result: passed`, `level: full`, текущий `fork_head`, `tracked_tree_verified: true` и только прошедшие или явно неприменимые на платформе команды. Полный запуск проверяет отслеживаемое дерево до и после выполнения команд и требует одинаковый `HEAD` в обеих точках. Неотслеживаемые файлы ревью и отчётов разрешены. Старые отчёты нужно сгенерировать заново, чтобы они включали эту проверку. `close-wave` использует этот отчёт.

Цель волны должна иметь точный тег или быть закреплённой в состоянии целью, чей тег содержится в самом состоянии. Какая бы ветка ни называла тег, `close-wave` разрешает его через Git и отказывается записывать тег checkpoint, которому не отвечает коммит, поэтому цель волны без тега отказывается закрываться, не меняя оба файла. Документ состояния проверяется до любой записи. Бюджеты стоимости делают разрез на любом безопасном checkpoint, поэтому перед закрытием пометьте тегом checkpoint, на котором заканчивается волна.

Сначала записывается реестр, затем checkpoint состояния. Если запись состояния не удалась, checkpoint намеренно остаётся позади; ошибка сообщает об этом, чтобы оператор исправил состояние и закрыл волну снова, а не объявлял ложное завершение. `--update` нужен для замены существующего другого решения. `--fork-commit` может прикрепить доказательство результата к автоматически созданным записям избыточных merge.

### Запись проверенного результата

```bash
python scripts/upstream.py record --upstream-commit <source> --status adapted --fork-commit <result> --reason "Kept fork continuation behavior" --dry-run
python scripts/upstream.py record --batch reviewed.json --dry-run
```

Уберите `--dry-run`, чтобы обновить существующий реестр. Refs разрешаются в полные SHA; каждый коммит форка должен быть предком `HEAD` проверяемого checkout. Повторяйте `--fork-commit` для нескольких коммитов результата и `--remaining` для отдельных незавершённых пунктов. `--update` требуется для замены другой существующей записи и предоставляет всё заменяющее решение. Идентичная запись ничего не делает. Существование коммита и ancestry не доказывают семантическую правильность.

`--batch` принимает JSON-массив тех же записей (`upstream_sha`, `status`, `fork_commits`, `reason`, `remaining`) и записывает их одной атомарной записью, что нужно диапазону из нескольких сотен коммитов. Batch является все-или-ничего: неправильная запись, повторяющийся `upstream_sha` или решение, противоречащее существующей записи (без `--update`), отклоняет весь файл и оставляет реестр нетронутым.

Реестр должен быть обычным файлом внутри проверяемого репозитория. Запись использует эксклюзивный `<ledger>.lock`, временный файл в том же каталоге и атомарную замену; неправильный ввод или существующий lock оставляет реестр нетронутым. Одновременные правки, обнаруженные до замены, отклоняются. Удаляйте устаревший lock только после подтверждения, что его писатель больше не работает. YAML сериализуется заново, поэтому форматирование и комментарии могут измениться; верхнеуровневые заметки и другие записи остаются. `--dry-run` не блокирует и не пишет. Если worktree ещё не содержит хелпер, вызовите его из исходного checkout с `--repo <worktree>`.

Скил репозитория [upstream-port](../../../.claude/skills/upstream-port/SKILL.md) направляет ручной процесс и ссылается на существующие правила Cursor. Скил [upstream-review](../../../.claude/skills/upstream-review/SKILL.md) аудирует исходные изменения upstream против реализации форка и доказательств реестра. Агентов, которые не обнаруживают `.claude/skills`, можно попросить прочитать этот файл явно. Запустите офлайн-интеграционный набор хелпера.

```bash
python -m unittest discover -s scripts -p "test_upstream*.py"
```

[Upstream helper workflow](../../../.github/workflows/upstream-helper.yaml) запускает этот набор на Linux и Windows с Python 3.10 при изменении исходников хелпера.

Регрессии prompt-cache запускаются отдельно через `make test-cache`; benchmark контекста и времени - через `make test-perf`.

## Релизные бинарники (CI)

На каждом git-теге SemVer **`X.Y.Z`**, находящемся на **`main`**, workflow [**Release binaries**](../../../.github/workflows/release-binaries.yaml) (отдельный от Docker CI) загружает архивы и пакеты в соответствующий **GitHub Release**.

На Windows workflow извлекает оба EXE из ZIP-архивов релиза и упаковывает их в MSI. При повторном выпуске старого тега без исходников MSI сохраняются оба ZIP-архива.

| Файл | Платформа |
|---------|----------|
| **`foxxycode_X.Y.Z_linux_amd64.tar.gz`** | Linux x86_64 |
| **`foxxycode_X.Y.Z_linux_arm64.tar.gz`** | Linux arm64 |
| **`foxxycode_X.Y.Z_linux_amd64.deb`**, **`foxxycode_X.Y.Z_linux_arm64.deb`** и соответствующие файлы **`.rpm`** | Пакеты Linux для x86_64 и arm64 |
| **`foxxycode_X.Y.Z_android_arm64.tar.gz`**, **`foxxycode_X.Y.Z_android_amd64.tar.gz`** | Android arm64 и x86_64 под Termux (см. [выше](#android-termux)) |
| **`foxxycode_X.Y.Z_windows_amd64.zip`** | Windows x86_64 (**`foxxycode.exe`**) |
| **`foxxycode_X.Y.Z_darwin_amd64.tar.gz`** | macOS Intel |
| **`foxxycode_X.Y.Z_darwin_arm64.tar.gz`** | macOS Apple Silicon |
| **`foxxycode.rb`** | Homebrew cask, собранный из архивов macOS |
| **`foxxycode-desktop_X.Y.Z_windows_amd64.zip`** | Оболочка desktop Windows на WebView2 |
| **`foxxycode-desktop_X.Y.Z_windows_amd64.msi`** | Установщик CLI и настольного приложения для текущего пользователя Windows x64 |
| **`SHA256SUMS`** | Контрольные суммы архивов CLI и настольного приложения, установщика MSI и пакетов Linux. Cask хранит контрольные суммы macOS отдельно |

Теги соответствуют полному набору возможностей: **`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`cli`**, **`browser`**, **`gateway`**, **`swarm`**. Ручной запуск после существования тега:

```bash
gh workflow run "Release binaries" --ref X.Y.Z -f tag=X.Y.Z
```

## Сканирование AppSec

**`make security`** запускает security gate проекта над checkout: trivy (уязвимости зависимостей, секреты; misconfig только отчёт), semgrep (SAST) и govulncheck (уязвимости Go, до которых доходит код, включая стандартную библиотеку закреплённого toolchain), - с теми же версиями и порогами, которые workflow [**Security scan**](../../../.github/workflows/security.yaml) использует на pull request. **`make sec-report`** сканирует без сбоя на находках. Отчёты попадают в **`dist/security/`**. Раннер, параметры gate и triage описаны в [Сканировании AppSec](security-scanning.md).

## **`go install` из клона**

Выполните команду в корне клона. Установка по версии через `@latest` несовместима с директивой `replace` в `go.mod`.

```bash
go install ./cmd/foxxycode
```

Это компилирует то, что по умолчанию делает модуль, **без** ваших локальных **`TAGS`**. Для известного набора возможностей (HTTP, UI, scheduler, memory) используйте **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`** (или **`go build -tags=...`**, как выше).

<!-- docsgen:source sha256=b3997cffd1daf2df -->
