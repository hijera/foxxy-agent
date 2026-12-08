# Веб-сайт

Как собирается и публикуется сайт FoxxyCode [hijera.github.io/foxxy-agent](https://hijera.github.io/foxxy-agent/): исходники в `site/`, данные, встраиваемые при сборке, английские близнецы changelog, сравнение, скриншоты и workflow, который публикует сайт на GitHub Pages вместе с деревом `docs/`.

## Что это

Три страницы, каждая на английском и русском и в светлой и тёмной теме.

| Страница | Что она показывает |
|------|---------------|
| `/` | Что такое FoxxyCode и что он добавляет к coddy-agent, свежие загрузки каждого пакета (VS Code, JetBrains, Windows desktop, консоль Windows), скриншоты плагинов, desktop и веб-интерфейса, вопросы |
| `/compare/` | FoxxyCode, Coddy и другие агентные харнесы в шести таблицах, сначала IDE и desktop, с источниками |
| `/changelog/` | Последние десять релизов обоих плагинов, объединённые по версиям, на обоих языках |

В footer настроек веб-интерфейса ссылка на сайт стоит рядом с "API docs", поэтому каждый интерфейс - оба плагина редакторов, desktop и браузер - может перейти на сайт.

## Структура

```text
site/
  index.html, compare/index.html, changelog/index.html   entry pages (Vite multi-page build)
  scripts/build-data.mjs      bakes src/generated/ before a build
  scripts/assemble.mjs        lays the build over docs/ into the Pages artifact
  scripts/lib/                changelog parser, releases picker, head boot script
  src/i18n/en.json, ru.json   every string of the pages
  src/data/compare.json       the comparison tables
  src/data/demos.json         the screenshots and their sizes
  public/screenshots/         the screenshots (WebP)
  test/                       vitest suites
```

React и Vite, без router и библиотеки i18n. Язык выбирается по `?lang=ru|en`, затем по сохранённому выбору посетителя, затем по языкам браузера; тема - по сохранённому выбору, затем по `prefers-color-scheme`. Скрипт в `<head>` (`scripts/lib/boot.mjs`) устанавливает оба значения на `<html>` до загрузки stylesheet, поэтому уже первая отрисовка имеет правильные цвета и язык.

```bash
cd site
npm ci
npm run data:offline   # or `npm run data` for the live releases
npm run dev            # http://localhost:5175/foxxy-agent/
npm test
```

`make site-check` из корня репозитория выполняет то же, что CI: офлайн-сборку данных в strict-режиме, проверку типов, тесты, production-сборку и сборку артефакта.

## Встраиваемые данные

Страница никогда не вызывает GitHub API. Перед каждой сборкой `scripts/build-data.mjs` записывает `src/generated/` (исключён через gitignore).

- **`release.json`**: для каждой карточки загрузки новейший опубликованный релиз с нужным артефактом - `foxxycode-vscode-<v>.vsix`, `foxxycode-intellij-<v>.zip`, `foxxycode-desktop_<v>_windows_amd64.zip`, `foxxycode_<v>_windows_amd64.zip` - и его размером. Имена артефактов содержат версию, поэтому стабильной ссылки для загрузки нет. Если API недоступен, карточки ссылаются на страницу релизов. При наличии используется `GITHUB_TOKEN`.
- **`changelog.json`**: changelog обоих плагинов и их английские близнецы, объединённые по версиям. Запись, совпадающая у обоих плагинов слово в слово, показывается один раз с обоими значками. Раздел `## Unreleased` получает номер последнего релиза только если changelog в его теге содержит тот же раздел; иначе он не показывается до выхода.

`--offline <releases.json>` читает релизы из файла вместо API, а `--strict` завершает сборку ошибкой, если у показанной записи нет английского текста. CI использует оба параметра.

## Английские близнецы changelog

Плагины показывают заметки об изменениях на русском (`editors/intellij/CHANGELOG.md`, `editors/vscode/CHANGELOG.md`). Сайт показывает их на обоих языках, поэтому рядом с каждым файлом есть английский близнец `CHANGELOG.en.md` с теми же заголовками сверху вниз и теми же записями. Правило находится в `.claude/rules/release-changelog.md`, раздел 4; `editors/intellij/changelog_twin_test.go` и `editors/vscode/test/changelog.test.ts` сообщают о расхождении близнецов.

## Сравнение

`src/data/compare.json` содержит харнесы (id, имя, ссылку, роль) и шесть таблиц. Каждая ячейка имеет verdict - `yes`, `partial`, `no`, `unknown`, `na` или `info` для простых фактов вроде языка - и либо один текст для обоих языков (`t`), либо `en` и `ru`. `test/compare.test.ts` требует ячейку для каждого харнеса в каждом столбце, оба языка, FoxxyCode первым и Coddy с пометкой upstream.

Строки следуют документации каждого проекта; для харнесов, общих с другим сравнением, начальной точкой служит [coddy.dev/compare](https://coddy.dev/compare/). Если проект чего-то не документирует, честный ответ - "No data". При обновлении строки обновите `compiled`, список источников и текст в `src/i18n/*.json`, описывающий сравнение.

## Скриншоты

`public/screenshots/` содержит настоящие снимки текущих сборок, не макеты: IntelliJ из UI-test sandbox (скил intellij-plugin-uitest), VS Code из extension development host, окно desktop (WebView2, снятое вместе с рамкой) и веб-интерфейс в headless Chrome. Снимки сделаны на scripted OpenAI-совместимой заглушке модели, которая проигрывает один ход на небольшом Go-проекте, поэтому ключ не нужен, а каждый язык и тема показывают один и тот же ход. Файлы называются `<surface>-<view>-<theme>-<lang>.webp`; `src/data/demos.json` перечисляет каждый с размером, а `test/demos.test.ts` проверяет файлы, размеры и наличие обоих языков у каждого интерфейса. При отсутствии темы используется тот же язык в другой теме.

Эти файлы принадлежат сайту, а не документации: они никогда не попадают в `docs/assets/`, где на каждый файл должна ссылаться страница.

## Публикация

`.github/workflows/site.yaml` (**Website**) собирает сайт и публикует GitHub Pages. Артефакт - всё дерево `docs/` в состоянии `main`, поверх которого `scripts/assemble.mjs` кладёт сборку. Каждый существующий адрес `docs/` остаётся действительным, прежде всего `updatePlugins.xml`, который IDE JetBrains опрашивают для обновлений плагина, и `config.schema.json`, который FoxxyCode записывает в каждый сохраняемый конфиг. Сборка завершается ошибкой вместо перезаписи файла документации, поэтому сайт не может добавить путь, который уже есть в `docs/` (`index.html`, `compare/`, `changelog/`, `site-assets/`, `screenshots/`). Если шаг **Build the website** завершается ошибкой, `docs/` публикуется отдельно, а run всё равно завершается ошибкой.

Workflow запускается:

- из **Tag release on merge** после сборки бинарников, плагина IntelliJ и расширения VS Code, даже если одно из них завершилось ошибкой. Задание IntelliJ коммитит новый `updatePlugins.xml` в `main` с `GITHUB_TOKEN`, а такой push не запускает workflow, поэтому этот вызов - единственный deploy;
- из **IntelliJ plugin repository** после ручного отката или повторной синхронизации;
- вручную через **Actions → Website → Run workflow** после вручную отправленного тега или изменения без pull request.

Он проверяет `main`, а не коммит, запустивший run, поэтому всегда видит документ, только что записанный релизом. `editors/intellij/updateplugins/pages_workflow_test.go` фиксирует эти вызовы и форму задания.

В Pages источником должен быть **GitHub Actions**. Пока репозиторий публикует `main:/docs` из ветки, workflow собирает и загружает артефакт, но пропускает deploy с уведомлением. Переключение и откат описаны в [настройке релизов](release-setup.md), раздел 2.

## Проверки после deploy

```bash
gh api repos/hijera/foxxy-agent/pages --jq .build_type                          # workflow
curl -fsS https://hijera.github.io/foxxy-agent/updatePlugins.xml | grep version=
curl -fsS https://hijera.github.io/foxxy-agent/config.schema.json | cmp - internal/config/config.schema.json
curl -fsSI https://hijera.github.io/foxxy-agent/compare/
```

<!-- docsgen:source sha256=abb00cd0a69528e6 -->
