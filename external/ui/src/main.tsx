// First: it reads Telegram's launch parameters out of the address before
// anything else can see or rewrite the fragment (ui/telegram/launch.ts).
import "./ui/telegram/capture";
import React from "react";
import ReactDOM from "react-dom/client";
import "./styles.css";
import { App } from "./ui/App";
import { AppErrorBoundary } from "./ui/AppErrorBoundary";
import { ConfirmProvider } from "./ui/components/useConfirm";
import { ImageMenuHost } from "./ui/components/ImageMenu";
import { bootstrapUiThemeFromCookie } from "./ui/theme/uiTheme";
import { bootstrapUiEffects } from "./ui/theme/uiEffects";
import { installFoxxyCodeUiApi } from "./ui/theme/foxxycodeUiApi";
import { bootstrapUiLocaleFromUrlOrCookie } from "./ui/i18n/uiLocale";
import { initLocale } from "./ui/i18n/i18n";
import { I18nProvider } from "./ui/i18n/I18nProvider";
import { bootstrapDesktopFlag } from "./ui/desktopShell";
import { bootstrapEmbedFlag } from "./ui/embedShell";
import { installEmbedLocaleBridge } from "./ui/embedLocaleBridge";
import { installEmbedHostBridge } from "./ui/embedHostBridge";
import { installEmbedExternalLinks } from "./ui/embedExternalLinks";
import { installRemoteFetchShim } from "./ui/env/remoteEnv";
import { AuthGate } from "./ui/auth/AuthGate";
import { EnvScope } from "./ui/env/EnvScope";
import { startActiveHealthMonitor } from "./ui/env/activeHealth";
import { initTelegramMiniApp } from "./ui/telegram/miniApp";
import { registerServiceWorker } from "./ui/pwa/serviceWorker";
import { followThemeColor } from "./ui/pwa/themeColor";

// Install the remote fetch shim before anything renders so every /v1/* and /foxxycode/* request
// is routed to the selected environment (local origin by default).
installRemoteFetchShim();
bootstrapUiThemeFromCookie();
// After the theme: inside Telegram the theme follows Telegram's until the user
// picks one. Outside Telegram this does nothing.
initTelegramMiniApp();
const bootLocale = bootstrapUiLocaleFromUrlOrCookie();
initLocale(bootLocale);
installFoxxyCodeUiApi();
bootstrapDesktopFlag();
bootstrapEmbedFlag();
// After the embed flag: the IntelliJ panel defaults to reduced effects.
bootstrapUiEffects();
installEmbedLocaleBridge();
installEmbedHostBridge();
installEmbedExternalLinks();
startActiveHealthMonitor();
// The installed app's title bar takes the theme's colour (ui/pwa/themeColor.ts).
followThemeColor();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <AppErrorBoundary>
      <I18nProvider>
        {/* Inside I18nProvider so the dialog resolves in the active locale, and
            inside AppErrorBoundary so a crash in it is still caught. */}
        <ConfirmProvider>
          <AuthGate>
            <EnvScope><App /></EnvScope>
          </AuthGate>
          <ImageMenuHost />
        </ConfirmProvider>
      </I18nProvider>
    </AppErrorBoundary>
  </React.StrictMode>,
);

// Installable app and notifications (ui/pwa/): the service worker caches
// nothing, so it is registered once the page is up and never stands between
// the page and the server.
registerServiceWorker();
