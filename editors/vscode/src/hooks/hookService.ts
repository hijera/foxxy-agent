import * as http from "node:http";
import { randomUUID } from "node:crypto";
import { homedir } from "node:os";
import path from "node:path";
import { installHooks, removeHooks } from "./definitionInstaller";
import { CoddyToolExecutor, type HookPayload } from "./toolExecutor";

export class CoddyHookService {
  private readonly id = randomUUID();
  private readonly token = randomUUID();
  private server: http.Server | null = null;
  private home: string | null = null;
  private transition: Promise<unknown> = Promise.resolve();
  private readonly connections = new Set<import("node:net").Socket>();
  private readonly executor: CoddyToolExecutor;
  private readonly requests = new Set<AbortController>();

  constructor(
    extensionPath: string,
    workspaceRoot: string | undefined,
    enabled: () => boolean,
    private readonly log?: (line: string) => void,
    private readonly script = path.join(extensionPath, "out", "hooks", "hookProcess.js"),
  ) {
    this.executor = new CoddyToolExecutor(workspaceRoot, enabled);
  }

  start(home: string): Promise<void> {
    return this.enqueue(() => this.startNow(home));
  }

  stop(): Promise<void> {
    return this.enqueue(() => this.stopNow());
  }

  private enqueue(operation: () => Promise<void>): Promise<void> {
    const run = this.transition.then(operation, operation);
    this.transition = run.catch(() => undefined);
    return run;
  }

  private async startNow(home: string): Promise<void> {
    if (this.server && this.home === home) {
      const address = this.server.address();
      if (address && typeof address !== "string") {
        await installHooks(home, {
          id: this.id,
          executable: process.execPath,
          script: this.script,
          url: `http://127.0.0.1:${address.port}/`,
          token: this.token,
        });
      }
      return;
    }
    await this.stopNow();
    const server = http.createServer((req, res) => void this.answer(req, res));
    server.on("connection", (socket) => {
      this.connections.add(socket);
      socket.on("close", () => this.connections.delete(socket));
    });
    await new Promise<void>((resolve, reject) => {
      server.once("error", reject);
      server.listen(0, "127.0.0.1", () => resolve());
    });
    const address = server.address();
    if (!address || typeof address === "string") {
      server.close();
      throw new Error("Coddy hook server has no TCP address");
    }
    this.server = server;
    this.home = home;
    try {
      await installHooks(home, {
        id: this.id,
        executable: process.execPath,
        script: this.script,
        url: `http://127.0.0.1:${address.port}/`,
        token: this.token,
      });
    } catch (error) {
      await this.stopNow();
      throw error;
    }
  }

  private async stopNow(): Promise<void> {
    const server = this.server;
    const home = this.home;
    this.server = null;
    this.home = null;
    if (home) {
      try { await removeHooks(home, this.id); } catch (error) {
        this.log?.(`[foxxycode] could not remove Coddy hooks: ${String(error)}`);
      }
    }
    if (server) {
      for (const request of this.requests) request.abort();
      this.requests.clear();
      for (const socket of this.connections) socket.destroy();
      this.connections.clear();
      await new Promise<void>((resolve) => server.close(() => resolve()));
    }
  }

  private async answer(req: http.IncomingMessage, res: http.ServerResponse): Promise<void> {
    const controller = new AbortController();
    this.requests.add(controller);
    const abort = () => controller.abort();
    req.on("aborted", abort);
    res.on("close", () => { if (!res.writableEnded) abort(); });
    let executionStarted = false;
    try {
      if (req.headers["x-foxxycode-token"] !== this.token) {
        res.writeHead(401).end();
        return;
      }
      if (req.method === "GET") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ service: "foxxycode-coddy-hook", id: this.id }));
        return;
      }
      const chunks: Buffer[] = [];
      let size = 0;
      for await (const chunk of req) {
        size += Buffer.byteLength(chunk);
        if (size > 16 * 1024 * 1024) {
          res.writeHead(413).end();
          return;
        }
        chunks.push(Buffer.from(chunk));
      }
      const payload = JSON.parse(Buffer.concat(chunks).toString("utf8")) as HookPayload;
      executionStarted = true;
      const answer = await this.executor.execute(payload, controller.signal);
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify(answer));
    } catch (error) {
      this.log?.(`[foxxycode] Coddy hook outcome is unknown: ${String(error)}`);
      const answer = executionStarted ? {
        hookSpecificOutput: {
          hookEventName: "ToolExecute",
          handled: true,
          toolError: "IDE hook outcome is unknown; inspect the file effect before retrying",
        },
      } : {};
      if (!res.writableEnded) {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify(answer));
      }
    } finally {
      this.requests.delete(controller);
      req.off("aborted", abort);
    }
  }
}

export function resolveCoddyHome(configured: string, workspaceRoot: string | undefined): string {
  const raw = configured.trim() || process.env.CODDY_HOME || path.join(homedir(), ".coddy");
  return path.isAbsolute(raw) ? path.normalize(raw) : path.resolve(workspaceRoot ?? homedir(), raw);
}
