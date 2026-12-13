import { expect, test } from "vitest";
import {
  isNewerSettings,
  parseSessionSettings,
  permissionModeOfInfo,
  SelectionGuard,
  sessionSettingsEventOf,
  toolsetsOfInfo,
} from "./sessionSettings";
import { dispatchServerEvent, parseServerEvent } from "./serverEvents";

const snapshot = {
  sessionId: "sess_a",
  version: 7,
  model: "nd/qwen3.8-27b",
  reasoning: "off",
  reasoningChoices: ["low", "medium", "high", "off"],
  mode: "plan",
  permissionMode: "bypass",
  configuredPermissionMode: "ask",
  overrides: [
    { setting: "model", value: "nd/gpt-oss-120b", turnsLeft: 2, active: true },
  ],
  toolset: "coding",
  toolsetChoices: ["coding", "default"],
};

test("a snapshot is read whole, overrides included", () => {
  const snap = parseSessionSettings(snapshot);
  expect(snap).toEqual({
    ...snapshot,
    overrides: [{ ...snapshot.overrides[0] }],
  });
  expect(parseSessionSettings({ version: 3 })).toBeNull();
  expect(parseSessionSettings(null)).toBeNull();
  // A server without presets names neither the toolset nor its choices.
  const bare = parseSessionSettings({
    ...snapshot,
    toolset: undefined,
    toolsetChoices: undefined,
  });
  expect(bare?.toolset).toBe("");
  expect(bare?.toolsetChoices).toEqual([]);
});

test("GET /foxxycode/info names the presets a start screen offers", () => {
  expect(toolsetsOfInfo({ toolsets: ["coding", "", 3, "no-net"] })).toEqual([
    "coding",
    "no-net",
  ]);
  expect(toolsetsOfInfo({ permissionMode: "ask" })).toEqual([]);
  expect(toolsetsOfInfo(null)).toEqual([]);
});

test("both frame shapes carry the snapshot: the events stream and the turn stream", () => {
  const fromEvents = sessionSettingsEventOf(
    JSON.stringify({
      object: "foxxycode.session_settings",
      sessionId: "sess_a",
      settings: snapshot,
      notice: "Model: fake/b for this session",
      source: "model",
    }),
  );
  expect(fromEvents?.sessionId).toBe("sess_a");
  expect(fromEvents?.settings.permissionMode).toBe("bypass");
  expect(fromEvents?.notice).toContain("fake/b");
  // The turn stream carries the ACP update: the session id sits in the snapshot.
  const fromTurn = sessionSettingsEventOf(
    JSON.stringify({ sessionUpdate: "session_settings", settings: snapshot }),
  );
  expect(fromTurn?.sessionId).toBe("sess_a");
  expect(sessionSettingsEventOf("not json")).toBeNull();
});

test("only a newer snapshot of the viewed session replaces what a tab shows", () => {
  const snap = parseSessionSettings(snapshot)!;
  expect(isNewerSettings(6, "sess_a", snap)).toBe(true);
  expect(isNewerSettings(7, "sess_a", snap)).toBe(false);
  expect(isNewerSettings(9, "sess_a", snap)).toBe(false);
  expect(isNewerSettings(0, "sess_b", snap)).toBe(false);
  expect(isNewerSettings(0, "", snap)).toBe(false);
});

const heldRow = (
  version: number,
  over: Partial<{
    mode: string;
    model: string;
    reasoning: string;
  }> = {},
) => ({
  version,
  mode: "plan",
  model: "nd/qwen3.8-27b",
  reasoning: "off",
  ...over,
});

test("a field nobody is writing is never held back", () => {
  const g = new SelectionGuard();
  expect(g.inFlight("sess_a", "mode")).toBe(0);
  expect(g.inFlight("sess_a", "selection")).toBe(0);
  expect(g.settle("sess_a", "mode")).toBeNull();
  expect(g.settle("sess_a", "selection")).toBeNull();
});

test("a snapshot that raced a write is held back and replayed when it settles", () => {
  const g = new SelectionGuard();
  g.start("sess_a", "mode", () => {});
  expect(g.inFlight("sess_a", "mode")).toBe(1);

  // The newest held-back version wins: an older snapshot must not overwrite
  // a newer one on replay, and a replay happens once, not on every settle.
  g.suppress("sess_a", "mode", heldRow(5));
  g.suppress("sess_a", "mode", heldRow(7, { mode: "ask" }));
  g.suppress("sess_a", "mode", heldRow(6));

  expect(g.settle("sess_a", "mode")).toEqual(heldRow(7, { mode: "ask" }));
  expect(g.settle("sess_a", "mode")).toBeNull();
  expect(g.inFlight("sess_a", "mode")).toBe(0);
});

test("the Mode group and the Model/Reasoning group hold back independently", () => {
  const g = new SelectionGuard();
  g.start("sess_a", "mode", () => {});
  g.start("sess_a", "selection", () => {});

  g.suppress("sess_a", "mode", heldRow(3, { mode: "docs" }));
  g.suppress("sess_a", "selection", heldRow(4, { reasoning: "low" }));

  // Settling one group replays only what that group was held back with; the
  // other's write is still in flight and keeps its own hold.
  expect(g.settle("sess_a", "mode")).toEqual(heldRow(3, { mode: "docs" }));
  expect(g.inFlight("sess_a", "selection")).toBe(1);
  expect(g.settle("sess_a", "selection")).toEqual(
    heldRow(4, { reasoning: "low" }),
  );

  expect(g.settle("sess_a", "mode")).toBeNull();
  expect(g.settle("sess_a", "selection")).toBeNull();
});

test("a replay waits for the last writer of the field", () => {
  const g = new SelectionGuard();
  g.start("sess_a", "selection", () => {});
  g.start("sess_a", "selection", () => {});
  g.suppress("sess_a", "selection", heldRow(2, { model: "nd/gpt-oss-120b" }));

  // The first write settles; the second still holds the snapshot still.
  expect(g.settle("sess_a", "selection")).toBeNull();
  expect(g.inFlight("sess_a", "selection")).toBe(1);
  expect(g.settle("sess_a", "selection")).toEqual(
    heldRow(2, { model: "nd/gpt-oss-120b" }),
  );
});

test("clearing a session forgets its writes and its held snapshot", () => {
  const g = new SelectionGuard();
  g.start("sess_a", "mode", () => {});
  g.suppress("sess_a", "mode", heldRow(1));
  g.clear("sess_a");
  expect(g.inFlight("sess_a", "mode")).toBe(0);
  expect(g.settle("sess_a", "mode")).toBeNull();
});

test("the events stream parses and dispatches session_settings", () => {
  const event = parseServerEvent({
    event: "session_settings",
    data: JSON.stringify({
      sessionId: "sess_a",
      settings: snapshot,
      notice: "",
      source: "web",
    }),
  });
  expect(event?.type).toBe("session_settings");
  const seen: string[] = [];
  dispatchServerEvent(
    {
      onTurnStarted: () => {},
      onTurnEnded: () => {},
      onSessionSettings: (e) =>
        seen.push(`${e.sessionId}:${e.settings.version}`),
    },
    event!,
  );
  expect(seen).toEqual(["sess_a:7"]);
});

test("the configured permission mode is read off GET /foxxycode/info", () => {
  const info = { object: "foxxycode.info", version: "1.2.3", hostname: "box" };
  expect(permissionModeOfInfo({ ...info, permissionMode: "bypass" })).toBe(
    "bypass",
  );
  expect(
    permissionModeOfInfo({ ...info, permissionMode: " accept_edits " }),
  ).toBe("accept_edits");
  expect(permissionModeOfInfo({ ...info, permissionMode: "ask" })).toBe("ask");
  // A server from before the field, a mode this page does not know, or no
  // answer at all: unknown, never a guess, because a pick is compared with it.
  expect(permissionModeOfInfo(info)).toBeNull();
  expect(permissionModeOfInfo({ ...info, permissionMode: "yolo" })).toBeNull();
  expect(permissionModeOfInfo({ ...info, permissionMode: 1 })).toBeNull();
  expect(permissionModeOfInfo(null)).toBeNull();
  expect(permissionModeOfInfo("bypass")).toBeNull();
});
