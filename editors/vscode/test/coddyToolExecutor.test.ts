import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({ documents: new Map<string, any>(), applied: [] as any[] }));
vi.mock("vscode", () => {
  class Position { constructor(readonly line: number, readonly character: number) {} }
  class Range { constructor(readonly start: any, readonly end: any) {} }
  class WorkspaceEdit {
    readonly operations: any[] = [];
    createFile(uri: any) { this.operations.push({ kind: "create", uri }); }
    insert(uri: any, _position: any, text: string) { this.operations.push({ kind: "insert", uri, text }); }
    replace(uri: any, _range: any, text: string) { this.operations.push({ kind: "replace", uri, text }); }
  }
  return {
    Uri: { file: (value: string) => ({ fsPath: value, scheme: "file" }) },
    Position,
    Range,
    WorkspaceEdit,
    workspace: {
      openTextDocument: async (uri: any) => state.documents.get(uri.fsPath),
      applyEdit: async (edit: any) => { state.applied.push(edit);
        for (const op of edit.operations) {
          const doc = state.documents.get(op.uri.fsPath);
          if (doc && op.kind === "replace") {
            doc.version++;
            doc.text = op.text;
            doc.afterApply?.();
          }
        }
        return true; },
      fs: { createDirectory: async () => undefined },
    },
  };
});

import { CoddyToolExecutor } from "../src/hooks/toolExecutor";

let root: string;
let executor: CoddyToolExecutor;
beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "foxxycode-vscode-exec-"));
  state.documents.clear();
  state.applied.length = 0;
  executor = new CoddyToolExecutor(root, () => true);
});
afterEach(() => rmSync(root, { recursive: true, force: true }));

function deferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void;
  const promise = new Promise<T>((r) => { resolve = r; });
  return { promise, resolve };
}

function document(file: string, text: string, dirty = false) {
  const doc = { uri: { fsPath: file }, version: 1, text, afterApply: undefined as (() => void) | undefined, getText() { return this.text; }, isDirty: dirty, lineCount: text.split("\n").length, lineAt: (line: number) => ({ text: text.split("\n")[line] ?? "" }), save: vi.fn(async () => true) };
  state.documents.set(file, doc);
  return doc;
}
function payload(tool: string, input: Record<string, unknown>) {
  return { hook_event_name: "ToolExecute", tool_name: tool, tool_input: input, cwd: root };
}

describe("CoddyToolExecutor", () => {
  it("applies an edit through the editor document and saves it", async () => {
    const file = path.join(root, "a.txt");
    writeFileSync(file, "one\ntwo\n");
    const doc = document(file, "one\ntwo\n");
    const answer = await executor.execute(payload("edit", { path: file, oldString: "two", newString: "2" })) as any;
    expect(answer.hookSpecificOutput.handled).toBe(true);
    expect(state.applied[0].operations[0]).toMatchObject({ kind: "replace", text: "one\n2\n" });
    expect(doc.save).toHaveBeenCalledOnce();
  });

  it("leaves a new file with an explicit BOM to the local encoder", async () => {
    const file = path.join(root, "bom.txt");
    expect(await executor.execute(payload("write", { path: file, content: "\uFEFFtext" }))).toEqual({});
    expect(state.applied).toHaveLength(0);
  });

  it("creates a new file through a workspace edit", async () => {
    const file = path.join(root, "new.txt");
    const answer = await executor.execute(payload("write", { path: file, content: "created\n" })) as any;
    expect(answer.hookSpecificOutput.handled).toBe(true);
    expect(state.applied[0].operations).toEqual([
      expect.objectContaining({ kind: "create" }),
      expect.objectContaining({ kind: "insert", text: "created\n" }),
    ]);
  });

  it("refuses to overwrite unsaved changes", async () => {
    const file = path.join(root, "dirty.txt");
    writeFileSync(file, "disk\n");
    document(file, "unsaved\n", true);
    const answer = await executor.execute(payload("write", { path: file, content: "agent\n" })) as any;
    expect(answer.hookSpecificOutput.toolError).toContain("unsaved changes");
    expect(state.applied).toHaveLength(0);
  });

  it("declines files outside the workspace, subagents and disabled execution", async () => {
    expect(await executor.execute(payload("write", { path: "../outside.txt", content: "x" }))).toEqual({});
    expect(await executor.execute({ ...payload("write", { path: "a.txt", content: "x" }), subagent: { depth: 1 } })).toEqual({});
    executor = new CoddyToolExecutor(root, () => false);
    expect(await executor.execute(payload("write", { path: "a.txt", content: "x" }))).toEqual({});
  });

  it("rechecks the document version before replacing it", async () => {
    const file = path.join(root, "version.txt");
    writeFileSync(file, "one\ntwo\n");
    const doc = document(file, "one\ntwo\n");
    doc.getText = () => { doc.version++; return "one\ntwo\n"; };
    const answer = await executor.execute(payload("edit", { path: file, oldString: "two", newString: "2" })) as any;
    expect(answer.hookSpecificOutput.toolError).toContain("changed while the edit was prepared");
    expect(state.applied).toHaveLength(0);
  });

  it("restores the original text after a save failure", async () => {
    const file = path.join(root, "save.txt");
    writeFileSync(file, "one\ntwo\n");
    const doc = document(file, "one\ntwo\n");
    doc.save = vi.fn(async () => false);
    const answer = await executor.execute(payload("edit", { path: file, oldString: "two", newString: "2" })) as any;
    expect(answer.hookSpecificOutput.toolError).toContain("original text was restored");
    expect(state.applied).toHaveLength(2);
    expect(state.applied[1].operations[0]).toMatchObject({ kind: "replace", text: "one\ntwo\n" });
  });

  it("leaves typing during applyEdit untouched before save or rollback", async () => {
    const file = path.join(root, "typing.txt");
    writeFileSync(file, "disk");
    const doc = document(file, "disk");
    doc.afterApply = () => { doc.version++; doc.text += " + USER"; };
    doc.save.mockResolvedValue(false);
    const answer = await executor.execute(payload("write", { path: file, content: "agent" })) as any;
    expect(answer.hookSpecificOutput.toolError).toContain("inspect");
    expect(doc.text).toBe("agent + USER");
    expect(doc.save).not.toHaveBeenCalled();
    expect(state.applied).toHaveLength(1);
  });

  it("preserves newer user edits when a save fails", async () => {
    const file = path.join(root, "save-race.txt");
    writeFileSync(file, "one\ntwo\n");
    const doc = document(file, "one\ntwo\n");
    doc.save = vi.fn(async () => { doc.version++; doc.text = "one\n2\nUSER TYPED\n"; return false; });
    const answer = await executor.execute(payload("edit", { path: file, oldString: "two", newString: "2" })) as any;
    expect(answer.hookSpecificOutput.toolError).toContain("inspect");
    expect(state.applied).toHaveLength(1);
  });

  it("does not start a call cancelled while queued", async () => {
    const first = deferred<void>();
    const file = path.join(root, "queued.txt");
    writeFileSync(file, "one\ntwo\n");
    const doc = document(file, "one\ntwo\n");
    doc.save = vi.fn(async () => { await first.promise; return true; });
    const controller = new AbortController();
    const running = executor.execute(payload("edit", { path: file, oldString: "two", newString: "2" }));
    const queued = executor.execute(payload("write", { path: path.join(root, "other.txt"), content: "x" }), controller.signal);
    controller.abort();
    first.resolve();
    await running;
    expect(await queued).toEqual({});
    expect(state.applied).toHaveLength(1);
  });

  it("declines non-UTF-8 files for the agent's own encoding-aware tool", async () => {
    const file = path.join(root, "legacy.txt");
    writeFileSync(file, Buffer.from([0xff, 0xfe, 0x41, 0x00]));
    document(file, "A");
    expect(await executor.execute(payload("write", { path: file, content: "x" }))).toEqual({});
  });
});
