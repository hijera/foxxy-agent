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

/** A newer start or an explicit stop superseded this launch. */
export class StartCancelledError extends Error {
  constructor() {
    super("FoxxyCode startup cancelled");
    this.name = "StartCancelledError";
  }
}

/** Owns either the per-workspace `foxxycode http` subprocess or a connection to
 *  the background `foxxycode serve` shared by every editor window. */
export class ProcessManager {
  private child: ChildProcess | null = null;
  private _baseUrl: string | null = null;
  private starting: Promise<StartResult> | null = null;
  private sharedAttached = false;
  private launchGeneration = 0;
  private cancelStart: (() => void) | null = null;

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
    this.stopInternal();
    const generation = this.launchGeneration;
    const cancelled = new Promise<never>((_, reject) => {
      this.cancelStart = () => reject(new StartCancelledError());
    });
    const pending = Promise.race([this.startAndWait(generation), cancelled]).finally(() => {
      if (this.starting === pending) {
        this.starting = null;
        this.cancelStart = null;
      }
    });
    this.starting = pending;
    return pending;
  }

  async restart(): Promise<StartResult> {
    if (this.starting) return this.starting;
    if (this.opts.settings.sharedServer) {
      const pending = this.restartShared().finally(() => {
        if (this.starting === pending) this.starting = null;
      });
      this.starting = pending;
      return pending;
    }
    const pending = this.restartOwned().finally(() => {
      if (this.starting === pending) this.starting = null;
    });
    this.starting = pending;
    return pending;
  }

  private async restartOwned(): Promise<StartResult> {
    this.stopInternal();
    return this.start();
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
    return this.start();
  }

  private requireBinary(): string {
    const { settings, extensionPath } = this.opts;
    const binary = resolveExisting(extensionPath, settings.binaryPath);
    if (!binary) throw new Error(t("process.error.binaryNotFound"));
    return binary;
  }

  private async startAndWait(generation: number): Promise<StartResult> {
    if (this.opts.settings.sharedServer) return this.startShared(generation);

    const { settings, workspaceRoot, log } = this.opts;
    const binary = this.requireBinary();
    const port = await pickFreePort(settings.port);
    this.assertCurrentLaunch(generation);
    const host = settings.host && settings.host.trim() !== "" ? settings.host.trim() : "127.0.0.1";
    // A fixed port can simply be taken - by another VS Code window (the setting
    // is user-wide while the process is per workspace) or by the previous
    // backend that an extension update is still shutting down.
    if (settings.port >= 1 && settings.port <= 65535 && !(await awaitPortAvailable(port, host))) {
      this.assertCurrentLaunch(generation);
      log?.(`[foxxycode] fixed port ${host}:${port} is in use`);
      throw new Error(t("process.error.portInUse", String(port)));
    }
    this.assertCurrentLaunch(generation);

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
        if (this.child === child) {
          this.child = null;
          this._baseUrl = null;
        }
        reject(new Error(`${t("process.error.exitedBeforeReady")} — ${err.message}`));
      });
      child.on("exit", (code) => {
        log?.(`[foxxycode] process exited code=${code}`);
        // A stopped backend may exit after its replacement has already spawned.
        // Its callback owns only its own launch, never the replacement's state.
        if (this.child === child) {
          this.child = null;
          this._baseUrl = null;
        }
        reject(new Error(t("process.error.exitedBeforeReady")));
      });

      void this.waitForReady(baseUrl, child, generation)
        .then(() => {
          this.assertLiveChild(child, generation);
          this._baseUrl = baseUrl;
          resolve({ baseUrl });
        })
        .catch((e: Error) => {
          if (this.child === child) {
            this.child = null;
            this._baseUrl = null;
            if (!child.killed) {
              try {
                child.kill();
              } catch {
                // Preserve the startup failure if termination also fails.
              }
            }
          }
          reject(e);
        });
    });
  }

  private async startShared(generation: number): Promise<StartResult> {
    const { settings, workspaceRoot, log } = this.opts;
    const binary = this.requireBinary();
    const host = settings.host.trim() || "127.0.0.1";
    const port = settings.port > 0 ? settings.port : DEFAULT_SHARED_PORT;
    const baseUrl = `http://${host}:${port}/`;
    this.sharedAttached = true;
    this.opts.onLaunching?.(host, port);

    try {
      const initial = await probeSharedServer(baseUrl);
      this.assertCurrentLaunch(generation);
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
      this.assertCurrentLaunch(generation);
      if (launched.stdout.trim()) log?.(`[foxxycode] ${launched.stdout.trim()}`);
      await this.waitForSharedReady(baseUrl, generation);
      this._baseUrl = baseUrl;
      return { baseUrl };
    } catch (e) {
      if (generation === this.launchGeneration) {
        this.sharedAttached = false;
        this._baseUrl = null;
      }
      throw e;
    }
  }

  private async waitForSharedReady(baseUrl: string, generation: number): Promise<void> {
    const deadline = Date.now() + 30_000;
    let lastError = "timeout";
    while (Date.now() < deadline) {
      this.assertCurrentLaunch(generation);
      const probe = await probeSharedServer(baseUrl);
      this.assertCurrentLaunch(generation);
      if (probe === "ready") return;
      if (probe === "outdated") throw new Error(t("process.error.sharedOutdated"));
      await sleep(300);
    }
    throw new Error(t("process.error.notReady", lastError));
  }

  /** Polls `GET /v1/models` until 2xx-4xx (server accepting requests), 30s deadline. */
  private async waitForReady(baseUrl: string, child: ChildProcess, generation: number): Promise<void> {
    const probe = baseUrl + "v1/models";
    const deadline = Date.now() + 30_000;
    let lastError = "timeout";
    while (Date.now() < deadline) {
      this.assertLiveChild(child, generation);
      try {
        const res = await httpGet(probe, 1500);
        if (res.status >= 200 && res.status <= 499) {
          this.assertLiveChild(child, generation);
          return;
        }
      } catch (e) {
        this.assertCurrentLaunch(generation);
        lastError = (e as Error).message ?? String(e);
      }
      await sleep(300);
    }
    throw new Error(t("process.error.notReady", lastError));
  }

  private assertCurrentLaunch(generation: number): void {
    if (generation !== this.launchGeneration) throw new StartCancelledError();
  }

  private assertLiveChild(child: ChildProcess, generation: number): void {
    this.assertCurrentLaunch(generation);
    if (this.child !== child || child.killed || child.exitCode !== null || child.signalCode !== null) {
      throw new Error(t("process.error.exitedBeforeReady"));
    }
  }

  stop(): void {
    this.stopInternal();
  }

  private stopInternal(): void {
    const shared = this.sharedAttached;
    this.sharedAttached = false;
    this.launchGeneration++;
    const cancel = this.cancelStart;
    this.cancelStart = null;
    this.starting = null;
    cancel?.();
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
