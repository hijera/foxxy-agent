import * as vscode from "vscode";
import { ProcessManager, StartCancelledError } from "./process/processManager";
import { BackendKind, hasNativeIdeApi } from "./process/backendKind";
import { CoddyHookService, resolveCoddyHome } from "./hooks/hookService";
import type { ProxyEnv } from "./process/proxyEnv";
import { IdeDiffService } from "./diff/ideDiffService";
import { EditorStateService } from "./ide/editorStateService";
import { TerminalStateService } from "./ide/terminalStateService";
import { InlineCompletionService } from "./autocomplete/inlineCompletionService";
import { relativizeWorkspacePaths } from "./ide/projectRelativePaths";
import { resolveExisting, validateBinary } from "./binary/binaryResolver";
import { execCapture } from "./binary/execCapture";
import {
  FoxxyCodePanelController,
  MAX_PENDING_MENTIONS,
} from "./webview/panel";
import { formatPanelTitle, formatViewDescription } from "./webview/panelTitle";
import { showFirstRunIfNeeded, openWelcomeWalkthrough } from "./webview/firstRun";
import {
  onSettingsChanged,
  openSettingsUi,
  readHttpProxyEnv,
  readSettings,
  syncLocaleContext,
} from "./settings";
import { t, type Locale } from "./i18n/bundle";
import {
  fetchBackendLocale,
  initLocaleState,
  setEffectiveLocale,
} from "./i18n/localeState";
import { error, info, warn, withProgress } from "./notifications";

/** FoxxyCode VS Code extension — full port of the JetBrains plugin.
 *
 *  Contract (identical to the IntelliJ client, see ../README.md):
 *    1. Resolve the bundled foxxycode binary for the running platform:
 *         <extension>/foxxycode-bin/<goos>-<goarch>/foxxycode[.exe]
 *       or the `foxxycode.binaryPath` setting override.
 *    2. Start `foxxycode http` or `coddy serve` with the workspace and selected home
 *       on a free localhost port (port 0 => auto-pick).
 *    3. Poll `http://host:port/v1/models` until ready (30s), then point a
 *       WebviewPanel/WebviewView iframe at
 *       `http://host:port/?theme=<vscodeTheme>&lang=<lang>&embed=vscode`.
 *    4. With FoxxyCode subscribe to `GET /foxxycode/ide/events`; with Coddy
 *       intercept file edits through the synchronous ToolExecute hook.
 *    5. Dispose the child process on deactivate / window close.
 *
 *  Activation is lazy: the extension activates when the FoxxyCode sidebar view
 *  is opened (`onView:foxxycode.view`) or the Open Panel command is invoked
 *  (`onCommand:foxxycode.openPanel`). The server is started from inside the
 *  view/panel resolver so the controller always receives its base URL — this
 *  mirrors the working coddy-vscode extension and avoids the "infinite loading"
 *  race that an eager start-on-activate would cause. */

let processManager: ProcessManager | null = null;
let coddyHookService: CoddyHookService | null = null;
let diffService: IdeDiffService | null = null;
let editorStateService: EditorStateService | null = null;
let terminalStateService: TerminalStateService | null = null;
let inlineCompletionService: InlineCompletionService | null = null;
let viewProvider: FoxxyCodeViewProvider | null = null;
let editorPanel: vscode.WebviewPanel | null = null;
let editorPanelController: FoxxyCodePanelController | null = null;
let editorPanelDisposed = false;
let activationOutput: vscode.OutputChannel | null = null;
let currentUrl: string | null = null;
let backendGeneration = 0;
let activeBackendKind: BackendKind | null = null;
let activeCoddyHome: string | null = null;
/** Signature of the last-applied proxy env, so we only restart when it actually changes. */
let lastProxyEnvSig = "";
/** globalState key caching the last backend UI locale (for pre-boot strings). */
const CACHED_LOCALE_KEY = "foxxycode.cachedLocale";
/** Plugin version from the manifest, shown next to the panel/view title. */
let extensionVersion = "";
/** "Add to FoxxyCode" requests made before any webview existed; flushed into the
 *  sidebar controller as soon as VS Code resolves the view. */
let pendingMentions: string[] = [];

/** Apply a locale switch originating from the embedded SPA: adopt it and refresh
 *  extension chrome (command titles via the `foxxycode.locale` context key). The
 *  SPA already re-rendered itself, so we do NOT reload the iframe. */
function onSpaLocale(locale: Locale): void {
  setEffectiveLocale(locale);
  syncLocaleContext();
}

export function activate(context: vscode.ExtensionContext): void {
  activationOutput = vscode.window.createOutputChannel("FoxxyCode");
  context.subscriptions.push(activationOutput);
  extensionVersion = String(
    (context.extension?.packageJSON as { version?: unknown } | undefined)
      ?.version ?? "",
  );
  activationOutput.appendLine(
    `[foxxycode] activate (ext=${context.extensionPath}, version=${extensionVersion || "unknown"})`,
  );
  // Seed the UI language from the last known backend value so pre-boot strings
  // already match; the authoritative ui.locale is fetched once the server is up.
  initLocaleState(context.globalState.get(CACHED_LOCALE_KEY), (locale) => {
    void context.globalState.update(CACHED_LOCALE_KEY, locale);
  });
  syncLocaleContext();

  const workspaceRoot = currentWorkspaceRoot();
  const log = (line: string): void => activationOutput?.appendLine(line);

  const initialProxyEnv = readHttpProxyEnv();
  lastProxyEnvSig = proxyEnvSig(initialProxyEnv);
  processManager = new ProcessManager({
    extensionPath: context.extensionPath,
    workspaceRoot,
    settings: readSettings(),
    proxyEnv: initialProxyEnv,
    log,
  });
  coddyHookService = new CoddyHookService(
    context.extensionPath,
    workspaceRoot,
    () => readSettings().ideToolExecution,
    log,
  );

  // Activity bar webview view. The view provider owns the start flow so the
  // controller always gets its base URL (see class doc).
  viewProvider = new FoxxyCodeViewProvider(vscode.Uri.file(context.extensionPath), processManager, (url) => {
    currentUrl = url;
  });
  context.subscriptions.push(
    vscode.window.registerWebviewViewProvider("foxxycode.view", viewProvider, {
      webviewOptions: { retainContextWhenHidden: true },
    }),
  );

  // Commands (English + Russian palette variants share the same handlers).
  registerCommandPair(context, "foxxycode.openPanel", () => openEditorPanel(context));
  registerCommandPair(context, "foxxycode.restart", () => void restartActive());
  registerCommandPair(context, "foxxycode.reload", () => activeController()?.reload());
  registerCommandPair(context, "foxxycode.openInBrowser", () =>
    void activeController()?.openInBrowser(),
  );
  registerCommandPair(context, "foxxycode.openDevtools", () =>
    activeController()?.openDevtools(),
  );
  registerCommandPair(context, "foxxycode.openSettings", () => void openSettingsUi());
  registerCommandPair(context, "foxxycode.showLogs", () => activationOutput?.show());
  registerCommandPair(context, "foxxycode.showWelcome", () => void openWelcomeWalkthrough(true));
  registerCommandPair(context, "foxxycode.addToChat", (uri, uris) => addToChat(uri, uris));
  registerCommandPair(context, "foxxycode.verifyBinary", () => void verifyBinary(context));

  // Live locale refresh + re-read settings for the next process start.
  context.subscriptions.push(
    onSettingsChanged(() => {
      syncLocaleContext();
      // Re-snapshot settings so the next start()/restart() uses fresh values.
      const proxyEnv = readHttpProxyEnv();
      processManager?.updateLaunchOptions(readSettings(), proxyEnv);
      if (activeBackendKind) void configureBackend(activeBackendKind);
      // A live proxy change only takes effect on restart: the running process keeps its
      // spawn-time env. Restart automatically so the new proxy applies without user action.
      const sig = proxyEnvSig(proxyEnv);
      if (sig !== lastProxyEnvSig && processManager?.isRunning) {
        void restartActive();
      }
      lastProxyEnvSig = sig;
      activeController()?.refresh();
    }),
  );

  // First-run info message (non-blocking).
  void showFirstRunIfNeeded(context);
}

export async function deactivate(): Promise<void> {
  backendGeneration++;
  activeBackendKind = null;
  activeCoddyHome = null;
  diffService?.dispose();
  editorStateService?.dispose();
  terminalStateService?.dispose();
  inlineCompletionService?.dispose();
  await coddyHookService?.stop();
  processManager?.dispose();
  editorPanelController?.dispose();
  viewProvider?.controller?.dispose();
}

// ---- helpers ---------------------------------------------------------------

/** Register `id` and `id.ru` with the same handler (Russian palette title variant). */
function registerCommandPair(
  context: vscode.ExtensionContext,
  id: string,
  handler: (...args: unknown[]) => unknown,
): void {
  context.subscriptions.push(
    vscode.commands.registerCommand(id, handler),
    vscode.commands.registerCommand(`${id}.ru`, handler),
  );
}

/** Returns the controller for the currently focused webview (editor panel takes
 *  precedence over the activity bar view), or `null` if neither is ready. */
function activeController(): FoxxyCodePanelController | null {
  if (editorPanelController && editorPanel && !editorPanelDisposed) return editorPanelController;
  return viewProvider?.controller ?? null;
}

/** Every live webview shares the same backend, including a retained hidden view. */
function panelControllers(): FoxxyCodePanelController[] {
  const controllers: FoxxyCodePanelController[] = [];
  if (editorPanelController && editorPanel && !editorPanelDisposed) controllers.push(editorPanelController);
  if (viewProvider?.controller) controllers.push(viewProvider.controller);
  return controllers;
}

/** Order-independent signature of a proxy env, used to detect proxy setting changes. */
function proxyEnvSig(env: ProxyEnv): string {
  return Object.entries(env)
    .filter(([, v]) => v)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([k, v]) => `${k}=${v}`)
    .join("\n");
}

function currentWorkspaceRoot(): string | undefined {
  const folders = vscode.workspace.workspaceFolders;
  return folders && folders.length > 0 ? folders[0].uri.fsPath : undefined;
}

// ---- "Add to FoxxyCode" ------------------------------------------------------

/** Hands workspace-relative paths to the active webview as `@`-mentions and
 *  brings it into view. Without a webview yet (sidebar never opened), the paths
 *  are queued and the sidebar view is focused so VS Code resolves it; the
 *  provider flushes the queue into the new controller. Mirrors
 *  `FoxxyCodeAddFileAction.kt` + `FoxxyCodeBrowserPanel.requestInsertFileMentions`. */
function requestInsertFileMentions(rels: readonly string[]): void {
  if (rels.length === 0) return;
  const controller = activeController();
  if (controller) {
    controller.insertFileMentions(rels);
    if (controller === editorPanelController && editorPanel) {
      editorPanel.reveal(undefined, true);
    } else {
      void vscode.commands.executeCommand("foxxycode.view.focus");
    }
    return;
  }
  pendingMentions.push(...rels);
  if (pendingMentions.length > MAX_PENDING_MENTIONS) {
    pendingMentions = pendingMentions.slice(-MAX_PENDING_MENTIONS);
  }
  void vscode.commands.executeCommand("foxxycode.view.focus");
}

/** Command handler. VS Code passes `(uri, uris)` from the Explorer (multi-select
 *  aware), the tab context menu and the editor context menu; from the palette
 *  it passes nothing, so the active editor's file is used. */
function addToChat(uri: unknown, uris: unknown): void {
  const list: unknown[] =
    Array.isArray(uris) && uris.length > 0
      ? uris
      : uri
        ? [uri]
        : [vscode.window.activeTextEditor?.document.uri];
  const files = list
    .filter((u): u is vscode.Uri => u instanceof vscode.Uri && u.scheme === "file")
    .map((u) => u.fsPath);
  // Relative to the first workspace folder on purpose: that is the backend's
  // `--cwd`, so the mention resolves on the server.
  const rels = relativizeWorkspacePaths(currentWorkspaceRoot(), files);
  if (rels.length === 0) {
    void info(t("addToChat.noFiles"));
    return;
  }
  activationOutput?.appendLine(`[foxxycode] add to chat: ${rels.join(", ")}`);
  requestInsertFileMentions(rels);
}

// ---- "Verify Binary" ---------------------------------------------------------

/** Runs the same checks as the IntelliJ settings page's Verify button (file
 *  exists, `-v` runs, `http --help` shows a full build) and reports the result
 *  as a notification. An explicit override is verified as typed, without
 *  falling back to the bundled binary, so a wrong path is reported as such. */
async function verifyBinary(context: vscode.ExtensionContext): Promise<void> {
  const override = readSettings().binaryPath.trim();
  const bin = override || resolveExisting(context.extensionPath, "");
  const openSettingsLabel = t("process.button.openSettings");
  const offerSettings = (choice: string | undefined): void => {
    if (choice === openSettingsLabel) void openSettingsUi();
  };
  if (!bin) {
    void warn(t("settings.status.noBinary"), openSettingsLabel).then(offerSettings);
    return;
  }
  const result = await withProgress(t("settings.status.verifying"), () =>
    validateBinary(bin, execCapture, t),
  );
  activationOutput?.appendLine(`[foxxycode] verify ${bin}: ${result.message}`);
  if (result.ok) {
    void info(result.message);
  } else {
    void warn(result.message, openSettingsLabel).then(offerSettings);
  }
}

function showStartFailedNotification(msg: string): void {
  void error(
    `${t("notification.title.startFailed")} — ${msg}`,
    t("process.button.openSettings"),
  ).then((choice) => {
    if (choice === t("process.button.openSettings")) {
      void openSettingsUi();
    }
  });
}

async function configureBackend(kind: BackendKind, notifySharedServices = false): Promise<void> {
  if (!coddyHookService) return;
  try {
    if (kind === BackendKind.CODDY) {
      if (notifySharedServices) void warn(t("process.warning.coddySubsystems"));
      const home = activeCoddyHome ?? resolveCoddyHome(readSettings().home, currentWorkspaceRoot());
      await coddyHookService.start(home);
    } else {
      await coddyHookService.stop();
    }
  } catch (e) {
    // A malformed user hooks.json disables IDE execution, not the whole panel.
    activationOutput?.appendLine(`[foxxycode] Coddy IDE hooks unavailable: ${String(e)}`);
  }
}

function startNativeServices(baseUrl: string, kind: BackendKind): void {
  if (!hasNativeIdeApi(kind)) {
    stopNativeServices();
    return;
  }
  const log = (line: string): void => activationOutput?.appendLine(line);
  diffService ??= new IdeDiffService(currentWorkspaceRoot(), log);
  editorStateService ??= new EditorStateService(currentWorkspaceRoot(), log);
  terminalStateService ??= new TerminalStateService(log);
  inlineCompletionService ??= new InlineCompletionService(log);
  diffService.startIfNeeded(baseUrl);
  editorStateService.startIfNeeded(baseUrl);
  terminalStateService.startIfNeeded(baseUrl);
  inlineCompletionService.startIfNeeded(baseUrl);
}

function stopNativeServices(): void {
  diffService?.dispose();
  diffService = null;
  editorStateService?.dispose();
  editorStateService = null;
  terminalStateService?.dispose();
  terminalStateService = null;
  inlineCompletionService?.dispose();
  inlineCompletionService = null;
}

/** Start or restart the server with a notification progress indicator. */
async function startServer(mode: "start" | "restart"): Promise<{ baseUrl: string; kind: BackendKind }> {
  if (!processManager) throw new Error(t("process.error.startFailed"));
  const pm = processManager;
  let progressReport: ((increment: number, message?: string) => void) | null = null;
  (pm as any).opts.onLaunching = (host: string, port: number) => {
    progressReport?.(0, t("process.indicator.launching", host, String(port)));
  };

  const title = mode === "restart" ? t("process.status.restarting") : t("process.status.starting");
  return withProgress(title, async (report) => {
    progressReport = report;
    return mode === "restart" ? pm.restart() : pm.start();
  });
}

/** Shared start flow used by both the sidebar view and the editor panel.
 *  Shows a status message, starts the server, points the controller at it,
 *  and wires the diff service. On error, shows an error view with Retry. */
async function startController(controller: FoxxyCodePanelController): Promise<void> {
  const generation = backendGeneration;
  controller.showStatus(t("process.status.starting"));
  try {
    const { baseUrl, kind } = await startServer("start");
    if (generation !== backendGeneration) return;
    activeCoddyHome = kind === BackendKind.CODDY ? resolveCoddyHome(readSettings().home, currentWorkspaceRoot()) : null;
    await configureBackend(kind, true);
    activeBackendKind = kind;
    if (generation !== backendGeneration) return;
    // Adopt the backend UI language before the first iframe render so its
    // `?lang=` and the extension chrome agree from the first frame.
    await fetchBackendLocale(baseUrl, kind);
    if (generation !== backendGeneration) return;
    syncLocaleContext();
    await controller.setBaseUrl(baseUrl);
    if (generation !== backendGeneration) return;
    startNativeServices(baseUrl, kind);
  } catch (e) {
    if (e instanceof StartCancelledError || generation !== backendGeneration) return;
    const msg = (e as Error).message ?? String(e);
    activationOutput?.appendLine(`[foxxycode] start failed: ${msg}`);
    controller.showError(t("process.error.startFailedPanel", msg));
    showStartFailedNotification(msg);
  }
}

/** Restart the shared server and rebase every surviving webview to its new URL. */
async function restartActive(): Promise<void> {
  if (!processManager) return;
  if (panelControllers().length === 0) return;
  const generation = ++backendGeneration;
  for (const controller of panelControllers()) controller.showStatus(t("process.status.restarting"));
  try {
    const { baseUrl, kind } = await startServer("restart");
    if (generation !== backendGeneration) return;
    activeCoddyHome = kind === BackendKind.CODDY ? resolveCoddyHome(readSettings().home, currentWorkspaceRoot()) : null;
    await configureBackend(kind, true);
    activeBackendKind = kind;
    if (generation !== backendGeneration) return;
    await fetchBackendLocale(baseUrl, kind);
    if (generation !== backendGeneration) return;
    syncLocaleContext();
    // Re-read the controllers after the await: a tab may have closed, or a
    // sidebar may have opened while the replacement was becoming ready.
    await Promise.all(panelControllers().map((controller) => controller.setBaseUrl(baseUrl)));
    if (generation !== backendGeneration) return;
    startNativeServices(baseUrl, kind);
  } catch (e) {
    if (e instanceof StartCancelledError || generation !== backendGeneration) return;
    const msg = (e as Error).message ?? String(e);
    activationOutput?.appendLine(`[foxxycode] restart failed: ${msg}`);
    for (const controller of panelControllers()) controller.showError(t("process.error.startFailedPanel", msg));
    showStartFailedNotification(msg);
  }
}

function openEditorPanel(context: vscode.ExtensionContext): void {
  if (editorPanel && !editorPanelDisposed) {
    editorPanel.reveal(vscode.ViewColumn.Active);
    return;
  }
  const panel = vscode.window.createWebviewPanel(
    "foxxycode.panel",
    formatPanelTitle(extensionVersion),
    vscode.ViewColumn.Active,
    {
      enableScripts: true,
      enableForms: true,
      retainContextWhenHidden: true,
    },
  );
  editorPanel = panel;
  editorPanelDisposed = false;
  editorPanelController?.dispose();
  editorPanelController = new FoxxyCodePanelController(panel.webview, panel, {
    extensionUri: context.extensionUri,
    onUrl: (url) => {
      currentUrl = url;
    },
    onRetry: () => void startController(editorPanelController!),
    onOpenSettings: () => void openSettingsUi(),
    onSpaLocale,
    log: (line) => activationOutput?.appendLine(line),
  });
  // Surface the editor-panel toolbar buttons (gated by `foxxycode.editorPanelActive`).
  void vscode.commands.executeCommand("setContext", "foxxycode.editorPanelActive", true);
  panel.onDidChangeViewState((e) => {
    if (e.webviewPanel.visible) terminalStateService?.requestScreenCapture("panel-visible");
  });
  panel.onDidDispose(() => {
    editorPanelController?.dispose();
    editorPanelController = null;
    editorPanel = null;
    editorPanelDisposed = true;
    void vscode.commands.executeCommand("setContext", "foxxycode.editorPanelActive", false);
  });
  // If the server is already running (sidebar view opened first), reuse its URL;
  // otherwise boot the server now from the panel resolver.
  if (processManager?.baseUrl) {
    void editorPanelController.setBaseUrl(processManager.baseUrl);
  } else {
    void startController(editorPanelController);
  }
}

// ---- view provider for the activitybar webview view -------------------------

class FoxxyCodeViewProvider implements vscode.WebviewViewProvider {
  public controller: FoxxyCodePanelController | null = null;

  constructor(
    private readonly extensionUri: vscode.Uri,
    private readonly server: ProcessManager,
    private readonly onUrl: (url: string) => void,
  ) {}

  resolveWebviewView(view: vscode.WebviewView): void {
    // VS Code renders the description dimmed right after the view name, so the
    // header reads "FOXXYCODE  0.3.0" next to the toolbar buttons.
    view.description = formatViewDescription(extensionVersion);
    this.controller = new FoxxyCodePanelController(view.webview, view, {
      extensionUri: this.extensionUri,
      onUrl: this.onUrl,
      onRetry: () => void this.start(),
      onOpenSettings: () => void openSettingsUi(),
      onSpaLocale,
      log: (line) => activationOutput?.appendLine(line),
    });
    // "Add to FoxxyCode" may have been invoked before the view existed.
    if (pendingMentions.length > 0) {
      const queued = pendingMentions;
      pendingMentions = [];
      this.controller.insertFileMentions(queued);
    }
    view.onDidChangeVisibility(() => {
      if (view.visible) terminalStateService?.requestScreenCapture("view-visible");
    });
    void this.start();
  }

  /** Start the server (if needed) and show the embedded UI in this view. */
  async start(): Promise<void> {
    const controller = this.controller;
    if (!controller || !processManager) return;
    const generation = backendGeneration;
    controller.showStatus(t("process.status.starting"));
    try {
      const { baseUrl, kind } = await startServer("start");
      if (generation !== backendGeneration) return;
      activeCoddyHome = kind === BackendKind.CODDY ? resolveCoddyHome(readSettings().home, currentWorkspaceRoot()) : null;
      await configureBackend(kind, true);
      activeBackendKind = kind;
      if (generation !== backendGeneration) return;
      await fetchBackendLocale(baseUrl, kind);
      if (generation !== backendGeneration) return;
      syncLocaleContext();
      await controller.setBaseUrl(baseUrl);
      if (generation !== backendGeneration) return;
      startNativeServices(baseUrl, kind);
    } catch (e) {
      if (e instanceof StartCancelledError || generation !== backendGeneration) return;
      const msg = (e as Error).message ?? String(e);
      activationOutput?.appendLine(`[foxxycode] start failed: ${msg}`);
      controller.showError(t("process.error.startFailedPanel", msg));
      showStartFailedNotification(msg);
    }
  }
}
