// Localized strings for the FoxxyCode VS Code extension.
//
// Mirrors editors/intellij/src/main/resources/messages/FoxxyCodeBundle{,_ru}.properties 1:1.
// Resolution order: explicit backend `ui.locale` from config.yaml (the single
// app-wide language switcher, SPA Settings → General), or `vscode.env.language`
// when the config says auto. See i18n/localeState.ts. Missing keys fall back
// to English.

import { resolveLocale } from "./localeState";

export type Locale = "en" | "ru";

const en = {
  "download.errorSave": "Could not save the diagram: {0}",
  // Settings
  "settings.displayName": "FoxxyCode",
  "settings.label.binaryPath": "Binary path (optional):",
  "settings.hint.binaryPath": "Leave empty to use the foxxycode binary bundled with the extension.",
  "settings.label.host": "Host:",
  "settings.label.port": "Port (0 = auto):",
  "settings.label.home": "FoxxyCode home (optional):",
  "settings.label.extraArgs": "Extra args:",
  "settings.checkbox.followTheme": "Match FoxxyCode UI theme to the VS Code color theme",
  "settings.checkbox.nativeDiffs": "Show native inline diffs in the editor when the agent edits files",
  "settings.checkbox.autoApprove": "Auto-apply edits without asking (still shows the diff, with Revert)",
  "settings.status.noBinary": "No binary available. Install the extension or set a valid path.",
  "settings.status.verifying": "Verifying FoxxyCode Binary",

  // First-run
  "firstrun.body": "The foxxycode agent binary is bundled with the FoxxyCode extension and ready to use. The FoxxyCode view in the activity bar will start it automatically. Optional: configure host, port, FoxxyCode home, or override the binary path in Settings.",
  "firstrun.openSettings": "Open Settings",
  "firstrun.dismiss": "Got it",

  // Process lifecycle
  "process.status.starting": "Starting FoxxyCode…",
  "process.status.restarting": "Restarting FoxxyCode…",
  "process.warning.coddySubsystems": "Coddy serve also runs every gateway, scheduler and relay enabled in config.yaml. Restarting the backend or shutting down the extension stops those shared services too.",
  "binary.error.coddyVersion": "Coddy {0} is unsupported. Choose Coddy 1.4.60 or newer.",
  "process.indicator.launching": "FoxxyCode: launching {0}:{1}…",
  "process.error.binaryNotFound": "Bundled foxxycode binary not found. Reinstall the FoxxyCode extension or set a custom binary path in Settings.",
  "process.error.exitedBeforeReady": "FoxxyCode process exited before becoming ready. Verify the binary is a full build and config.yaml has a valid provider API key.",
  "process.error.notReady": "FoxxyCode did not become ready within 30s ({0})",
  "process.error.portInUse": "Port {0} is already in use by another process. Free it, or set the port to 0 (auto) in Settings → Extensions → FoxxyCode.",
  "process.error.startFailed": "FoxxyCode failed to start",
  "process.error.startFailedPanel": "FoxxyCode failed to start: {0}",
  "process.button.retry": "Retry",
  "process.button.openSettings": "Open Settings",
  "process.fallback.unavailable": "FoxxyCode is unavailable. Check the binary path and restart.",
  "process.button.openUrl": "Open {0}",

  // Toolbar / commands
  "toolbar.action.restart": "Restart FoxxyCode",
  "toolbar.action.restart.desc": "Restart the FoxxyCode server",
  "toolbar.action.reload": "Reload",
  "toolbar.action.reload.desc": "Reload the page",
  "toolbar.action.openBrowser": "Open in Browser",
  "toolbar.action.openBrowser.desc": "Open the FoxxyCode UI in the system browser",
  "toolbar.action.devtools": "Open DevTools",
  "toolbar.action.devtools.desc": "Open the embedded webview developer tools",
  "toolbar.action.settings": "FoxxyCode Settings",
  "toolbar.action.settings.desc": "Configure FoxxyCode",

  // Notifications
  "notification.title.startFailed": "FoxxyCode failed to start",

  // Add to FoxxyCode (context menus)
  "addToChat.noFiles": "Select a file inside the workspace to add it to FoxxyCode.",

  // Binary validation
  "binary.error.notFound": "File not found: {0}",
  "binary.error.executeVersion": "Could not execute: {0} -v",
  "binary.error.executeHelp": "Could not execute: {0} http --help",
  "binary.error.leanBuild": "This is a lean build without HTTP/UI support. Use a full release binary (built with tags: http, ui, scheduler, memory).",
  "binary.ok.fullBuild": "OK — foxxycode {0} (full build)",
  "binary.ok.fullBuildCoddy": "OK — coddy {0} (full build)",

  // Native inline diffs
  "diff.notify.proposed.title": "FoxxyCode wants to edit {0}",
  "diff.notify.proposed.content": "Review the inline diff and accept or reject the change.",
  "diff.notify.applied.title": "Changes in {0}",
  "diff.action.accept": "Accept",
  "diff.action.reject": "Reject",
  "diff.review.stale": "This block changed. Open the diff again before rejecting it.",
  "diff.action.showDiff": "Show diff",
  "diff.window.before": "Before",
  "diff.window.after": "After",
};

type MessageKey = keyof typeof en;

const ru: Record<MessageKey, string> = {
  "download.errorSave": "Не удалось сохранить диаграмму: {0}",
  "settings.displayName": "FoxxyCode",
  "settings.label.binaryPath": "Путь к бинарнику (необязательно):",
  "settings.hint.binaryPath": "Оставьте пустым, чтобы использовать foxxycode, встроенный в расширение.",
  "settings.label.host": "Хост:",
  "settings.label.port": "Порт (0 = авто):",
  "settings.label.home": "Домашняя папка FoxxyCode (необязательно):",
  "settings.label.extraArgs": "Доп. аргументы:",
  "settings.checkbox.followTheme": "Подстраивать тему FoxxyCode UI под тему VS Code",
  "settings.checkbox.nativeDiffs": "Показывать нативные inline-диффы в редакторе при правках агента",
  "settings.checkbox.autoApprove": "Применять правки без запроса (дифф всё равно показывается, с возможностью отката)",
  "settings.status.noBinary": "Бинарник недоступен. Установите расширение или укажите корректный путь.",
  "settings.status.verifying": "Проверка бинарника FoxxyCode",

  "firstrun.body": "Бинарник агента foxxycode встроен в расширение FoxxyCode и готов к работе. Вид FoxxyCode в активити-баре запустит его автоматически. При необходимости настройте хост, порт, домашнюю папку FoxxyCode или путь к бинарнику в настройках.",
  "firstrun.openSettings": "Открыть настройки",
  "firstrun.dismiss": "Понятно",

  "process.status.starting": "Запуск FoxxyCode…",
  "process.status.restarting": "Перезапуск FoxxyCode…",
  "process.warning.coddySubsystems": "Coddy serve также запускает все gateway, scheduler и relay, включённые в config.yaml. Перезапуск backend или завершение расширения остановит и эти общие службы.",
  "binary.error.coddyVersion": "Coddy {0} не поддерживается. Выберите Coddy 1.4.60 или новее.",
  "process.indicator.launching": "FoxxyCode: запуск {0}:{1}…",
  "process.error.binaryNotFound": "Встроенный бинарник foxxycode не найден. Переустановите расширение FoxxyCode или укажите путь к бинарнику в настройках.",
  "process.error.exitedBeforeReady": "Процесс FoxxyCode завершился до готовности. Убедитесь, что бинарник полной сборки и в config.yaml указан корректный API-ключ провайдера.",
  "process.error.notReady": "FoxxyCode не стал готов за 30 с ({0})",
  "process.error.portInUse": "Порт {0} уже занят другим процессом. Освободите его или укажите порт 0 (авто) в Settings → Extensions → FoxxyCode.",
  "process.error.startFailed": "Не удалось запустить FoxxyCode",
  "process.error.startFailedPanel": "Не удалось запустить FoxxyCode: {0}",
  "process.button.retry": "Повторить",
  "process.button.openSettings": "Открыть настройки",
  "process.fallback.unavailable": "FoxxyCode недоступен. Проверьте путь к бинарнику и перезапустите.",
  "process.button.openUrl": "Открыть {0}",

  "toolbar.action.restart": "Перезапустить FoxxyCode",
  "toolbar.action.restart.desc": "Перезапустить сервер FoxxyCode",
  "toolbar.action.reload": "Обновить",
  "toolbar.action.reload.desc": "Перезагрузить страницу",
  "toolbar.action.openBrowser": "Открыть в браузере",
  "toolbar.action.openBrowser.desc": "Открыть интерфейс FoxxyCode в системном браузере",
  "toolbar.action.devtools": "Открыть DevTools",
  "toolbar.action.devtools.desc": "Открыть инструменты разработчика webview",
  "toolbar.action.settings": "Настройки FoxxyCode",
  "toolbar.action.settings.desc": "Настроить FoxxyCode",

  "notification.title.startFailed": "Не удалось запустить FoxxyCode",

  "addToChat.noFiles": "Выберите файл внутри рабочей области, чтобы добавить его в FoxxyCode.",

  "binary.error.notFound": "Файл не найден: {0}",
  "binary.error.executeVersion": "Не удалось выполнить: {0} -v",
  "binary.error.executeHelp": "Не удалось выполнить: {0} http --help",
  "binary.error.leanBuild": "Это lean-сборка без поддержки HTTP/UI. Используйте полный релизный бинарник (с тегами: http, ui, scheduler, memory).",
  "binary.ok.fullBuild": "OK — foxxycode {0} (полная сборка)",
  "binary.ok.fullBuildCoddy": "OK — coddy {0} (полная сборка)",

  "diff.notify.proposed.title": "FoxxyCode хочет изменить {0}",
  "diff.notify.proposed.content": "Просмотрите inline-дифф и примите или отклоните изменение.",
  "diff.notify.applied.title": "Изменения в {0}",
  "diff.action.accept": "Принять",
  "diff.action.reject": "Отклонить",
  "diff.review.stale": "Блок изменился. Откройте дифф заново перед отклонением.",
  "diff.action.showDiff": "Показать дифф",
  "diff.window.before": "До",
  "diff.window.after": "После",
};

const messages: Record<Locale, Record<MessageKey, string>> = { en, ru };

let currentLocale: Locale = "en";

/** Set the active locale used by `t()`. Called from extension activate() and on config change. */
export function setLocale(locale: Locale): void {
  currentLocale = locale;
}

/** SPA locale id passed as `?lang=` ("en" or "ru"). Same mapping as the IntelliJ plugin:
 *  explicit backend `ui.locale` wins, else the host environment language. */
export function spaLanguageCode(envLanguage: string): "en" | "ru" {
  return resolveLocale(envLanguage);
}

/** Format a message with `{0}`, `{1}`, … placeholders. */
export function t(key: string, ...params: unknown[]): string {
  const table = messages[currentLocale] ?? messages.en;
  const raw = (table as Record<string, string>)[key] ?? (messages.en as Record<string, string>)[key] ?? key;
  if (params.length === 0) return raw;
  return raw.replace(/\{(\d+)\}/g, (_m, idx: string) => {
    const i = Number(idx);
    return i >= 0 && i < params.length ? String(params[i] ?? "") : `{${idx}}`;
  });
}
