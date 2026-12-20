import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test, vi } from "vitest";

const bridge = readFileSync(
  join(__dirname, "../../../../internal/canvas/bridge.js"),
  "utf8",
);

test("Canvas picks only a unique target and never sends a truncated selector", () => {
  const iframe = document.createElement("iframe");
  document.body.append(iframe);
  const win = iframe.contentWindow as Window & typeof globalThis;
  const post = vi.spyOn(win.parent, "postMessage").mockImplementation(() => {});
  try {
    win.eval(bridge);
    for (const type of ["hello", "mode"]) {
      win.dispatchEvent(
        new win.MessageEvent("message", {
          source: win.parent,
          origin: window.location.origin,
          data: { proto: "foxxycode-canvas/1", type, mode: "comment" },
        }),
      );
    }
    const doc = win.document;
    const pick = (depth: number) => {
      const card =
        "<section>" +
        "<div>".repeat(depth) +
        "<button>choose</button>" +
        "</div>".repeat(depth) +
        "</section>";
      doc.body.innerHTML = card + card;
      const button = doc.querySelectorAll("button")[1]!;
      post.mockClear();
      button.click();
      return button;
    };
    const selected = pick(10);
    const msg = post.mock.calls.find(([m]) => m.type === "pick")?.[0];
    expect(msg?.selector).toBeTruthy();
    expect(Array.from(doc.querySelectorAll(msg.selector))).toEqual([selected]);
    pick(80);
    expect(post.mock.calls.some(([m]) => m.type === "pick")).toBe(false);
    expect(
      post.mock.calls.some(
        ([m]) => m.type === "console" && m.level === "warning",
      ),
    ).toBe(true);
  } finally {
    post.mockRestore();
    iframe.remove();
  }
});

test("Canvas reports unprintable exceptions without throwing a second error", () => {
  const iframe = document.createElement("iframe");
  document.body.append(iframe);
  const win = iframe.contentWindow as Window & typeof globalThis;
  const post = vi.spyOn(win.parent, "postMessage").mockImplementation(() => {});
  try {
    win.eval(bridge);
    win.dispatchEvent(
      new win.MessageEvent("message", {
        source: win.parent,
        origin: window.location.origin,
        data: { proto: "foxxycode-canvas/1", type: "hello" },
      }),
    );
    const cycle = Object.create(null);
    cycle.self = cycle;
    const rejected = new win.Event("unhandledrejection");
    Object.defineProperty(rejected, "reason", { value: cycle });
    win.dispatchEvent(rejected);
    win.dispatchEvent(
      new win.ErrorEvent("error", {
        error: { message: Symbol("detail") },
        filename: "app.js",
        lineno: 12,
      }),
    );
    win.dispatchEvent(
      new win.ErrorEvent("error", {
        error: {
          get message() {
            throw new Error("getter");
          },
        },
        message: "page failed",
      }),
    );
    const reports = post.mock.calls
      .map(([m]) => m)
      .filter((m) => m.type === "console");
    expect(reports).toEqual([
      expect.objectContaining({
        message: "Unhandled rejection: [unprintable]",
      }),
      expect.objectContaining({
        message: "Error: Symbol(detail)",
        source: "app.js",
        line: 12,
      }),
      expect.objectContaining({ message: "page failed" }),
    ]);
  } finally {
    post.mockRestore();
    iframe.remove();
  }
});

test("interact leaves the page alone and restores the cursor after comments", () => {
  const iframe = document.createElement("iframe");
  document.body.append(iframe);
  const win = iframe.contentWindow as Window & typeof globalThis;
  try {
    const doc = win.document;
    const style = doc.documentElement.style;
    style.setProperty("cursor", "wait", "important");
    win.eval(bridge);
    const send = (type: string, mode?: string) =>
      win.dispatchEvent(
        new win.MessageEvent("message", {
          source: win.parent,
          origin: window.location.origin,
          data: { proto: "foxxycode-canvas/1", type, mode },
        }),
      );
    send("hello");
    send("mode", "interact");
    expect(style.cursor).toBe("wait");
    expect(doc.querySelector("foxxycode-canvas-outline")).toBeNull();
    send("mode", "comment");
    send("mode", "comment");
    expect(style.cursor).toBe("crosshair");
    send("mode", "interact");
    expect(style.cursor).toBe("wait");
    expect(style.getPropertyPriority("cursor")).toBe("important");
    expect(doc.querySelector("foxxycode-canvas-outline")).toBeNull();
    send("mode", "comment");
    const hover = () =>
      doc.body.dispatchEvent(
        new win.MouseEvent("mousemove", { bubbles: true }),
      );
    hover();
    expect(doc.querySelector("foxxycode-canvas-outline")).not.toBeNull();
    expect(doc.body.matches(":last-child")).toBe(false);
    style.cursor = "progress";
    send("mode", "interact");
    expect(style.cursor).toBe("progress");
    expect(doc.body.matches(":last-child")).toBe(true);
    send("mode", "comment");
    hover();
    expect(doc.querySelectorAll("foxxycode-canvas-outline")).toHaveLength(1);
    send("mode", "interact");
    expect(doc.querySelector("foxxycode-canvas-outline")).toBeNull();
  } finally {
    iframe.remove();
  }
});
