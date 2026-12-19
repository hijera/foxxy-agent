import { randomUUID } from "node:crypto";
import { closeSync, existsSync, fchmodSync, mkdirSync, openSync, readFileSync, renameSync, statSync, unlinkSync, writeFileSync } from "node:fs";
import * as http from "node:http";
import path from "node:path";

const MARKER = "--foxxycode-hook=";
const HOOKS_FILE = "hooks.json";
const LOCK_FILE = ".foxxycode-hooks.lock";

export interface HookInstallOptions {
  id: string;
  executable: string;
  script: string;
  url: string;
  token: string;
  isAlive?: (url: string, token: string, id: string) => Promise<boolean | undefined>;
  platform?: NodeJS.Platform;
}

type JsonObject = Record<string, any>;

function hookTokenFile(home: string, id: string): string {
  return path.join(home, `.foxxycode-hook-${id}.token`);
}

export async function installHooks(home: string, options: HookInstallOptions): Promise<void> {
  await withLock(home, async () => {
    const file = path.join(home, HOOKS_FILE);
    const inspected = read(file);
    const alive = options.isAlive ?? probeAlive;
    const stale: string[] = [];
    for (const handler of managedHandlers(inspected)) {
      let token = "";
      try { token = readFileSync(handler.credential, "utf8").trim(); } catch { /* stale credential */ }
      if (handler.id === options.id) continue;
      // Only a definitive failure twice proves a registration is stale.
      if (!handler.url || (await alive(handler.url, token, handler.id) === false &&
          await alive(handler.url, token, handler.id) === false)) stale.push(handler.id);
    }
    // Probes can take a full second. Re-read immediately before mutation so a
    // concurrent user edit is merged instead of overwritten by the old snapshot.
    const root = read(file);
    const revision = JSON.stringify(root);
    if (revision !== JSON.stringify(inspected)) stale.length = 0;
    removeManaged(root, (id) => id === options.id || stale.includes(id));
    const hooks = objectAt(root, "hooks");
    const groups = arrayAt(hooks, "ToolExecute");
    const windows = (options.platform ?? process.platform) === "win32";
    const powershell = `$env:ELECTRON_RUN_AS_NODE='1'; & ${quotePowerShell(options.executable)} ${quotePowerShell(options.script)}`;
    groups.push({
      matcher: "write|edit|apply_patch",
      hooks: [{
        type: "command",
        failClosed: true,
        command: windows ? "powershell.exe" : "/usr/bin/env",
        args: windows
          ? ["-NoProfile", "-NonInteractive", "-Command", powershell, quotePowerShell(options.url), quotePowerShell(hookTokenFile(home, options.id)), MARKER + options.id]
          : ["ELECTRON_RUN_AS_NODE=1", options.executable, options.script, options.url, hookTokenFile(home, options.id), MARKER + options.id],
      }],
    });
    writeToken(hookTokenFile(home, options.id), options.token);
    write(file, root, revision);
    for (const id of stale) {
      try { unlinkSync(hookTokenFile(home, id)); } catch { /* already absent */ }
    }
  });
}

function writeToken(file: string, token: string): void {
  // An old token file may have broader permissions or another hard link.
  const temp = file + "." + randomUUID() + ".tmp";
  const fd = openSync(temp, "wx", 0o600);
  try {
    try {
      if (process.platform !== "win32") fchmodSync(fd, 0o600);
      writeFileSync(fd, token, "utf8");
    } finally {
      closeSync(fd);
    }
    renameSync(temp, file);
  } finally {
    if (existsSync(temp)) unlinkSync(temp);
  }
}

export async function removeHooks(home: string, id: string): Promise<void> {
  const file = path.join(home, HOOKS_FILE);
  if (!existsSync(home)) return;
  await withLock(home, async () => {
    if (existsSync(file)) {
      const root = read(file);
      const revision = JSON.stringify(root);
      removeManaged(root, (markerId) => markerId === id);
      write(file, root, revision);
    }
    try { unlinkSync(hookTokenFile(home, id)); } catch { /* already absent */ }
  });
}

function quotePowerShell(value: string): string {
  return `'${value.replace(/'/g, "''")}'`;
}

function managedHandlers(root: JsonObject): { id: string; url: string; credential: string }[] {
  const out: { id: string; url: string; credential: string }[] = [];
  const hooks = root.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return out;
  for (const groups of Object.values(hooks)) {
    if (!Array.isArray(groups)) continue;
    for (const group of groups) {
      if (!group || typeof group !== "object" || !Array.isArray(group.hooks)) continue;
      for (const handler of group.hooks) {
        const args = handler?.args;
        if (!Array.isArray(args)) continue;
        const markerIndex = args.findIndex((arg) => typeof arg === "string" && arg.startsWith(MARKER));
        if (markerIndex < 2) continue;
        // PowerShell -Command reparses all remaining arguments as source.
        // Accept older definitions with unquoted metadata as well.
        const arg = (value: string) => handler.command === "powershell.exe" && /^'.*'$/.test(value)
          ? value.slice(1, -1).replace(/''/g, "'") : value;
        out.push({
          id: String(args[markerIndex]).slice(MARKER.length),
          url: arg(String(args[markerIndex - 2] ?? "")),
          credential: arg(String(args[markerIndex - 1] ?? "")),
        });
      }
    }
  }
  return out;
}

function removeManaged(root: JsonObject, drop: (id: string) => boolean): void {
  const hooks = root.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return;
  const hadEvents = Object.keys(hooks).length > 0;
  for (const [event, value] of Object.entries(hooks)) {
    if (!Array.isArray(value)) continue;
    let eventChanged = false;
    for (let i = value.length - 1; i >= 0; i--) {
      const handlers = value[i]?.hooks;
      if (!Array.isArray(handlers)) continue;
      let removed = false;
      for (let j = handlers.length - 1; j >= 0; j--) {
        const args = handlers[j]?.args;
        if (!Array.isArray(args)) continue;
        const marker = args.find((arg) => typeof arg === "string" && arg.startsWith(MARKER));
        if (typeof marker === "string" && drop(marker.slice(MARKER.length))) {
          handlers.splice(j, 1);
          removed = true;
        }
      }
      if (removed && handlers.length === 0) {
        value.splice(i, 1);
        eventChanged = true;
      }
    }
    if (eventChanged && value.length === 0) delete hooks[event];
  }
  if (hadEvents && Object.keys(hooks).length === 0) delete root.hooks;
}

function objectAt(root: JsonObject, key: string): JsonObject {
  const current = root[key];
  if (current === undefined || current === null) return (root[key] = {});
  if (typeof current !== "object" || Array.isArray(current)) throw new Error(`${key} in ${HOOKS_FILE} must be an object`);
  return current;
}

function arrayAt(root: JsonObject, key: string): any[] {
  const current = root[key];
  if (current === undefined || current === null) return (root[key] = []);
  if (!Array.isArray(current)) throw new Error(`${key} in ${HOOKS_FILE} must be an array`);
  return current;
}

function read(file: string): JsonObject {
  if (!existsSync(file)) return {};
  const parsed = JSON.parse(readFileSync(file, "utf8"));
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error(`${HOOKS_FILE} must contain a JSON object`);
  return parsed;
}

function write(file: string, root: JsonObject, revision: string): void {
  if (JSON.stringify(root) === revision) return;
  const mode = existsSync(file) ? statSync(file).mode : 0o600;
  const temp = path.join(path.dirname(file), `.hooks-${process.pid}-${Date.now()}.tmp`);
  try {
    writeFileSync(temp, JSON.stringify(root, null, 2) + "\n", { encoding: "utf8", mode });
    if (JSON.stringify(read(file)) !== revision) throw new Error("hooks.json changed during update");
    renameSync(temp, file);
  } finally {
    if (existsSync(temp)) unlinkSync(temp);
  }
}

async function withLock(home: string, block: () => Promise<void>): Promise<void> {
  mkdirSync(home, { recursive: true });
  const lock = path.join(home, LOCK_FILE);
  let fd: number | null = null;
  const owner = `${process.pid}:${Date.now()}`;
  for (let attempt = 0; attempt < 100; attempt++) {
    try {
      fd = openSync(lock, "wx", 0o600);
      writeFileSync(fd, owner, "utf8");
      break;
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
      try {
        if (Date.now() - statSync(lock).mtimeMs > 60_000) {
          unlinkSync(lock);
        } else {
          const pid = Number(readFileSync(lock, "utf8").trim().split(":")[0]);
          if (pid > 0) {
            try {
              process.kill(pid, 0);
            } catch (probe) {
              if ((probe as NodeJS.ErrnoException).code === "ESRCH") unlinkSync(lock);
            }
          }
        }
      } catch {
        // Another process may have released it between the stat and unlink.
      }
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
  }
  if (fd === null) throw new Error(`could not lock ${lock}`);
  try {
    await block();
  } finally {
    closeSync(fd);
    try {
      if (readFileSync(lock, "utf8").trim() === owner) unlinkSync(lock);
    } catch { /* already removed or superseded */ }
  }
}

async function probeAlive(url: string, token: string, id: string): Promise<boolean | undefined> {
  return new Promise((resolve) => {
    const req = http.get(url, { timeout: 500, headers: { "X-FoxxyCode-Token": token } }, (res) => {
      res.on("error", () => resolve(undefined));
      const chunks: Buffer[] = [];
      res.on("data", (chunk) => chunks.push(Buffer.from(chunk)));
      res.on("end", () => {
        try {
          const identity = JSON.parse(Buffer.concat(chunks).toString("utf8"));
          resolve(res.statusCode === 200 && identity.service === "foxxycode-coddy-hook" && identity.id === id);
        } catch {
          resolve(false);
        }
      });
    });
    req.on("timeout", () => { resolve(undefined); req.destroy(); });
    req.on("error", (e: NodeJS.ErrnoException) => resolve(e.code === "ECONNREFUSED" ? false : undefined));
  });
}
