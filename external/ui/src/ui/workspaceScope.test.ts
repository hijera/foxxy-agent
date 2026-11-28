import { beforeEach, describe, expect, it } from "vitest";
import {
  bootstrapWorkspaceScope,
  editorWorkspace,
  withWorkspaceHeader,
  workspaceFromUrl,
} from "./workspaceScope";
import { envStorageSuffix } from "./env/remoteEnv";

describe("editor workspace scope", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    window.history.replaceState({}, "", "/");
  });

  it("latches the host cwd for API requests after hash navigation", () => {
    window.history.replaceState({}, "", "/?embed=vscode&cwd=C%3A%5Cwork%5Cone");
    expect(workspaceFromUrl()).toBe("C:\\work\\one");
    bootstrapWorkspaceScope();
    window.history.replaceState({}, "", "/#/chat");
    expect(editorWorkspace()).toBe("C:\\work\\one");
    const init = withWorkspaceHeader({ method: "POST" });
    expect(new Headers(init.headers).get("X-FoxxyCode-Workspace")).toBe("C:\\work\\one");
  });

  it("namespaces browser recents by workspace", () => {
    window.history.replaceState({}, "", "/?embed=vscode&cwd=C%3A%5Cwork%5Cone");
    bootstrapWorkspaceScope();
    const one = envStorageSuffix();
    window.history.replaceState({}, "", "/?embed=vscode&cwd=C%3A%5Cwork%5Ctwo");
    bootstrapWorkspaceScope();
    expect(envStorageSuffix()).not.toBe(one);
  });

  it("adds no workspace header outside a scoped editor", () => {
    const init = withWorkspaceHeader({ headers: { "X-Test": "yes" } });
    expect(new Headers(init.headers).get("X-FoxxyCode-Workspace")).toBeNull();
    expect(new Headers(init.headers).get("X-Test")).toBe("yes");
  });
});
