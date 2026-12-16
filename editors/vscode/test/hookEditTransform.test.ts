import { describe, expect, it } from "vitest";
import { applyHookEdit } from "../src/hooks/editTransform";

describe("applyHookEdit", () => {
  it("writes and creates complete documents", () => {
    expect(applyHookEdit("write", { content: "one\ntwo\n" }, "")).toBe("one\ntwo\n");
  });

  it("edits one or every occurrence while preserving CRLF", () => {
    expect(applyHookEdit("edit", { oldString: "two", newString: "2" }, "one\r\ntwo\r\n")).toBe("one\r\n2\r\n");
    expect(applyHookEdit("edit", { oldString: "x", newString: "y", replaceAll: true }, "x x")).toBe("y y");
    expect(() => applyHookEdit("edit", { oldString: "missing", newString: "x" }, "body")).toThrow("oldString not found");
  });

  it("rejects malformed ranges before replacing the document", () => {
    for (const oldString of [123, null, false, undefined]) {
      expect(() => applyHookEdit("edit", { oldString, newString: "new" }, "keep 123 keep")).toThrow("oldString");
    }
    expect(applyHookEdit("edit", { oldString: "", newString: "new" }, "")).toBe("new");
  });

  it("applies a unified patch", () => {
    const diff = "--- a/a.txt\n+++ b/a.txt\n@@ -1,2 +1,2 @@\n one\n-two\n+2\n";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\ntwo\n")).toBe("one\n2\n");
  });

  it("places zero-count unified insertions after the preceding line", () => {
    const diff = "@@ -2,0 +3 @@\n+inserted\n";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\ntwo\nthree\n")).toBe("one\ntwo\ninserted\nthree\n");
  });

  it("honours an anchored V4A insertion without a patch final newline", () => {
    const diff = "*** Begin Patch\n*** Update File: a.txt\n@@ two\n+inserted\n*** End Patch";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\ntwo\nthree\n")).toBe("one\ntwo\ninserted\nthree\n");
  });

  it("honours an anchored V4A insertion with a patch final newline", () => {
    const diff = "@@ two\n+inserted\n*** End Patch\n";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\ntwo\nthree\n\nfour\n")).toBe("one\ntwo\ninserted\nthree\n\nfour\n");
  });

  it("does not mistake a dashed deletion with a space for a header", () => {
    const diff = "@@\n--- heading\n+replacement\n*** End Patch";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\n-- heading\nthree\n")).toBe("one\nreplacement\nthree\n");
  });

  it("counts an empty unified context line", () => {
    const diff = "@@ -2,1 +2,1 @@\n";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\n\nthree\n")).toBe("one\n\nthree\n");
  });

  it("applies a V4A patch and does not mistake a dashed deletion for a header", () => {
    const diff = "*** Begin Patch\n@@\n one\n---remove me\n+2\n*** End Patch\n";
    expect(applyHookEdit("apply_patch", { patch: diff }, "one\n--remove me\n")).toBe("one\n2\n");
  });
});
