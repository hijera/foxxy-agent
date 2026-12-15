import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CoddyHookService } from "../src/hooks/hookService";

vi.mock("vscode", () => ({}));

const dirs: string[] = [];
afterEach(() => {
  for (const dir of dirs.splice(0)) rmSync(dir, { recursive: true, force: true });
});

describe("CoddyHookService", () => {
  it("removes registrations when interception is disabled", async () => {
    const home = mkdtempSync(path.join(tmpdir(), "foxxycode-hook-service-"));
    dirs.push(home);
    let enabled = true;
    const service = new CoddyHookService("/extension", home, () => enabled);
    try {
      await service.start(home);
      enabled = false;
      await service.start(home);
      expect(readFileSync(path.join(home, "hooks.json"), "utf8")).not.toContain("ToolExecute");
    } finally { await service.stop(); }
  });
  it("serializes concurrent starts and removes only this window's hooks", async () => {
    const home = mkdtempSync(path.join(tmpdir(), "foxxycode-hook-service-"));
    dirs.push(home);
    const service = new CoddyHookService("/extension", home, () => true);
    await Promise.all([service.start(home), service.start(home)]);
    const file = path.join(home, "hooks.json");
    const installed = JSON.parse(readFileSync(file, "utf8"));
    expect(installed.hooks.ToolExecute).toHaveLength(1);
    expect(installed.hooks.ToolExecute[0].hooks[0].args.some((arg: string) => arg.includes(process.execPath))).toBe(true);
    await service.stop();
    expect(readFileSync(file, "utf8")).not.toContain("ToolExecute");
  });
});
