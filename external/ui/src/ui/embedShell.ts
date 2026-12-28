// Editor-embed detection for the VS Code / IntelliJ plugin webviews.
//
// The plugins navigate the SPA to `…/?embed=intellij#/chat`
// (VS Code: editors/vscode/src/webview/panel.ts EMBED_ID;
//  IntelliJ: FoxxyCodeBrowserPanel.kt), so the SPA can adopt a flatter native
// host look and hide host-provided chrome such as the project (cwd) picker —
// inside an editor the working directory is fixed to the open IDE project.
//
// Hash-route changes inside the SPA keep the query string, but to stay robust we
// latch the marker into sessionStorage on first load so `isEditorEmbed()` works
// from anywhere without re-parsing (mirrors desktopShell.ts).

const STORAGE_KEY = "foxxycode.embed";

/** Parse the `?embed=<id>` value from the current URL query, or "" if absent. */
export function readEmbedFromUrl(): string {
  if (typeof window === "undefined") {
    return "";
  }
  const m = window.location.search.match(/[?&]embed=([^&]+)/);
  const captured = m?.[1];
  return captured ? decodeURIComponent(captured) : "";
}

/**
 * Latch the embed id from the URL into sessionStorage (once per tab) and return
 * whether we are running inside an editor-plugin webview. Safe to call before
 * React mounts, mirroring bootstrapDesktopFlag().
 */
export function bootstrapEmbedFlag(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  const id = readEmbedFromUrl();
  if (id) {
    try {
      window.sessionStorage.setItem(STORAGE_KEY, id);
    } catch {
      // Ignore storage failures (private mode / disabled storage).
    }
    return true;
  }
  return isEditorEmbed();
}

/** The latched embed id (`"intellij"`, `"vscode"`, …), or "" outside an editor. */
export function editorEmbedId(): string {
  if (typeof window === "undefined") {
    return "";
  }
  const fromUrl = readEmbedFromUrl();
  if (fromUrl) {
    return fromUrl;
  }
  try {
    const stored = window.sessionStorage.getItem(STORAGE_KEY);
    if (stored) {
      return stored;
    }
  } catch {
    // Ignore storage failures; fall through to the DOM marker.
  }
  try {
    return document.documentElement.dataset.embed || "";
  } catch {
    return "";
  }
}

/**
 * Whether the host plugin resolves dropped files itself.
 *
 * In the IntelliJ panel a dropped file arrives from the OS: `DataTransfer.files` exposes only
 * a base name and Chromium leaves `text/uri-list` empty, so the page cannot tell *which* file
 * it was. The plugin can — CEF hands it the absolute paths — and it inserts the mention over
 * the JS bridge. The page must still claim the drop (otherwise the webview navigates to the
 * file) but must not insert a second mention for it.
 */
export function hostResolvesFileDrops(): boolean {
  return editorEmbedId() === "intellij";
}

/** Whether the SPA is running inside an editor-plugin webview (latched flag). */
export function isEditorEmbed(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  if (readEmbedFromUrl()) {
    return true;
  }
  try {
    if (window.sessionStorage.getItem(STORAGE_KEY)) {
      return true;
    }
  } catch {
    // Ignore storage failures; fall through to the DOM marker.
  }
  // index.html's inline bootstrap sets data-embed before React mounts.
  try {
    return !!document.documentElement.dataset.embed;
  } catch {
    return false;
  }
}

/**
 * The pre-send context hook. An editor host (the IntelliJ panel) installs
 * `window.foxxycodeBeforeSend`, which resolves once the plugin has pushed a
 * fresh editor-state snapshot - open buffers included - to the backend. A send
 * awaits it so the turn's IDE context sees that snapshot; the wait is bounded
 * so a slow or dead host never blocks the composer.
 */
export async function hostBeforeSend(snapshotId?: string): Promise<void> {
  const fn = (window as unknown as { foxxycodeBeforeSend?: (snapshotId?: string) => unknown }).foxxycodeBeforeSend;
  if (typeof fn !== "function") return;
  try {
    await Promise.race([
      Promise.resolve(fn(snapshotId)),
      new Promise((resolve) => setTimeout(resolve, 2500)),
    ]);
  } catch {
    // A failed host hook must never block a send.
  }
}
