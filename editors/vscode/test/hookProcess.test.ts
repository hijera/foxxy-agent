import { mkdtempSync, rmSync } from "node:fs";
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
  it("declines when the credential is missing before dispatch", async () => {
    const dir = mkdtempSync(path.join(tmpdir(), "foxxycode-hook-process-"));
    try {
      expect(await runHelper("http://127.0.0.1:1/", path.join(dir, "missing.token"))).toBe("");
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
