# Встраивание UI в плагин IntelliJ / PhpStorm (JCEF)

Веб-интерфейс foxxycode-agent рассчитан на работу внутри JCEF (браузера Chromium, встроенного в IDE JetBrains) как часть плагина IntelliJ IDEA / PhpStorm.

## Поддерживаемая базовая версия браузера

| Компонент | Версия |
| --- | --- |
| Минимальная IDE | PhpStorm / IntelliJ IDEA **2022.3.3** |
| JetBrains Runtime | JBR 17.0.6 |
| JCEF | 104.5.2 |
| **Chromium** | **104** |

Сборка frontend нацелена на Chromium 104 (`build.target` / `build.cssTarget` в `external/ui/vite.config.ts`). Базовую версию обеспечивают два шага сборки.

- `external/ui/postcss-resolve-color-mix.mjs` - вычисляет каждый `color-mix()` (Chromium 111+) в заранее рассчитанные значения для каждой темы во время сборки; неразрешимые выражения останавливают сборку.
- `external/ui/scripts-check-chromium104.mjs` - сканирует собранный `dist/styles.css` и каждый JavaScript-файл в `dist/`, включая lazy-чанки рендереров и их зависимости, на возможности CSS/JS новее Chromium 104 и при находках останавливает `npm run build:go`. Отдельный запуск: `npm --prefix external/ui run check:compat`.

`external/ui/src/compat/chromium104Dependencies.ts` адаптирует во время сборки два вызова зависимостей рендерера: группировка грамматики Chevrotain использует локальную map с null prototype, а санитайзер URL проверяет адрес через конструктор `URL` и catch. Это сохраняет Mermaid 12 и текущий санитайзер без page-wide полифиллов. DOMPurify и KaTeX переопределены согласованно по всему дереву зависимостей, чтобы lazy-рендереры тоже использовали исправленные версии. Обновления зависимостей должны проходить рекурсивное сканирование совместимости и настоящий рендеринг Chromium 104.

Правило для участников: не используйте в поставляемом UI возможности CSS или JS новее Chromium 104 (подробности в `.claude/rules/ui-spa.md`). В частности, запрещены `:has()`, `oklch()`/`oklab()`, `@container`, нативная вложенность CSS, `Array.prototype.toSorted`, `Promise.withResolvers`, `URL.canParse`. Единицы `dvh`/`svh` разрешены только с предшествующим `vh` fallback для того же свойства.

Runtime API также должны работать на нижней границе build-222 плагина (sandbox использует IDEA 2022.2.1). Пробы доступности remote используют `AbortController` с очищаемым таймером вместо предположения, что существует `AbortSignal.timeout`: иначе работающий remote будет показан недоступным в JCEF. Баннер активного окружения и меню окружения используют одну ограниченную по времени пробу.

Хелпер темы Remote Robot ставит изменение Look and Feel в очередь через `invokeLater` и `ModalityState.NON_MODAL`. Одного нахождения на EDT недостаточно для безопасной записи: прямое изменение схемы редактора в callback Robot вызывает `TransactionGuard: Write-unsafe context`. Постоянный UI-набор проверяет, что переключение обеих тем не добавляет таких ошибок в `idea.log`.

Задача `uiTest` передаёт вычисленный домашний каталог backend sandbox через `foxxycode.uitest.home`. Фикстуры сессий используют этот путь вместо предполагаемого `build/uitest-foxxycode-home`, поэтому перенос каталога сборки Gradle в ASCII-путь Windows незаметно не подставляет другое хранилище сессий. Сценарий истории проверяет, что старые чаты в обычной папке остаются в списке при переключении сессий и перезагрузке страницы, а сохранённый фильтр только архива остаётся видимым и сбрасывается для восстановления чатов. Фикстуры транскрипта включают сохранённые метки времени инструментов, поэтому размещение длительности проверяется на настоящей длительности.

`ArtifactMenuUiTest` проверяет действия файлов вне обрезки thumbnail при узкой и широкой панели, включая Escape и изменение размера с открытым меню.

## Зависимость от JCEF (IDE 2026.2 и новее)

Начиная с build 262 (IDE 2026.2) `com.intellij.ui.jcef.*` больше не входит в ядро платформы: он поставляется как bundled-плагин **Web Browser (JCEF)** с id `com.intellij.modules.jcef`, а его классы доступны только зависящим от него плагинам. Плагин, объявляющий только `com.intellij.modules.platform`, всё ещё устанавливается, но первый класс с типом JCEF в сигнатурах падает с `NoClassDefFoundError: com/intellij/ui/jcef/JBCefBrowser`, а tool window остаётся пустым.

Зависимость должна быть **optional**, потому что в IDE до 2025.3.1 такого плагина нет и они отклонили бы обязательный. IntelliJ принимает optional `<depends>` только с именем descriptor, поэтому плагин поставляет пустой descriptor.

```xml
<depends optional="true" config-file="foxxycode-jcef.xml">com.intellij.modules.jcef</depends>
```

Это покрывает плагин на каждой поддерживаемой IDE, но не пользователя, который отключил Web Browser (JCEF). `JcefSupport.isAvailable()` (в `editors/intellij`) разрешает классы JCEF по имени без связывания с типом JCEF, а фабрика tool window при их отсутствии показывает сообщение вместо панели браузера. `TestPluginDescriptorDependsOnJcefOptionally` и `TestToolWindowFactoryGuardsJcef` в `editors/intellij/plugin_build_test.go` закрепляют оба поведения.

## Передача UI в JCEF

Запустите HTTP-сервер агента и направьте на него `JBCefBrowser`.

```text
http://127.0.0.1:<port>/
```

Используйте `127.0.0.1` (или `localhost`): UI вызывает `crypto.randomUUID()`, которому нужен доверенный origin. Loopback HTTP подходит, а обычный HTTP на другом хосте - нет.

Перед основным POST композера SPA ожидает необязательную функцию хоста
`window.foxxycodeBeforeSend(snapshotId)` не дольше 2,5 секунды, поэтому отправка не блокируется.
Реализация IntelliJ отправляет `/foxxycode/ide/editor-state` с `workspace`, `snapshotId`, `openFiles`,
`activeFile`, необязательным `selection` и `buffers` (`path`, `text`, `dirty`;
8 КиБ на буфер, 8 буферов, 32 КиБ всего). Только отправка, чей `metadata.ideSnapshotId` совпадает
со снимком, атомарно забирает текст буферов один раз. JCEF query создаётся один раз для переиспользуемого браузера, а обработчик проверяет
текущий backend, поэтому переключение Coddy → FoxxyCode сохраняет хук. Coddy завершает его сразу
без POST, поскольку у него нет маршрута editor-state.

## Интеграция темы

В UI встроены 7 тем: `dark` (по умолчанию), `light`, `midnight`, `solarized-dark`, `monokai`, `nord`, `rose-pine`. Активная тема - атрибут `data-theme` на `<html>`, сохраняемый в cookie `foxxycode_ui_theme`.

JCEF не передаёт look-and-feel IDE в `prefers-color-scheme`, поэтому плагин управляет темой явно через два механизма.

### 1. Query-параметр `?theme=` (начальная загрузка до первой отрисовки)

```text
http://127.0.0.1:<port>/?theme=dark
http://127.0.0.1:<port>/?theme=light#/s/<sessionId>
```

Принимаются любые из 7 id тем. Приоритет: query-параметр > cookie > значение по умолчанию (`dark`). Правильное значение применяется до первой отрисовки (без вспышки) и записывается в cookie, поэтому следующие загрузки без параметра сохраняют тему.

Сохранение cookie внутри JCEF зависит от конфигурации client/cache плагина, поэтому **всегда передавайте `?theme=` при загрузке** и используйте JS API ниже для переключения в реальном времени; UI сохранит тему даже без постоянных cookie.

### 2. JS API `window.foxxycodeUi` (переключение в реальном времени)

Регистрируется SPA при запуске (`external/ui/src/ui/theme/foxxycodeUiApi.ts`).

```ts
window.foxxycodeUi: {
  version: 1;
  setTheme(theme: string): boolean;   // applies + persists; false on unknown ids
  getTheme(): string;                 // currently applied theme id
  getThemes(): string[];              // all valid ids, display order
  onThemeChange(cb: (theme: string) => void): () => void; // returns unsubscribe
  setLocale(locale: string): boolean; // "en" | "ru"; applies + persists; false on unknown ids
  getLocale(): string;                // currently applied locale id
  onLocaleChange(cb: (locale: string) => void): () => void; // returns unsubscribe
}
```

`setTheme` проходит тот же путь, что выбор темы в UI: обновляет `data-theme`, `color-scheme`, cookie, и каждый подписанный компонент React перерисовывается.

`setLocale` обновляет `<html lang>`, cookie `foxxycode_ui_lang` и перерисовывает каждый компонент, использующий i18n provider (тот же путь живого обновления, что выбор языка в **Settings → Appearance** в SPA). Выбор в Appearance дополнительно сохраняет `ui.locale` в конфигурации backend; после cookie-only изменения через `setLocale` следующий запуск может снова применить настроенную локаль.

## Язык UI (`?lang=` и `setLocale`)

Поддерживаемые локали SPA: `en` (по умолчанию), `ru`. Активная локаль - атрибут `lang` на `<html>`, сохраняемый в cookie `foxxycode_ui_lang`.

**Единый источник истины:** язык UI хранится один раз в конфигурации backend (`ui.locale` в `config.yaml`, значения `""` = auto, `"en"`, `"ru"`) и редактируется только в одном месте - выборе языка **Settings → Appearance** в SPA под сеткой тем. У плагинов IntelliJ и VS Code больше нет собственной настройки языка; они читают `ui.locale` из backend и следуют изменениям из SPA в реальном времени.

### 1. Query-параметр `?lang=` (начальная загрузка до первой отрисовки)

```text
http://127.0.0.1:<port>/?theme=dark&lang=ru&embed=intellij
```

Приоритет: query-параметр > cookie > значение по умолчанию (`en`). Правильное значение применяется до первой отрисовки и записывается в cookie.

При запуске сервера плагин читает `GET /foxxycode/config`, получает `ui.locale` и вычисляет значение `?lang=`: явное `en`/`ru` из конфигурации, иначе значение хоста по умолчанию (`Locale.getDefault()`, русский, если язык JVM по умолчанию `ru`). Передача `?lang=` при загрузке согласует первую отрисовку SPA и обрамление плагина даже в auto-режиме: URL-параметр намеренно имеет приоритет над cookie SPA, а собственный picker SPA всё равно показывает "Auto", потому что рисует значение конфигурации, а не активную локаль.

### 2. Переключение в реальном времени в обе стороны

- **Плагин → SPA:** когда локаль плагина меняется (перечитывание конфигурации при перезапуске или изменение, переданное из SPA), после каждой загрузки страницы он вставляет `window.foxxycodeUi.setLocale('<en|ru>')`. SPA обновляется без полной перезагрузки.
- **SPA → плагин:** когда пользователь меняет язык в **Settings → Appearance**, SPA уведомляет хост. В JCEF плагин подписывается через `window.foxxycodeUi.onLocaleChange(...)`, связанную с `JBCefJSQuery`; callback принимает новую локаль и публикует `FoxxyCodeLanguageListener.TOPIC`, чтобы toolbar и панели статуса/ошибок обновили локализацию. (В webview VS Code, где SPA работает в cross-origin iframe, SPA отправляет тот же payload через `window.parent.postMessage`, см. ниже.)

`setLocale` ничего не делает при неизменной локали (и не уведомляет слушателей), поэтому круг плагин→SPA→плагин не зацикливается.

**Контракт VS Code postMessage** - SPA (`embedLocaleBridge.ts`) отправляет обёртке webview, которая пересылает extension host.

```jsonc
{ "type": "foxxycode:locale", "locale": "en" | "ru" }
```

### Пример Kotlin (мост темы и локали)

```kotlin
import com.intellij.ide.ui.LafManagerListener
import com.intellij.ui.JBColor
import com.intellij.ui.jcef.JBCefBrowser
import com.intellij.ui.jcef.JBCefBrowserBase
import com.intellij.ui.jcef.JBCefJSQuery

fun ideTheme(): String = if (JBColor.isBright()) "light" else "dark"

val browser = JBCefBrowser("http://127.0.0.1:$port/?theme=${ideTheme()}&lang=${spaLang()}")

// Follow IDE theme changes (Settings > Appearance, quick switch, etc.).
project.messageBus.connect(disposable).subscribe(
    LafManagerListener.TOPIC,
    LafManagerListener {
        browser.cefBrowser.executeJavaScript(
            "window.foxxycodeUi && window.foxxycodeUi.setTheme('${ideTheme()}')",
            browser.cefBrowser.url,
            0,
        )
    },
)

// SPA → plugin: adopt locale changes made in the SPA Settings → Appearance picker.
val localeQuery = JBCefJSQuery.create(browser as JBCefBrowserBase)
localeQuery.addHandler { locale -> adoptLocale(locale); null }
// After each page load, subscribe once:
//   window.foxxycodeUi.onLocaleChange(function (l) { ${localeQuery.inject("l")} });
```

Вместо `light`/`dark` можно подставить любой из 7 id тем, например сопоставить Darcula IDE с `midnight`, если это лучше подходит визуальному языку плагина.

## Режим embed (`?embed=<id>`)

Передайте `&embed=<id>` в начальном URL, чтобы SPA приняла более плоский, близкий к IDE-хосту вид. Поставляются два id: `intellij` (tool window JCEF) и `vscode` (iframe webview расширения). SPA копирует значение в `<html data-embed="<id>">` (проверенное как `[a-z0-9_-]+`) до первой отрисовки, после чего CSS-переопределения на `[data-embed="intellij"], [data-embed="vscode"]`:

- уплощают карточку композера (radius 6px, сплошная граница 1px, без frosted-glass halo и backdrop blur), чтобы она выглядела полем ввода IDE;
- уплотняют интервалы hero и композера.

Что общего у двух id и где они различаются.

| Поведение | `intellij` | `vscode` |
| --- | --- | --- |
| Плоское обрамление композера (выше) | да | да |
| Скрытие чипа папки, повторное открытие последней сессии проекта, История в пределах проекта, Enter отправляет на узких панелях (`isEditorEmbed()`) | да | да |
| Перетаскивания файлов и каталогов разрешает хост (`hostResolvesFileDrops()`) | да - CEF передаёт плагину абсолютные пути; каталоги становятся `@path/` | нет - страница читает `CodeFiles` или список URI и сама вызывает `/foxxycode/workspace/relativize` |
| Канал `@`-упоминаний хост → SPA | `window.foxxycodeUi.insertFileMentions(paths)` через `executeJavaScript`, с `insertFileMention(path)` для более старых бинарников | `postMessage` `{ type: "foxxycode:insertFileMention", paths }` из родительского frame (`embedHostBridge.ts`) |
| Визуальные эффекты (бесконечные анимации, frosted glass) по умолчанию | выключены (`data-effects="reduced"`) | включены (`data-effects="full"`) |

#### Уменьшенные эффекты в панели JCEF

JCEF рендерит панель IntelliJ off-screen (по умолчанию в IDE 2022.3-2026.2) и копирует каждый кадр страницы в IDE на её UI-потоке. Поэтому постоянно перерисовывающийся эффект замедляет всю IDE, особенно без GPU. Измерено в PyCharm 2023.3 с выключенным GPU: прыгающие typing dots занимали около 5% UI-потока IDE на каждом ходе, а тёмный заголовок hero - 5,4% при просто открытой панели.

Поэтому страница несёт `<html data-effects="full|reduced">`. Inline bootstrap в `src/index.html` задаёт его до первой отрисовки: cookie `foxxycode_ui_effects`, если есть, иначе `reduced` для `?embed=intellij` и `full` в остальных местах (`ui/theme/uiEffects.ts` содержит ту же логику для работающего приложения). `reduced` останавливает долгоживущие бесконечные анимации (typing dots сохраняют медленное ступенчатое свечение только цветом: шесть шагов за три секунды, около 0,2% UI-потока IDE в покое, тогда как CSS bounce стоил 3,6-5,4%, eased cycle 5,5%, а bounce как animated WebP 12 fps 2,3%) и выключает glass blur: токен `--foxxycode-glass-panel-backdrop` становится `none`, а буквальные blur выключаются, потому что blur прокручиваемого под панелью содержимого вычисляется заново при каждой перерисовке, а без GPU - программно. Без blur полупрозрачный оттенок позволял бы транскрипту просвечивать через sticky header и верхнюю полосу, поэтому токены панелей (`--foxxycode-glass-panel-bg`, `--foxxycode-chat-header-bg`, `--nav`) становятся непрозрачными в каждой теме, в том цвете, который они показывали: оттенок, наложенный на canvas этой темы. Светлая тема - исключение: её композит был просто белым и выглядел резким, поэтому панели получают мягкий серый цвет поля композера (`#f3f3f4`). Canvas сохраняет градиент и свечение (плоский canvas пробовали и он выглядел хуже). Переключатель **Animations and translucency** в **Settings → Appearance** - одна настройка для каждого клиента: она применяется сразу и сохраняет `ui.effects` в `config.yaml`, поэтому включение эффектов в панели IntelliJ включает их везде; только незаданный ключ использует значение по умолчанию каждого клиента. Cookie кеширует значение для inline bootstrap, который рисует до того, как запрос сможет прочитать конфигурацию; при запуске SPA снова применяет значение конфигурации. JCEF хранит cookies в постоянном `jcef_cache`, а cookie игнорирует порт, поэтому даже кешированная копия переживает перезапуск IDE и случайный порт backend. `reducedEffectsCss.test.ts` падает, если новая бесконечная анимация или буквальный backdrop blur не покрыты.

`embedChromeCss.test.ts` держит оба семейства CSS согласованными: каждое правило `[data-embed]` должно назвать оба id. Любой другой id принимается, но не получает CSS-переопределений. (В строках транскрипта до upstream #278 использовался `content-visibility: auto`, а панель IntelliJ имела собственный opt-out, потому что Chromium 104 выдавал на нём "ResizeObserver loop limit exceeded"; оба удалены.)

```text
http://127.0.0.1:<port>/?theme=dark&lang=ru&embed=intellij
http://127.0.0.1:<port>/?theme=dark&lang=ru&embed=vscode
```

### Повторное открытие последней сессии

Плагину **не** нужно отслеживать сессии или строить URL `#/s/<sessionId>`. Достаточно загрузить пустой маршрут в embed-режиме: SPA вызывает `GET /foxxycode/project/last-session` и переходит к сессии, которую пользователь последний раз открывал в проекте, для которого запущен backend (`--cwd`), записывая каждую новую через `PUT /foxxycode/project/last-session`. Явный hash в URL по-прежнему имеет приоритет, поэтому deep links работают.

Запись хранится на стороне сервера для каждого проекта в `~/.foxxycode/projects.json`. Это важно, потому что плагины привязывают backend к **новому случайному порту** при каждом запуске IDE: `localStorage`/`sessionStorage` зависят от origin и каждый раз были бы пустыми. Это также означает, что перезагрузка со стороны хоста с потерей fragment (например, панель VS Code заново рендерит HTML при смене темы) возвращает к той же сессии, а не к новому чату.

## Проверка на настоящем Chromium 104

Playwright 1.24 содержит Chromium 104. Для smoke-теста собранного UI без IDE:

```bash
cd external/ui && npm run build:go
# in a scratch directory:
npm i playwright@1.24 && npx playwright install chromium
# drive http://127.0.0.1:<port>/ served by `foxxycode http` (build tag "http ui")
```

## Регрессия reveal на desktop Windows

`internal/platform` содержит opt-in сценарий интеграции desktop для **Reveal on server**. На разблокированном интерактивном desktop Windows выполните:

```powershell
$env:FOXXYCODE_TEST_REVEAL_DESKTOP = '1'
go test ./internal/platform -run '^TestRevealDesktopFeature$' -count=1 -v
```

Сценарий повторно запускает backend с `CREATE_NO_WINDOW`, показывает исходник, чей путь содержит пробелы, Unicode и запятую, и ждёт видимого окна Explorer с именем уникальной папки исходника. HTTP 204 или успешный запуск процесса не засчитываются. Наблюдатель только читает видимость и заголовок окна и не вводит ввод и не меняет существующие окна Explorer. Обычные тесты пропускают этот сценарий, потому что у CI worker может не быть интерактивного desktop.

## Встраивание UI в расширение VS Code (webview)

Расширение VS Code в `editors/vscode/` следует тому же контракту: встраивает полнофункциональный бинарник `foxxycode`, запускает `foxxycode http --cwd <workspace>` на свободном порту и встраивает SPA. Отличия от встраивания IntelliJ:

- **Элемент хоста:** webview VS Code загружает внешние URL только через `<iframe>` внутри HTML webview. Расширение не может вызвать `executeJavaScript` в cross-origin iframe (в отличие от JCEF), поэтому переключение темы в реальном времени выполняется перезагрузкой iframe с обновлённым `?theme=`. Первая загрузка по-прежнему без вспышки благодаря применению `?theme=` до первой отрисовки.
- **Локаль:** как и IntelliJ, расширение не имеет настройки языка - оно читает `ui.locale` из конфигурации backend при запуске и вычисляет `?lang=`. Изменения из SPA возвращаются через `{ type: "foxxycode:locale", locale }` `postMessage`, который iframe отправляет обёртке webview, а она пересылает extension host; хост принимает локаль и обновляет заголовки команд через context key `foxxycode.locale` без перезагрузки iframe.
- **CSP:** HTML webview задаёт `frame-src http://127.0.0.1:* http://localhost:*;`, чтобы iframe мог загрузить loopback-сервер foxxycode на автоматически выбранном порту.
- **Embed id:** расширение передаёт `?embed=vscode`. Оно разделяет плоское обрамление композера и поведения `isEditorEmbed()` с `intellij`, но не opt-out размещения строк Chromium 104 и не gate перетаскивания через хост (см. таблицу выше).
- **Упоминания файлов хост → SPA:** команда расширения **Add to FoxxyCode** (в Explorer, контекстных меню редактора и вкладки) отправляет `{ type: "foxxycode:insertFileMention", paths: string[] }` в webview; обёртка пересылает его в iframe через `contentWindow.postMessage` (с очередью до загрузки frame), а `embedHostBridge.ts` в SPA принимает его только от `window.parent` и передаёт в ту же шину упоминаний файлов, которую IntelliJ достигает через `window.foxxycodeUi`.
- **Нативные встроенные диффы:** extension host подписывается на `GET /foxxycode/ide/events` (SSE-ридер Node `http`) и рисует decorations через `vscode.window.createTextEditorDecorationType`, а уведомления Accept/Reject/Revert/Show-diff отправляют на `/foxxycode/sessions/<id>/permission` и `vscode.diff` соответственно. Это прямой аналог `FoxxyCodeIdeDiffService` IntelliJ.

Описанные выше контракты `?theme=`, `?lang=` и `window.foxxycodeUi` не меняются.

## Фронтенд Coddy в JCEF

Переопределение пути к бинарнику может направить панель на Coddy вместо FoxxyCode. В Coddy 1.4.60 появился `serve --add-extension`, поэтому плагин поставляет `coddy-ui-compat` как `coddy-ui/foxxycode-intellij.zip` и передаёт его при каждом поддерживаемом запуске. Его модуль устанавливает `crypto.randomUUID`, `Object.groupBy` и `Map.groupBy`; `ui.compat_styles` содержит правила отрисовки для старых браузеров. Собственное определение уровня браузера в Coddy применяет CSS только на Chromium 110 и более ранние версии, включая описанную выше базовую версию Chromium 104. Пакет дополняет окружение: он не заменяет фронтенд пользователя или другие расширения. Минимальная поддерживаемая версия - Coddy 1.4.60; более старые сборки отклоняются проверкой бинарника.

Пакет совместимости отличается от описанной выше сборки совместимости нативного SPA FoxxyCode. Coddy обслуживает собственные фронтенд и API; плагин не пытается обслуживать SPA FoxxyCode через Coddy. Хуки `ToolExecute` обрабатывают файловые операции редактора независимо от отображаемого фронтенда.

<!-- docsgen:source sha256=4d83c3422ca6bb67 -->
