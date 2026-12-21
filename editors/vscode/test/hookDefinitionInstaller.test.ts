import { execFileSync } from "node:child_process";
import { chmodSync, existsSync, linkSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { installHooks, removeHooks } from "../src/hooks/definitionInstaller";

const dirs: string[] = [];
function home(): string {
  const dir = mkdtempSync(path.join(tmpdir(), "foxxycode-vscode-hooks-"));
  dirs.push(dir);
  return dir;
}
afterEach(() => {
  for (const dir of dirs.splice(0)) rmSync(dir, { recursive: true, force: true });
});

const options = (id: string) => ({
  id,
  executable: "/code/electron",
  script: "/extension/out/hooks/hookProcess.js",
  url: `http://127.0.0.1:1/${id}`,
  token: `token-${id}`,
  isAlive: async () => true,
});

describe("Coddy hook definitions", () => {
  it("replaces an old credential without writing the new token to the old file", async () => {
    const dir = home();
    const file = path.join(dir, ".foxxycode-hook-one.token");
    const old = path.join(dir, "previous");
    await installHooks(dir, options("one"));
    if (process.platform !== "win32") chmodSync(file, 0o644);
    linkSync(file, old);
    await installHooks(dir, { ...options("one"), token: "rotated" });
    expect(readFileSync(old, "utf8")).toBe("token-one");
    expect(readFileSync(file, "utf8")).toBe("rotated");
    if (process.platform !== "win32") expect(statSync(file).mode & 0o777).toBe(0o600);
  });

  it("keeps a slow sibling and its token on an inconclusive probe", async () => {
    const dir = home();
    await installHooks(dir, options("one"));
    await installHooks(dir, { ...options("two"), isAlive: async () => undefined });
    expect(readFileSync(path.join(dir, "hooks.json"), "utf8")).toContain(":1/one");
    expect(existsSync(path.join(dir, ".foxxycode-hook-one.token"))).toBe(true);
  });

  it("preserves a registration replaced while probes were pending", async () => {
    const dir = home();
    const file = path.join(dir, "hooks.json");
    await installHooks(dir, options("one"));
    await installHooks(dir, { ...options("two"), isAlive: async () => {
      writeFileSync(file, readFileSync(file, "utf8").replace(":1/one", ":1/replacement"));
      return false;
    } });
    expect(readFileSync(file, "utf8")).toContain(":1/replacement");
    expect(existsSync(path.join(dir, ".foxxycode-hook-one.token"))).toBe(true);
  });
  it("removes the token even if hooks.json was deleted", async () => {
    const dir = home();
    await installHooks(dir, options("one"));
    rmSync(path.join(dir, "hooks.json"));
    await removeHooks(dir, "one");
    expect(existsSync(path.join(dir, ".foxxycode-hook-one.token"))).toBe(false);
  });

  it("preserves user hooks and is idempotent", async () => {
    const dir = home();
    writeFileSync(path.join(dir, "hooks.json"), JSON.stringify({ hooks: { PreToolUse: [{ matcher: "*", hooks: [{ type: "command", command: "mine" }] }] }, other: true }));
    await installHooks(dir, options("one"));
    await installHooks(dir, options("one"));
    const root = JSON.parse(readFileSync(path.join(dir, "hooks.json"), "utf8"));
    expect(root.other).toBe(true);
    expect(root.hooks.PreToolUse).toHaveLength(1);
    expect(root.hooks.ToolExecute).toHaveLength(1);
    expect(root.hooks.ToolExecute[0].hooks[0].failClosed).toBe(true);
    expect(root.hooks.ToolExecute[0].matcher).toBe("write|edit|apply_patch");
    expect(root.hooks.ToolExecute[0].hooks[0].args.some((arg: string) => arg.includes("/extension/out/hooks/hookProcess.js"))).toBe(true);
    expect(root.hooks.ToolExecute[0].hooks[0].args.some((arg: string) => arg.includes("ELECTRON_RUN_AS_NODE"))).toBe(true);
    expect(existsSync(path.join(dir, ".foxxycode-hooks.lock"))).toBe(false);
  });

  it.runIf(process.platform === "win32")("passes a literal token path through Windows PowerShell", async () => {
    const dir = path.join(home(), "First Last & O'Brien");
    const script = path.join(dir, "check args.js");
    const opts = { ...options("one"), executable: process.execPath, script };
    await installHooks(dir, opts);
    writeFileSync(script, "process.stdout.write(JSON.stringify(process.argv.slice(2)))");
    const hook = JSON.parse(readFileSync(path.join(dir, "hooks.json"), "utf8")).hooks.ToolExecute[0].hooks[0];
    const result = execFileSync(hook.command, hook.args, { encoding: "utf8", windowsHide: true });
    expect(JSON.parse(result)).toEqual([opts.url, path.join(dir, ".foxxycode-hook-one.token"), "--foxxycode-hook=one"]);
  });

  it("quotes Windows credentials and recovers them when probing a live hook", async () => {
    const dir = path.join(home(), "First Last & O'Brien");
    const opts = { ...options("one"), platform: "win32" as const };
    await installHooks(dir, opts);
    const args = JSON.parse(readFileSync(path.join(dir, "hooks.json"), "utf8")).hooks.ToolExecute[0].hooks[0].args;
    expect(args.at(-2)).toBe("'" + path.join(dir, ".foxxycode-hook-one.token").replace(/'/g, "''") + "'");
    await installHooks(dir, { ...options("two"), isAlive: async (url, token) => {
      expect(url).toBe(opts.url);
      expect(token).toBe(opts.token);
      return true;
    } });
  });

  it("reclaims an old lock even when its pid is still alive", async () => {
    const dir = home();
    const lock = path.join(dir, ".foxxycode-hooks.lock");
    writeFileSync(lock, String(process.pid), { mode: 0o600 });
    const old = new Date(Date.now() - 120_000);
    const { utimesSync } = await import("node:fs");
    utimesSync(lock, old, old);
    await installHooks(dir, options("one"));
    expect(existsSync(lock)).toBe(false);
  });

  it("removes only this IDE instance", async () => {
    const dir = home();
    await installHooks(dir, options("one"));
    await installHooks(dir, options("two"));
    await removeHooks(dir, "one");
    const text = readFileSync(path.join(dir, "hooks.json"), "utf8");
    expect(text).not.toContain("one");
    expect(text).not.toContain("token-two");
    expect(readFileSync(path.join(dir, ".foxxycode-hook-two.token"), "utf8")).toBe("token-two");
    await removeHooks(dir, "two");
    expect(readFileSync(path.join(dir, "hooks.json"), "utf8")).not.toContain("ToolExecute");
    expect(existsSync(path.join(dir, ".foxxycode-hook-two.token"))).toBe(false);
  });

  it("leaves malformed user JSON untouched", async () => {
    const dir = home();
    const file = path.join(dir, "hooks.json");
    writeFileSync(file, "{broken");
    await expect(installHooks(dir, options("one"))).rejects.toThrow();
    expect(readFileSync(file, "utf8")).toBe("{broken");
  });
});
