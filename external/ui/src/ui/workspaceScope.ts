const STORAGE_KEY = "foxxycode.workspace";
export const WORKSPACE_HEADER = "X-FoxxyCode-Workspace";

export function workspaceFromUrl(): string {
  if (typeof window === "undefined") return "";
  return (new URLSearchParams(window.location.search).get("cwd") || "").trim();
}

export function bootstrapWorkspaceScope(): void {
  const cwd = workspaceFromUrl();
  if (!cwd) return;
  try {
    window.sessionStorage.setItem(STORAGE_KEY, cwd);
  } catch {
    // The URL remains available when storage is disabled.
  }
}

export function editorWorkspace(): string {
  const fromUrl = workspaceFromUrl();
  if (fromUrl) return fromUrl;
  try {
    return (window.sessionStorage.getItem(STORAGE_KEY) || "").trim();
  } catch {
    return "";
  }
}

export function withWorkspaceHeader(init?: RequestInit): RequestInit {
  const cwd = editorWorkspace();
  if (!cwd) return init ?? {};
  const headers = new Headers(init?.headers);
  headers.set(WORKSPACE_HEADER, cwd);
  return { ...init, headers };
}
