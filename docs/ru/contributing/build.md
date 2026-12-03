# Сборка FoxxyCode из исходников

Эта страница является подробным справочником локальных сборок. Краткая версия находится в разделе [Установка](../../../README.en.md#install) корневого **README**.

## Необходимые компоненты

- **Go** - **1.26** или новее, строка `go` в [`go.mod`](../../../go.mod). Соседняя строка `toolchain` (сейчас **`go1.26.11`**) - самый старый релиз, которым собирается любая сборка: CI и архивы релизов собирают именно им, а при стандартном `GOTOOLCHAIN=auto` более старый локальный `go` скачивает его при первом использовании. Более новый локальный Go или более новый patch в образе `golang:1.26`, с которого начинается Dockerfile, собирает сам собой, что только добавляет исправления. Повышайте его, когда patch-релиз Go исправляет уязвимость, до которой доходит код: `go mod edit -toolchain=go1.26.N` (см. [Сканирование AppSec](security-scanning.md#инструментарий-go)).
- **Git** - Makefile встраивает строку версии из тегов или `git describe`, когда они доступны.
- **Node.js и npm** - необходимы при сборке с **`http`** и **`ui`**, потому что Makefile запускает **`ui-build`** (см. [`Makefile`](../../../Makefile)) для создания ресурсов, которые подхватывает **`go:embed`**, а также для **`make test`** и **`make lint`**, запускающих vitest-набор SPA и проверку TypeScript.

Дополнительно:

- **`golangci-lint` v2.x** (собранный Go **1.26** или новее) - для **`make lint`**, который выполняет один проход без тегов и по одному для каждого дополнительного тега (**`cli`**, **`browser`**, **`gateway`**, **`swarm`**, **`http,scheduler,memory,gateway,swarm`**); **`make lint-ui`** добавляет проход встроенной SPA, а **`make lint-windows`** - Windows. CI устанавливает закреплённую версию через **`go install`** и вызывает те же цели, поэтому локальное и CI-покрытие не расходятся.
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

**Пресеты тегов:** **`lean`** (без тегов), **`full`** (`http ui scheduler memory cli browser gateway` - набор, поставляемый архивами релизов CLI, совпадающий с **`FULL_TAGS`** **`Makefile`**), **`gateway`** (как full, но только адаптер Telegram через **`gateway.telegram`**), **`desktop`** (заменяет на **`desktop`**). Пользовательские теги: **`--tags http,scheduler`** (через запятую; **`ui`** требует **`http`**).

Выполните **`python scripts/build.py --help`** для полного списка флагов (описания на русском).

Соберите с **`memory`**, чтобы связать долговременную память (`external/memory`). Включите поведение во время выполнения через **`memory.enable`** в конфигурации (см. [`external/memory/README.md`](../../../external/memory/README.md)).

**HTTP gateway**, **встроенная SPA**, **планировщик** и **память** управляются build-тегами Go. Для одного бинарника, соответствующего стандартному образу **Docker** и включающего каждую дополнительную возможность:

```bash
make build TAGS="http ui scheduler memory cli browser gateway"
```

Результат: **`build/foxxycode`**.

Эквивалентный **`go build`** (после `ui-build` при использовании **`ui`**, или используйте **`make build`**, который автоматически запускает **`ui-build`**, когда **`TAGS`** содержит и **`http`**, и **`ui`**):

```bash
make ui-build   # only when using -tags=...,ui,... with http; Makefile runs this for you on `make build`
VERSION="$(make -s print-version)"
go build -tags=http,ui,scheduler,memory,cli,browser,gateway \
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

**`make test-race`** запускает race detector над каждым Go-тегом кроме UI за один проход. CI запускает его на pull request; тег UI только встраивает уже собранную SPA.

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

**Ручной smoke:** удалите **`%USERPROFILE%\.foxxycode\config.yaml`**, запустите **`build\foxxycode-desktop.exe`**, завершите onboarding, перезапустите и подтвердите, что modal остаётся закрытым.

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

**`scripts/build-homebrew-cask.sh`** заполняет **`packaging/homebrew/foxxycode.rb.tmpl`** версией и SHA-256 обоих архивов macOS, записывая **`dist/foxxycode.rb`**. Он берёт эти архивы из **`DIST_DIR`**, когда они там есть (что верно для задания релиза сразу после кросс-компиляции), а иначе скачивает их из GitHub-релиза: cask закрепляет checksums, поэтому его можно рендерить только для версии, чьи архивы существуют.

Установите отрендеренный файл для проверки.

```bash
brew install --cask dist/foxxycode.rb
```

Cask связывает **`foxxycode`**, **`foxxycode.1`** и оба скрипта completion, поэтому архивы релиза **`darwin`** и **`linux`** несут эти файлы рядом с бинарником. Он рекомендует **`tmux`** в своих **`caveats`** вместо объявления: у **`depends_on`** cask нет необязательной формы, а FoxxyCode работает без tmux, поэтому cask называет его и ничего не устанавливает. Каждый релиз публикует **`foxxycode.rb`** как артефакт, а **`brew install --cask <url>`** устанавливает из него.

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

Для свежего запуска Go без повторного использования результатов тестов:

```bash
go test -count=1 "-tags=http,ui,scheduler,memory,cli,browser,gateway,swarm" ./...
```

Сначала соберите встроенную SPA (`make ui-build`); `make test` также запускает набор UI.

## Подготовка порта upstream

Хелпер репозитория [scripts/upstream.py](../../../scripts/upstream.py) инвентаризирует изменения coddy-agent перед ручным портом в FoxxyCode. Ему нужны Python 3.10+, Git и PyYAML для чтения реестра портов. Установите зависимость через `python -m pip install -r scripts/requirements-upstream.txt`. Запускайте его из корня репозитория; используйте `--repo <checkout>` перед подкомандой для проверки другого checkout.

```bash
python scripts/upstream.py scan --from <upstream-base-sha> --to <upstream-target-sha>
python scripts/upstream.py preview --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py wave --from <upstream-base-sha> --to <upstream-target-sha>
python scripts/upstream.py overlap --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD
python scripts/upstream.py apply --from <upstream-base-sha> --to <upstream-target-sha> --fork-base HEAD --dry-run
python scripts/upstream.py check --base <fork-base-sha>
python scripts/upstream.py rebrand-check --base <fork-base-sha>
python scripts/upstream.py verify --base <fork-base-sha>
python scripts/upstream.py ledger-check
```

Получайте upstream явно перед сканированием remote ref. `scan`, `wave`, `overlap`, `check`, `rebrand-check`, `verify` и `ledger-check` являются read-only, кроме необязательного отчёта. `preview` также может записать явно запрошенный пакет артефактов, `apply` пишет рабочую копию, а `verify --run` выполняет `go test`. Хелпер никогда не получает, не ставит в stage, не коммитит и не пушит. `scan` требует явного диапазона предков и записывает полные ID коммитов. Его список кандидатов включает merge-коммиты (diff first-parent), поэтому связанные записи могут перекрываться. Он сохраняет пути, затронутые промежуточными коммитами, даже если более поздний коммит их отменяет, и включает старый и новый пути для переименований.

`check` сравнивает базу форка с рабочей копией, включая staged-изменения и не игнорируемые неотслеживаемые пути. Обе команды сообщают совпадающие записи реестра расхождений, названные guard-тесты и последующие проверки. Проверщик также читает реестр базы и исходные маркеры, поэтому удаление guard во время порта не скрывает требование ревью. Отчёты отображают `coddy` в `foxxycode`, `Coddy` в `FoxxyCode` и `CODDY` в `FOXXYCODE` в именах каталогов и файлов, проверяя и исходный, и отображённый пути на защищённое поведение. Например, `cmd/coddy/main.go` проверяется против `cmd/foxxycode/main.go`. JSON предоставляет `path_mappings`, `fork_files` и правила замены `branding`.

Применяйте тот же ребрендинг к импортированному коду: идентификаторы, import, строковые литералы, префиксы окружения, имена CLI и маршруты с соответствующими ссылками, тестами и документацией. Сохраняйте происхождение upstream и явные контракты совместимости; изменения владельца модуля/репозитория должны использовать фактические адреса форка. Хелпер сообщает отображения без перезаписи файлов. Другие переименования, коллизии отображений и косвенные зависимости проверяются вручную. Чистый отчёт не доказывает сохранение поведения форка.

Добавьте `--format json` для машинно-читаемого вывода или `--output <new-file>` read-only команде для записи UTF-8 отчёта. Существующие выходные файлы никогда не перезаписываются. Код выхода 0 означает, что отчёт создан, а не что проверки прошли; ошибки ввода, Git и вывода возвращают 2. Отчёты явно указывают, что тесты не выполнялись.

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

`scan` сохраняет все коммиты для ревью и добавляет их статус `port`. JSON также предоставляет `pending_commits` (SHA unreviewed/partial/deferred в диапазоне) и `backlog` (все записи partial/deferred вне его, чья релевантность цели должна проверяться вручную). Отчёты файлов и расхождений по-прежнему покрывают весь диапазон, включая записанные порты. `check` также показывает открытый backlog.

`--ledger <file>` выбирает реестр относительно проверяемого репозитория. Отсутствующий реестр по умолчанию допускается scan/check; отсутствующий явный реестр или отсутствующий реестр для `ledger-check` является ошибкой. `ledger-check` проверяет только YAML и структуру записей: он не получает и не проверяет существование коммитов, ancestry или поведение. Редактируйте реестр после проверки порта, затем запускайте валидатор. Хелпер никогда автоматически не продвигает checkpoint синхронизации.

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
python scripts/upstream.py wave --from 1.2.27 --to 1.3.0 --max-commits 60 --max-tags 5
```

Диапазон из нескольких сотен коммитов непригоден для ревью как один чистый patch. `wave` разрезает `--from..--to` на последовательные волны, заканчивающиеся на границах тегов релизов upstream, поэтому каждую волну можно представить как один checkpoint. Волна закрывается на теге после достижения `--max-commits` или покрытия `--max-tags`; участок без тегов разрезается после двукратного бюджета коммитов, и отчёт сообщает об этом. `to` одной волны является `from` следующей, поэтому план покрывает диапазон ровно один раз. Точки разреза остаются на first-parent истории цели после базы диапазона, а коммиты объединённой ветки остаются с merge-checkpoint. Теги побочной ветки не разделяют эту группу, поэтому каждый сообщённый диапазон можно напрямую передать `preview`.

Каждая волна сообщает свои теги, число коммитов и merge, число изменённых файлов, записи реестра расхождений, которых она касается, и сколько коммитов реестр ещё не проверил. `pull_requests` группирует коммиты `Merge pull request #N` с их составными коммитами, что явно показывает перекрытие merge и его ветки: не портируйте оба. План является только помощью планирования; он ничего не получает, не применяет, не записывает и не проверяет.

### Сравнение с форком

```bash
python scripts/upstream.py overlap --from 1.2.27 --to 1.3.0 --fork-base HEAD
```

`overlap` отвечает на один вопрос для каждого изменённого файла: форк уже совпадает с нормализованной целью upstream? Он сравнивает только содержимое без слияния и сообщает `identical` (уже портировано), `mode_only`, `differs`, `absent` (нет аналога в форке), `remains_in_fork` (upstream удалил, форк сохранил), `already_absent` и неопределённые dispositions `binary`, `non_utf8` и `special_entry`. Пути отображаются теми же правилами branding, что `preview`, а текст upstream ребрендируется, тогда как текст форка получает только нормализацию окончаний строк.

`identical` означает совпадение байтов после механической нормализации, а не проверенный порт. Используйте его, чтобы убрать уже поглощённые файлы из списка ревью, а не как доказательство.

### Применение чистых слияний

```bash
python scripts/upstream.py apply --from 1.2.27 --to 1.3.0 --fork-base HEAD --dry-run
```

`apply` выполняет ту же трёхстороннюю пробу, что `preview`, и записывает в рабочую копию только чистые dispositions: `clean`, `add_clean`, `delete_clean` и `add_add_equal`. Rename записывается в целевой путь, а старый путь форка удаляется. Ничего не ставится в stage, не коммитится и не пушится; `git status` показывает результат для ревью, а `--dry-run` сообщает тот же план без изменения checkout. `--fork-base` должен разрешаться в `HEAD` текущего checkout; для применения к другой ревизии форка используйте отдельный worktree. Удаления и источники rename удаляются до записи назначений, позволяя чистые переходы файл/каталог.

Конфликтующие и структурные строки никогда не записываются, даже с маркерами конфликтов. Они остаются в отчёте как `skipped` со своим disposition, чтобы их можно было разрешить вручную из пакета preview. Пути с незакоммиченными локальными правками, включая игнорируемые файлы, пропускаются как `local_edits` вместо перезаписи. Перенаправленные пути (symlink или junction) пропускаются как `unsafe_path`. Пропущенное удаление сохраняет источник как блокер для зависимых записей. Весь план проверяется до любых записей, и каждая применённая строка записывает предлагаемый executable-режим. Назначения отчёта проверяются до изменения checkout.

Применение остаётся механическим шагом: затем проверьте семантические значения, алиасы совместимости и происхождение и запустите `rebrand-check`, `verify` и regression-гейты перед записью порта.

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

### Подготовка worktree и patch

```bash
python scripts/upstream.py prepare --wave recovery --from <upstream-base> --to <target> --fork-base HEAD --worktree worktrees/recovery --dry-run
```

Уберите `--dry-run`, чтобы создать новую ветку `codex/upstream-recovery` и worktree. Путь worktree относителен к проверяемому репозиторию, если не абсолютен. Существующие пути или ветки и коллизии путей branding отклоняются до создания. Исходный checkout может быть грязным: проверяется только закоммиченный `--fork-base` (по умолчанию `HEAD`), а локальные правки не копируются и не отбрасываются.

Возвращённый путь `bundle` находится внутри частного каталога Git нового worktree, поэтому отчёты не появляются как изменения исходников. Он содержит `original.patch`, `adapted.patch`, `scan.json`, `scan.md` и `manifest.json` с закреплёнными SHA плюс каталог `preview/` с трёхсторонними входами, кандидатами и отчётами, описанными выше. Manifest включает disposition preview и числа конфликтов. `--dry-run` не вычисляет и не записывает трёхстороннюю пробу. Patch описывают чистый диапазон upstream, включая записанные порты; выбирайте нужные hunk после ревью записей partial/completed. Адаптированный patch механически ребрендирует пути и UTF-8 текст, оставляя двоичные и не UTF-8 payload неизменными с предупреждениями. Это кандидат для ревью, а не семантический порт: исправьте значения совместимости, происхождение и любые адреса репозитория вне явных отображений владельцев до применения.

После ревью выполните `git apply --check <bundle>/adapted.patch` в новом worktree. Адаптированные текстовые patch опускают устаревшие ID blob и не должны использовать `--3way`. Ни один patch не применяется автоматически. Ошибка записи пакета оставляет новый worktree и ветку на месте и сообщает их расположение вместо удаления возможной работы. Применяется обычный жизненный цикл worktree Git; сохраните нужный пакет до удаления worktree.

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

**`make test`** - express-запуск: всё дерево один раз с каждым дополнительным модулем (**`http,ui,scheduler,memory,cli,browser,gateway,swarm`**). **`make test-matrix`** проходит каждую комбинацию (список **`TEST_TAG_SETS`** в [`Makefile`](../../../Makefile)); CI запускает эту матрицу на каждом pull request, по заданию на комбинацию. Задание `cli` также запускает собранный бинарник и управляет консолью через настоящий pty (`examples/cli/cli_e2e_startup.py`), а задание **Telegram stand (tgfake)** запускает Telegram-бота против релизного бинарника [tgfake](tgfake.md) (`examples/gateway/tg_e2e_offline.sh`). Задание **Docker image** собирает runtime-образ для **`linux/amd64`** и **`linux/arm64`**, платформ, которые пушит релиз, и проверяет, что каждый вариант несёт бинарник собственной платформы (**`make check-image`**, см. [Проверку платформ образа](../getting-started/docker.md#проверка-платформ-образа)). **`make test-race`** запускает всё дерево под Go race detector с каждым тегом кроме `ui`; CI запускает его на каждом pull request в задании **Race detector**, а `GOFLAGS=-count=3 make test-race` повторяет каждый тест локально для редко проявляющейся гонки. Две группы можно запускать отдельно: **`make test-cache`** - группа prompt-cache (спецификации `features/prompt_cache_*.feature` и тесты `TestPromptCache*`, часть `make test`: что каждый запрос отправляет провайдеру, сохраняется побайтово между сессиями), а **`make test-perf`** - группа производительности (benchmark файлов `perf_test.go`, никогда не часть `make test`: время работы, повторяемой ходом, и контекст, который сессия над собственными правилами этого репозитория стоит, как `system-tokens`, `request-tokens` и `duplicate-rules`).

[Upstream helper workflow](../../../.github/workflows/upstream-helper.yaml) запускает этот набор на Linux и Windows с Python 3.10 при изменении исходников хелпера.

Регрессии prompt-cache запускаются отдельно через `make test-cache`; benchmark контекста и времени - через `make test-perf`.

## Релизные бинарники (CI)

На каждом git-теге SemVer **`X.Y.Z`**, находящемся на **`main`**, workflow [**Release binaries**](../../../.github/workflows/release-binaries.yaml) (отдельный от Docker CI) загружает архивы в соответствующий **GitHub Release**.

| Архив | Платформа |
|---------|----------|
| **`foxxycode_X.Y.Z_linux_amd64.tar.gz`** | Linux x86_64 |
| **`foxxycode_X.Y.Z_linux_arm64.tar.gz`** | Linux arm64 |
| **`foxxycode_X.Y.Z_android_arm64.tar.gz`**, **`foxxycode_X.Y.Z_android_amd64.tar.gz`** | Android arm64 и x86_64 под Termux (см. [выше](#android-termux)) |
| **`foxxycode_X.Y.Z_windows_amd64.zip`** | Windows x86_64 (**`foxxycode.exe`**) |
| **`foxxycode_X.Y.Z_darwin_amd64.tar.gz`** | macOS Intel |
| **`foxxycode_X.Y.Z_darwin_arm64.tar.gz`** | macOS Apple Silicon |
| **`SHA256SUMS`** | Checksums для архивов выше |

Теги соответствуют полному набору возможностей: **`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`cli`**, **`browser`**, **`gateway`**. Ручной запуск после существования тега:

```bash
gh workflow run "Release binaries" --ref X.Y.Z -f tag=X.Y.Z
```

## Сканирование AppSec

**`make security`** запускает security gate проекта над checkout: trivy (уязвимости зависимостей, секреты; misconfig только отчёт), semgrep (SAST) и govulncheck (уязвимости Go, до которых доходит код, включая стандартную библиотеку закреплённого toolchain), - с теми же версиями и порогами, которые workflow [**Security scan**](../../../.github/workflows/security.yaml) использует на pull request. **`make sec-report`** сканирует без сбоя на находках. Отчёты попадают в **`dist/security/`**. Раннер, параметры gate и triage описаны в [Сканировании AppSec](security-scanning.md).

## **`go install` из upstream**

```bash
go install github.com/hijera/foxxycode-agent/cmd/foxxycode@latest
```

Это компилирует то, что по умолчанию делает модуль, **без** ваших локальных **`TAGS`**. Для известного набора возможностей (HTTP, UI, scheduler, memory) клонируйте репозиторий и используйте **`make build TAGS="http ui scheduler memory cli browser gateway swarm"`** (или **`go build -tags=...`**, как выше).

<!-- docsgen:source sha256=1ca1f4e24d5f5141 -->
