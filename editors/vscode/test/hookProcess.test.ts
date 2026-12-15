import { createServer } from "node:http";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { describe, expect, it } from "vitest";

function runHelper(url: string, tokenFile: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [path.join(process.cwd(), "out", "hooks", "hookProcess.js"), url, tokenFile], {
      env: { ...process.env, ELECTRON_RUN_AS_NODE: "1" },
      stdio: ["pipe", "pipe", "pipe"],
    });
    let output = "";
    child.stdout.on("data", (chunk) => { output += chunk.toString(); });
    child.on("error", reject);
    child.on("close", () => resolve(output));
    child.stdin.end(JSON.stringify({ hook_event_name: "ToolExecute", tool_name: "write", tool_input: {} }));
  });
}

describe("Coddy hook process", () => {
  it.each(["aborted", "malformed", "declined"])("handles a %s response", async (mode) => {
    const dir = mkdtempSync(path.join(tmpdir(), "foxxycode-hook-process-"));
    const token = path.join(dir, "token");
    writeFileSync(token, "secret");
    const server = createServer((req, res) => {
      req.resume();
      if (mode === "aborted") {
        res.writeHead(200, { "Content-Length": 100 });
        res.write('{"hookSpecificOutput":', () => res.destroy());
      } else {
        res.end(mode === "declined" ? "{}" : '{"bad":');
      }
    });
    try {
      await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
      const address = server.address();
      if (!address || typeof address === "string") throw new Error("expected TCP server");
      const reply = JSON.parse(await runHelper("http://127.0.0.1:" + address.port, token));
      if (mode === "declined") expect(reply).toEqual({});
      else expect(reply.hookSpecificOutput).toMatchObject({ handled: true, toolError: expect.stringContaining("unknown") });
    } finally {
      server.close();
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("declines when the credential is missing before dispatch", async () => {
    const dir = mkdtempSync(path.join(tmpdir(), "foxxycode-hook-process-"));
    try {
      expect(await runHelper("http://127.0.0.1:1/", path.join(dir, "missing.token"))).toBe("");
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
