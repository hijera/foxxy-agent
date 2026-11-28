import { afterEach, describe, expect, it, vi } from "vitest";
import http from "http";
import { AddressInfo } from "net";
import { ProcessManager } from "../src/process/processManager";
import type { FoxxyCodeSettings } from "../src/settings";

vi.mock("vscode", () => ({}));

function settings(port: number): FoxxyCodeSettings {
  return {
    binaryPath: process.execPath,
    sharedServer: true,
    host: "127.0.0.1",
    port,
    home: "",
    extraArgs: "",
    followVscodeTheme: true,
    nativeDiffs: true,
    autoApproveEdits: false,
    trackOpenFiles: true,
    trackTerminals: true,
    terminalClipboardCapture: false,
    planNoSelfRun: true,
  };
}

describe("shared editor backend", () => {
  const servers: http.Server[] = [];
  afterEach(async () => {
    await Promise.all(servers.map((s) => new Promise<void>((resolve) => s.close(() => resolve()))));
    servers.length = 0;
  });

  it("attaches three workspaces to one server and never kills it on dispose", async () => {
    const server = http.createServer((req, res) => {
      if (req.url === "/foxxycode/project") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ object: "foxxycode.project", workspace_header: "X-FoxxyCode-Workspace" }));
        return;
      }
      res.writeHead(404);
      res.end();
    });
    servers.push(server);
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const port = (server.address() as AddressInfo).port;
    const baseUrl = `http://127.0.0.1:${port}/`;

    const managers = ["one", "two", "three"].map((name) => new ProcessManager({
      extensionPath: "",
      workspaceRoot: `C:\\work\\${name}`,
      settings: settings(port),
    }));
    for (const manager of managers) {
      await expect(manager.start()).resolves.toEqual({ baseUrl });
      manager.dispose();
    }
    expect(server.listening).toBe(true);

    const reattached = new ProcessManager({
      extensionPath: "",
      workspaceRoot: "C:\\work\\four",
      settings: settings(port),
    });
    await expect(reattached.start()).resolves.toEqual({ baseUrl });
    reattached.dispose();
  });
});
