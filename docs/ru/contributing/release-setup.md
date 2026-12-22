# Настройка релизов в GitHub

Как выпускать сборки FoxxyCode на `github.com/hijera/foxxy-agent`. Для Windows x64 каждый новый релиз включает отдельные ZIP-архивы консоли и настольного приложения и общий установщик MSI.

> У форка есть опубликованные релизы. Их фактические теги и файлы показывают команды `gh release list -R hijera/foxxy-agent` и `gh release view <tag> -R hijera/foxxy-agent`. Всегда указывай репозиторий: без `-R` `gh` может выбрать upstream `coddy-project/coddy-agent`.

## 1. Как устроен релиз-пайплайн

```
merge PR в main
      │
      ▼
Tag release on merge (.github/workflows/tag-on-merge.yaml)
  • берёт последний semver-тег origin, бампит patch (X.Y.Z+1),
    но не ниже границы линии MIN_VERSION (сейчас 0.3.0)
  • пушит новый тег
  • через workflow_call запускает дочерние сборки:
      ├─ Release binaries   → CLI-бинарники + desktop ZIP + MSI + SHA256SUMS → GitHub Release
      ├─ Docker build&push  → образ в ghcr.io/hijera/foxxy-agent
      ├─ IntelliJ plugin    → zip плагина → GitHub Release
      │                      + тот же ZIP → OpenIDE, если задан OPENIDE_PUBLISH_TOKEN
      │                      + updatePlugins.xml → docs/ в main и ассет релиза (раздел 5)
      ├─ VS Code extension  → universal .vsix → GitHub Release
      ├─ Release notes      → "What's Changed" в описание релиза  -  после Release binaries,
      │                       IntelliJ plugin и VS Code extension, даже если какая-то упала
      └─ Website            → GitHub Pages: сайт + вся docs/ из main (updatePlugins.xml
                              в том числе)  -  после тех же сборок, даже если какая-то упала
```

Описание релиза пишет **отдельный job** (`.github/workflows/release-notes.yaml`), и запускается
он последним, а не внутри сборок. Три сборки прикладывают ассеты к одному релизу одновременно:
`softprops/action-gh-release` заводит в каждой свой черновик и оставляет самый ранний. Заметки,
сгенерированные внутри одной из сборок, пропадали, если первым успевал черновик другой,  -  так
вышли пустыми 0.2.87 и 0.2.91. Поэтому в первые минуты после merge у релиза уже есть ассеты, но
ещё нет описания  -  это нормально. Уже заполненное описание job не трогает.

Дополнительно `Release binaries`, `Docker build and push`, `IntelliJ plugin` и `VS Code extension` независимо ловят
**ручной push тега** `X.Y.Z` (`on: push: tags`) и `workflow_dispatch`. На этом пути `Release notes` и `Website` остаются отдельными ручными запусками.

## 2. Разовая настройка репозитория (один раз)

1. **Права workflow-токена.** Общая настройка read/write для всего репозитория не нужна: каждое релизное задание объявляет необходимые права - `contents: write` для тегов и ассетов, `packages: write` для образа Docker и `pages: write` для публикации Pages.

2. **Actions включены**  -  уже да (проверка: `gh api repos/hijera/foxxy-agent/actions/permissions`).

   **GitHub Pages** публикует workflow **Website** (`.github/workflows/site.yaml`),
   источник  -  **GitHub Actions** (проверка: `gh api repos/hijera/foxxy-agent/pages --jq .build_type`
   → `workflow`). Артефакт  -  это вся папка `docs/` из `main` как есть, поверх которой лежит
   собранный сайт из `site/`. Поэтому все прежние адреса живы: `updatePlugins.xml` для IntelliJ
   (раздел 5), `config.schema.json`, страницы документации. Подробности  -  в
   [website.md](website.md).

   **Разовый переход с ветки на Actions** (после мерджа PR с `site.yaml`):
   1. дождаться job `Website` в запуске `Tag release on merge`: пока источник  -  ветка, он
      собирает и выкладывает артефакт, но деплой пропускает с notice;
   2. **Settings → Pages → Build and deployment → Source → GitHub Actions**;
   3. сразу **Actions → Website → Run workflow** (ветка `main`) и проверить
      `curl -fsSI https://hijera.github.io/foxxy-agent/updatePlugins.xml`.

   **Откат**: вернуть **Source → Deploy from a branch → `main` / `/docs`**. `docs/` в `main` не
   менялась, так что откат мгновенный и без потерь.

3. **Линия версий.** Авто-бамп поднимает только последнее число, поэтому `0.2.95`
   сам по себе в `0.3.0` не превратится. Линию задаёт `MIN_VERSION` в шаге
   "Get latest SemVer tag and bump patch" файла `tag-on-merge.yaml`  -  нижняя граница
   версии: пока "старший тег + 1" меньше границы, релиз получает саму границу
   (`0.2.95` → `0.3.0`), дальше идут `0.3.1`, `0.3.2`… Чтобы начать следующую линию
   из [дорожной карты](../../../ROADMAP.md), подними `MIN_VERSION` (и `releaseLineFloor` в
   `internal/update/tag_on_merge_workflow_test.go`) обычным PR  -  его мердж и выйдет
   как `0.4.0`. Тег руками для этого пушить не надо: на этом пути описание релиза
   и публикация Pages остаются отдельными ручными запусками.
   Нумерация форка не связана с нумерацией upstream.

4. **OpenIDE (по желанию).** В [OpenIDE](https://plugins.openide.ru) выпустите токен публикации для плагина `dev.foxxycode.intellij`. В репозитории на GitHub откройте **Settings → Secrets and variables → Actions → New repository secret** и сохраните токен под именем `OPENIDE_PUBLISH_TOKEN`.

   Для каждого нового тега `X.Y.Z` задание **IntelliJ plugin** отправляет в OpenIDE тот же ZIP для всех платформ, который приложен к релизу на GitHub. Workflow задаёт переменную окружения с токеном только для последнего шага **Publish plugin to OpenIDE**. На этом шаге Gradle получает доступ к токену уже при настройке проекта и загружает готовый ZIP без повторной сборки.

   Перед сборкой нового релиза шаг **Verify release commit** сверяет коммит из checkout с коммитом, который запустил workflow. Если до checkout тег перенесли, задание IntelliJ остановится до запуска Gradle. При явной пересборке через `release_tag` из `main` задание пропускает эту проверку и загрузку в OpenIDE.

   Без секрета шаг загрузки выводит уведомление и завершается успешно. При ошибке загрузки файлы релиза и манифест обновлений остаются на GitHub. Перенос существующего тега не запускает повторную загрузку в OpenIDE. Перед повторным запуском после ошибки проверьте, успел ли OpenIDE принять версию.

## 3. Как выпустить релиз  -  три способа

### A. Через PR (штатный путь)

```bash
git switch -c my-change
# ...правки, коммиты...
git push -u origin my-change
```
Откройте PR в `main` на GitHub и нажмите **Merge**. Push в `main` запускает `Tag release on merge`. Workflow проверяет, что GitHub записал отправленный коммит как результат слияния PR. При обычном push без соответствующего PR он пропускает релиз. После слияния workflow создаст
тег и релиз со всеми артефактами.

> ⚠️ Прямой `git push` в `main` релиз **не** создаёт  -  нужен именно merge PR
> либо способы B/C.

### B. Ручной тег (быстрее всего получить релиз прямо сейчас)

Коммит уже должен быть в `origin/main` (гейт "tag must be on main"). Получите теги с удалённого репозитория и выберите неиспользованную версию вместо повторного использования существующего тега:

```bash
git fetch origin main --tags
git ls-remote --tags --sort=-version:refname --refs origin "0.*" | head -20  # inspect real fork versions and choose an unused one
version=X.Y.Z                                     # замените на эту неиспользованную версию
git tag "$version" origin/main                    # явно пометьте нужный коммит
git push origin "$version"                       # пушьте только тег, не main
```
По `push: tags` запустятся все четыре сборки: `Release binaries`, `Docker build and push`, `IntelliJ plugin` и `VS Code extension`. Дождитесь создания релиза, завершения **Release binaries** и остальных нужных сборок ассетов, а также коммита `docs/updatePlugins.xml` в `main` от задания IntelliJ, затем выполните **Actions → Release notes → Run workflow** с тегом и **Actions → Website → Run workflow**; более ранний запуск Website может опубликовать прежние данные загрузок и манифест плагина.

### C. Вручную из UI (workflow_dispatch)

GitHub → **Actions → "Tag release on merge" → Run workflow**, выбрав ref **`main`**:
- пустой ввод  -  бампит тег на текущем `HEAD` ветки `main` и делает релиз;
- `release_tag = X.Y.Z`  -  пересобирает уже существующий тег без бампа.

Также можно запустить отдельно **"Release binaries"** с полем `tag`.

Описание релизу, у которого его нет (ручной тег из способа B, релиз после
пересборки), дописывает **Actions → "Release notes" → Run workflow** с полем
`tag`. Существующее описание он не перезаписывает.

## 4. Что появится в результате

GitHub Release (`hijera/foxxy-agent/releases`) с ассетами:

| Ассет | Что это |
|---|---|
| `foxxycode_<ver>_linux_amd64.tar.gz` / `_linux_arm64.tar.gz` | CLI Linux |
| `foxxycode_<ver>_android_amd64.tar.gz` / `_android_arm64.tar.gz` | CLI Android (Termux) |
| `foxxycode_<ver>_darwin_amd64.tar.gz` / `_darwin_arm64.tar.gz` | CLI macOS |
| `foxxycode_<ver>_windows_amd64.zip` | CLI Windows |
| `foxxycode_<ver>_linux_amd64.deb` / `_linux_arm64.deb` и соответствующие `.rpm` | Пакеты Linux |
| `foxxycode-desktop_<ver>_windows_amd64.zip` | **Desktop-приложение (WebView2)** |
| `foxxycode-desktop_<ver>_windows_amd64.msi` | Установщик CLI и настольного приложения для текущего пользователя Windows x64 |
| `foxxycode.rb` | Сгенерированный Homebrew cask |
| `SHA256SUMS` | Контрольные суммы архивов CLI и настольного приложения, установщика MSI и пакетов Linux |
| `*.vsix` | расширение VS Code (universal) |
| `*.zip` (IntelliJ) | плагин JetBrains |
| `updatePlugins.xml` | документ репозитория плагинов (см. раздел 5) |

Плюс Docker-образ в `ghcr.io/hijera/foxxy-agent` (теги `X.Y.Z`, `X.Y`, `X`,
`latest`).

## 5. Репозиторий плагина для IntelliJ (автообновление)

JetBrains-репозиторий плагинов  -  это **один URL, отдающий `updatePlugins.xml`**. Сам zip
может лежать где угодно, поэтому отдельный сервер-зеркало не нужен: документ указывает
прямо на ассет GitHub Release, а роль "сервера обновлений" играет GitHub Pages этого
репозитория (папка `docs/` из `main`, её публикует workflow `Website`).

Адрес, который пользователь один раз добавляет в
**Settings → Plugins → ⚙ → Manage Plugin Repositories → +**:

```text
https://hijera.github.io/foxxy-agent/updatePlugins.xml
```

Запасной адрес  -  тот же документ, приложенный к самому свежему релизу:

```text
https://github.com/hijera/foxxy-agent/releases/latest/download/updatePlugins.xml
```

После этого FoxxyCode ищется во вкладке **Marketplace** и обновляется штатным механизмом
IDE, как любой плагин из маркетплейса.

### Что делает пайплайн

На каждом релизном теге job `intellij-plugin.yaml`  -  уже **после** того, как zip приложен к релизу
(поэтому сбой этих шагов делает job красным, но не оставляет релиз без плагина):

1. читает `META-INF/plugin.xml` **из собранного архива** (а не из исходников) -
   `id`, `name`, `version`, `vendor`, `since-build`, `until-build`;
2. проверяет, что id  -  `dev.foxxycode.intellij`, имя  -  `FoxxyCode`, а версия внутри
   плагина совпадает с тегом; при расхождении job падает и документ не двигается;
3. прикладывает `updatePlugins.xml` к релизу  -  документ появляется только рядом с уже
   опубликованным zip и никогда не рекламирует ассет, которого ещё нет;
4. коммитит `docs/updatePlugins.xml` в `main`. Пуш повторяется до трёх раз, если в `main` в
   этот момент влился соседний PR;
5. после всех сборок `Tag release on merge` вызывает `Website`, и тот публикует Pages из
   свежего `main`. Коммит из шага 4 сделан через `GITHUB_TOKEN`, а такой пуш не запускает
   никаких workflow, поэтому без этого вызова Pages раздавал бы старый документ.

Документ всегда описывает **одну** версию: JetBrains разрешает указывать id плагина в
`updatePlugins.xml` только один раз. Старые версии никуда не деваются  -  они остаются
ассетами своих релизов, и любую можно поставить через **Install Plugin from Disk**.

Автоматически версия двигается только вперёд: пересборка старого тега
(`workflow_dispatch` в `tag-on-merge.yaml`) документ не откатит.

### Откат и ресинк вручную

**Actions → IntelliJ plugin repository → Run workflow**, поле `version`  -  тег `X.Y.Z`.
Плагин не пересобирается: берётся zip, уже приложенный к этому релизу. Это единственный
способ указать документу на **более старую** версию  -  например, когда свежий релиз
оказался плохим и всем нужно вернуть предыдущий. Pages этот workflow переопубликует сам
(job `Website` после публикации документа).

### Если IDE не видит обновление

```bash
curl -fsS https://hijera.github.io/foxxy-agent/updatePlugins.xml
```

- **версия не сдвинулась**  -  сначала сравните с `main`: если в `docs/updatePlugins.xml` новая
  версия, а Pages отдаёт старую, смотрите job `Website` в запуске `Tag release on merge` (или
  `IntelliJ plugin repository`); если и в `main` старая  -  шаг `Publish updatePlugins.xml to
  GitHub Pages` в job `IntelliJ plugin`. Деплой занимает ещё около минуты после job;
- **`plugin ID mismatch` / `plugin version mismatch` в логе**  -  в собранном архиве не тот
  `id` или версия не совпала с тегом; проверьте
  `editors/intellij/src/main/resources/META-INF/plugin.xml` и передачу `PLUGIN_VERSION` в
  Gradle;
- **версия сдвинулась, а IDE молчит**  -  проверьте, что ссылка `url=` из документа
  скачивается (`curl -I -L <url>`), и что `since-build` не выше сборки вашей IDE.

## 6. Диагностика

```bash
gh run list     -R hijera/foxxy-agent --limit 10   # запуски workflow
gh release list -R hijera/foxxy-agent              # созданные релизы
gh run view <run-id> -R hijera/foxxy-agent         # детали + логи джобов
```

- Гейт **"tag must be on main"**: если тег-коммит не является предком
  `origin/main`, сборка бинарников пропускается (в логе `skipping binary release`).
- **Релиз без "What's Changed"** (на странице только `Release X.Y.Z (auto-tag on PR merge)`).
  Сразу после merge так и должно быть, пока идут сборки. Если описание не появилось и после них,
  смотрите job `Release notes / Write the release notes` в запуске `Tag release on merge`, затем
  допишите описание вручную: **Actions → "Release notes"**, поле `tag`. Что сборки гонялись за
  создание релиза, видно в логе шага `Upload assets to GitHub Release` / `Attach … to GitHub Release`:
  `Using release … instead of duplicate draft …`. Это штатно, описание всё равно запишет `Release notes`.
- Предупреждения **"Node.js 20 is deprecated"** в логах безвредны.
- Если `gh` показывает не тот репозиторий  -  добавляй `-R hijera/foxxy-agent`
  (по умолчанию он может резолвить upstream `coddy-project/coddy-agent`).

<!-- docsgen:source sha256=869a41c8807f26d9 -->
