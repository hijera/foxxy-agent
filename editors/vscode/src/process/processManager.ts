import { ChildProcess, spawn } from "child_process";
import { httpGet } from "../util/http";
import { awaitPortAvailable, pickFreePort } from "./portUtil";
import { resolveExisting } from "../binary/binaryResolver";
import { FoxxyCodeSettings } from "../settings";
import { t } from "../i18n/bundle";
import { ProxyEnv, withProxyEnv } from "./proxyEnv";
import { execCapture } from "../binary/execCapture";

export interface ProcessManagerOptions {
  extensionPath: string;
  workspaceRoot: string | undefined;
  /** Snapshot of settings at the moment of `start()`/`restart()`. */
  settings: FoxxyCodeSettings;
  /** Proxy variables derived from the editor's HTTP proxy settings. */
  proxyEnv?: ProxyEnv;
  /** Logger sink; lines from foxxycode stdout/stderr are forwarded here. */
  log?: (line: string) => void;
  /** Called once host/port are known, before readiness polling begins. */
  onLaunching?: (host: string, port: number) => void;
}

export interface StartResult {
  baseUrl: string;
}

const DEFAULT_SHARED_PORT = 12345;
const WORKSPACE_HEADER = "X-FoxxyCode-Workspace";

type SharedProbe = "ready" | "outdated" | "unavailable";

/** Owns either the per-workspace `foxxycode http` subprocess or a connection to
 *  the background `foxxycode serve` shared by every editor window. */
export class ProcessManager {
  private child: ChildProcess | null = null;
  private _baseUrl: string | null = null;
  private starting: Promise<StartResult> | null = null;
  private sharedAttached = false;
  /** Rejects the in-flight `startAndWait` when spawn fails or the process exits early. */
  private startPromiseReject: ((e: Error) => void) | null = null;

  constructor(private readonly opts: ProcessManagerOptions) {}

  updateLaunchOptions(settings: FoxxyCodeSettings, proxyEnv?: ProxyEnv): void {
    this.opts.settings = settings;
    this.opts.proxyEnv = proxyEnv;
  }

  get baseUrl(): string | null {
    return this._baseUrl;
  }

  get isRunning(): boolean {
    if (this.sharedAttached) return this._baseUrl !== null;
    return this.child !== null && !this.child.killed;
  }

  /** Resolves once the server is ready; concurrent callers share the same in-flight start. */
  async start(): Promise<StartResult> {
    if (this.isRunning && this._baseUrl) return { baseUrl: this._baseUrl };
    if (this.starting) return this.starting;
    this.starting = this.startAndWait().finally(() => {
      this.starting = null;
    });
    return this.starting;
  }

  async restart(): Promise<StartResult> {
    if (this.starting) return this.starting;
    this.starting = (this.opts.settings.sharedServer ? this.restartShared() : this.restartOwned()).finally(() => {
      this.starting = null;
    });
    return this.starting;
  }

  private async restartOwned(): Promise<StartResult> {
    this.stop();
    return this.startAndWait();
  }

  private async restartShared(): Promise<StartResult> {
    const binary = this.requireBinary();
    const { settings, log } = this.opts;
    const args = ["serve", "stop"];
    if (settings.home.trim()) args.push("--home", settings.home.trim());
    const result = await execCapture(
      binary,
      args,
      50_000,
      withProxyEnv(process.env, this.opts.proxyEnv ?? {}),
    );
    if (result.stdout.trim()) log?.(`[foxxycode] ${result.stdout.trim()}`);
    this.stopInternal();
    return this.startShared();
  }

  private requireBinary(): string {
    const { settings, extensionPath } = this.opts;
    const binary = resolveExisting(extensionPath, settings.binaryPath);
    if (!binary) throw new Error(t("process.error.binaryNotFound"));
    return binary;
  }

  private async startAndWait(): Promise<StartResult> {
    this.stopInternal();
    if (this.opts.settings.sharedServer) return this.startShared();

    const { settings, workspaceRoot, log } = this.opts;
    const binary = this.requireBinary();

    const port = await pickFreePort(settings.port);
    const host = settings.host && settings.host.trim() !== "" ? settings.host.trim() : "127.0.0.1";
    // A fixed port can simply be taken - by another VS Code window (the setting
    // is user-wide while the process is per workspace) or by the previous
    // backend that an extension update is still shutting down.
    if (settings.port >= 1 && settings.port <= 65535 && !(await awaitPortAvailable(port, host))) {
      log?.(`[foxxycode] fixed port ${host}:${port} is in use`);
      throw new Error(t("process.error.portInUse", String(port)));
    }

    log?.(`[foxxycode] launching ${host}:${port}`);
    this.opts.onLaunching?.(host, port);

    const args = ["http", "-H", host, "-P", String(port)];
    if (workspaceRoot) args.push("--cwd", workspaceRoot);
    if (settings.home && settings.home.trim() !== "") args.push("--home", settings.home.trim());
    args.push(`--plan-no-self-run=${settings.planNoSelfRun ? "true" : "false"}`);
    if (settings.extraArgs && settings.extraArgs.trim() !== "") {
      args.push(...splitArgs(settings.extraArgs));
    }

    log?.(`[foxxycode] launching ${binary} ${args.join(" ")}`);
    const child = spawn(binary, args, {
      cwd: workspaceRoot ?? undefined,
      env: withProxyEnv(process.env, this.opts.proxyEnv ?? {}),
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
    });
    this.child = child;

    const baseUrl = `http://${host}:${port}/`;

    return new Promise<StartResult>((resolve, reject) => {
      this.startPromiseReject = reject;

      child.stdout.on("data", (chunk: Buffer) => {
        for (const line of chunk.toString("utf8").split(/\r?\n/)) {
          if (line.length) log?.(`[foxxycode] ${line}`);
        }
      });
      child.stderr.on("data", (chunk: Buffer) => {
        for (const line of chunk.toString("utf8").split(/\r?\n/)) {
          if (line.length) log?.(`[foxxycode] ${line}`);
        }
      });
      child.on("error", (err: Error) => {
        log?.(`[foxxycode] spawn error: ${err.message}`);
        this.child = null;
        this._baseUrl = null;
        this.rejectStartPromise(
          new Error(`${t("process.error.exitedBeforeReady")} — ${err.message}`),
        );
      });
      child.on("exit", (code) => {
        log?.(`[foxxycode] process exited code=${code}`);
        this.child = null;
        this._baseUrl = null;
        if (this.startPromiseReject) {
          this.rejectStartPromise(new Error(t("process.error.exitedBeforeReady")));
        }
      });

      void this.waitForReady(baseUrl)
        .then(() => {
          this.startPromiseReject = null;
          this._baseUrl = baseUrl;
          resolve({ baseUrl });
        })
        .catch((e: Error) => {
          this.rejectStartPromise(e);
        });
    });
  }

  private async startShared(): Promise<StartResult> {
    const { settings, workspaceRoot, log } = this.opts;
    const binary = this.requireBinary();
    const host = settings.host.trim() || "127.0.0.1";
    const port = settings.port > 0 ? settings.port : DEFAULT_SHARED_PORT;
    const baseUrl = `http://${host}:${port}/`;
    this.sharedAttached = true;
    this.opts.onLaunching?.(host, port);

    const initial = await probeSharedServer(baseUrl);
    if (initial === "outdated") throw new Error(t("process.error.sharedOutdated"));
    if (initial === "ready") {
      this._baseUrl = baseUrl;
      log?.(`[foxxycode] attached to shared server ${host}:${port}`);
      return { baseUrl };
    }

    const args = ["serve", "--daemon", "-H", host, "-P", String(port)];
    if (workspaceRoot) args.push("--cwd", workspaceRoot);
    if (settings.home.trim()) args.push("--home", settings.home.trim());
    args.push(`--plan-no-self-run=${settings.planNoSelfRun ? "true" : "false"}`);
    if (settings.extraArgs.trim()) args.push(...splitArgs(settings.extraArgs));

    log?.(`[foxxycode] launching shared ${binary} ${args.join(" ")}`);
    const launched = await execCapture(
      binary,
      args,
      30_000,
      withProxyEnv(process.env, this.opts.proxyEnv ?? {}),
    );
    if (launched.stdout.trim()) log?.(`[foxxycode] ${launched.stdout.trim()}`);
    try {
      await this.waitForReady(baseUrl, true);
      this._baseUrl = baseUrl;
      return { baseUrl };
    } catch (e) {
      this.sharedAttached = false;
      this._baseUrl = null;
      const detail = launched.stdout.trim();
      if (detail) throw new Error(`${(e as Error).message}\n\n${detail}`);
      throw e;
    }
  }

  private async waitForReady(baseUrl: string, shared = false): Promise<void> {
    const deadline = Date.now() + 30_000;
    let lastError = "timeout";
    while (Date.now() < deadline) {
      if (!shared && !this.isRunning) {
        throw new Error(t("process.error.exitedBeforeReady"));
      }
      try {
        if (shared) {
          const probe = await probeSharedServer(baseUrl);
          if (probe === "ready") return;
          if (probe === "outdated") throw new Error(t("process.error.sharedOutdated"));
        } else {
          const res = await httpGet(baseUrl + "v1/models", 1500);
          if (res.status >= 200 && res.status <= 499) return;
        }
      } catch (e) {
        lastError = (e as Error).message ?? String(e);
        if (shared && lastError === t("process.error.sharedOutdated")) throw e;
      }
      await sleep(300);
    }
    throw new Error(t("process.error.notReady", lastError));
  }

  private rejectStartPromise(err: Error): void {
    const rej = this.startPromiseReject;
    this.startPromiseReject = null;
    rej?.(err);
  }

  stop(): void {
    this.stopInternal();
  }

  private stopInternal(): void {
    const shared = this.sharedAttached;
    this.sharedAttached = false;
    const c = this.child;
    this.child = null;
    this._baseUrl = null;
    // A shared daemon belongs to every window, not to this extension host.
    if (!shared && c && !c.killed) {
      try {
        c.kill();
      } catch {
        // ignore
      }
    }
  }

  dispose(): void {
    this.stopInternal();
  }
}

async function probeSharedServer(baseUrl: string): Promise<SharedProbe> {
  try {
    const res = await httpGet(baseUrl + "foxxycode/project", 1500);
    if (res.status !== 200) return "unavailable";
    const body = JSON.parse(res.body) as { object?: unknown; workspace_header?: unknown };
    if (body.object !== "foxxycode.project") return "unavailable";
    return body.workspace_header === WORKSPACE_HEADER ? "ready" : "outdated";
  } catch {
    return "unavailable";
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/** Naive shell-style splitter for the `foxxycode.extraArgs` string. */
function splitArgs(s: string): string[] {
  const out: string[] = [];
  const re = /"([^"]*)"|'([^']*)'|(\S+)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(s)) !== null) {
    out.push(m[1] ?? m[2] ?? m[3]);
  }
  return out;
}
