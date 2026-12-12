# Фирменные ресурсы

Всё, по чему узнают FoxxyCode, происходит из одного рисунка: оранжевой головы лисы с `{/}` на лбу. Она используется как значок вкладки браузера веб-интерфейса и сайта, social preview каждой опубликованной ссылки, значок исполняемого файла и окна desktop Windows и значок обоих плагинов редакторов.

Источник всего этого - один вектор, а `make brand` заново создаёт каждый производный файл. Ничто здесь не собирается во время обычной сборки или в CI - результаты закоммичены.

## Цепочка источников

| Файл | Что это |
|------|------------|
| [`docs/assets/brand/foxxycode-mark-1024.png`](../../assets/brand/foxxycode-mark-1024.png) | Растровый мастер, 1024x1024 на прозрачности. Первоначальный рисунок; хранится как происхождение и как эталон для проверки вектора. |
| [`docs/assets/foxxycode-logo-glyph.svg`](../../assets/foxxycode-logo-glyph.svg) | **Источник.** Мастер, трассированный в три плоских слоя, с viewBox вплотную к рисунку. Всё остальное строится из этого файла. |
| `docs/assets/brand.lock.json` | Хеш каждого источника и каждого созданного из него файла. |

Палитра, измеренная по мастеру: оранжевый `#FC7E05`, тёмно-синий `#20313F`, белый `#FFFFFF`. Тёмная подложка под знаком сохраняет акцент интерфейса, фиолетовый `#9333EA` (см. [дизайн веб-интерфейса](../../../DESIGN.md)).

## Повторная генерация

```bash
make brand   # every asset below, plus the lock file
make icon    # the same, then the Windows .exe resource through rsrc
```

Обеим командам нужен локальный Chrome: генератор `scripts/brand/gen.go` растрирует через chromedp. Он

1. вставляет глиф в каждый SVG, отмечающий для него место между `<!-- foxxycode:glyph:start width="…" -->` и `<!-- foxxycode:glyph:end -->`, поэтому ни один файл не содержит собственную копию рисунка;
2. рендерит композиции и собирает `favicon.ico` и `build/foxxycode.ico`;
3. записывает lock.

Слот может запросить `mode="mono"`, который объединяет силуэт и белые отметины в один путь `evenodd` одного цвета. Это нужно activity bar и tool window редактора и сохраняет читаемость при 13 и 16 пикселях.

### Когда меняется сам рисунок

Замените мастер и повторно трассируйте его перед запуском генератора.

```bash
python scripts/brand/trace.py docs/assets/brand/foxxycode-mark-1024.png docs/assets/foxxycode-logo-glyph.svg
```

Трассировщику нужны Pillow, numpy и `potracer` (`pip install potracer`); это единственный шаг вне Go toolchain. Его результат закоммичен, поэтому он запускается только при изменении рисунка. Он привязывает каждый пиксель к трём фирменным цветам и трассирует каждый слой накопительно: тёмно-синий слой содержит весь силуэт, оранжевый - оранжевое плюс белое, белый - только себя. Трассировка непересекающихся областей оставляла бы тонкие прозрачные швы там, где две независимо сглаженные кривые не встречаются.

## Что генерируется

| Файл | Источник | Где используется |
|------|------|---------|
| `docs/assets/foxxycode-logo-mark.svg` | глиф | знак с halo для документации |
| `docs/assets/foxxycode-logo-mark-flat.svg` | глиф | знак на тёмной подложке для документации |
| `docs/assets/foxxycode-favicon.svg` | глиф | значок вкладки сайта и SPA. Единственный файл с media query `prefers-color-scheme`: полоса вкладок светлая или тёмная по настройке читателя, поэтому подложка следует за ней, а лиса остаётся оранжевой. Соседние PNG и ICO сохраняют тёмную подложку - старые браузеры, которым они нужны, игнорируют `media` в ссылке на значок |
| `docs/assets/foxxycode-logo-mark-icon.svg` | глиф | квадратная подложка во весь размер, из которой рендерятся все растровые значки |
| `docs/assets/foxxycode-logo-mark-light.svg` | глиф | знак без подложки для светлых поверхностей |
| `docs/assets/foxxycode-logo-wordmark.svg`, `-wordmark-light.svg` | глиф | экран входа и `DESIGN.md` |
| `docs/assets/foxxycode-logo-social.svg` | глиф | источник social preview в светлых тонах: общая ссылка отображается на чужой поверхности без темы, за которой можно следовать |
| `docs/assets/foxxycode-logo-social-1280x640.png`, `-640x320.png` | social SVG | `og:image` и `twitter:image` каждой страницы сайта |
| `docs/assets/favicon-32.png`, `favicon.ico`, `apple-touch-icon.png` | подложка значка | сайт и встроенная SPA |
| `external/ui/public/*` | четыре favicon выше | вход Vite; `make ui-build` копирует их в корень `external/ui` для `go:embed` |
| `editors/vscode/media/foxxycode.svg` | глиф, mono | activity bar VS Code |
| `editors/vscode/media/foxxycode-color.svg` | глиф | walkthrough, который рендерит его как `<img>`, где `currentColor` иначе стал бы чёрным |
| `editors/vscode/media/icon.png` | подложка значка | карточка Marketplace (`icon` в `package.json`) |
| `editors/intellij/…/icons/foxxycodeToolWindow.svg`, `…_dark.svg` | глиф, mono | полоса tool window JetBrains, светлая и Darcula |
| `editors/intellij/…/META-INF/pluginIcon.svg` | глиф | карточка JetBrains Marketplace и `Settings \| Plugins` |
| `build/foxxycode.ico` -> `cmd/foxxycode/rsrc_windows_amd64.syso` | глиф | значок файла `.exe` и окна desktop |

## Проверка

`internal/brand` содержит формат lock-файла и тест, который его читает. Тест заново хеширует каждый указанный путь и падает, если один изменился без другого.

Это реальный случай, а не гипотетический. Social preview на сайте много месяцев после переименования форка говорил **Coddy agent**: `foxxycode-logo-social.svg` был ребрендирован, а его PNG-экспорт - нет, и ничто их не сравнивало. Проверке хешей не нужен браузер, поэтому она работает в обычном наборе тестов, хотя генератор файлов требует Chrome.

При такой ошибке запустите `make brand` и закоммитьте результат.

<!-- docsgen:source sha256=f76617ef206a4891 -->
