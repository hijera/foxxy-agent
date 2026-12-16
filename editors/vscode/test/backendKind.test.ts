import { describe, expect, it } from "vitest";
import { BackendKind, detectBackendKind } from "../src/process/backendKind";

describe("detectBackendKind", () => {
  it("recognizes executable paths with spaces without matching prose", () => {
    expect(detectBackendKind("Usage:\n  C:\\Program Files\\coddy\\coddy.exe serve [flags]\n")).toBe(BackendKind.CODDY);
    expect(detectBackendKind("  /opt/My Tools/coddy http [flags]")).toBe(BackendKind.CODDY);
    expect(detectBackendKind("Try /opt/My Tools/coddy http for details")).toBe(BackendKind.FOXXYCODE);
  });

  it("detects Coddy from its own command usage", () => {
    expect(detectBackendKind("Usage:\n  coddy serve [flags]\n")).toBe(BackendKind.CODDY);
    expect(detectBackendKind("  C:\\Tools\\coddy.exe http [flags]\n")).toBe(BackendKind.CODDY);
  });

  it("keeps FoxxyCode as the default and ignores prose", () => {
    expect(detectBackendKind("Usage:\n  foxxycode http [flags]\n")).toBe(BackendKind.FOXXYCODE);
    expect(detectBackendKind("Compatible with coddy-agent\n")).toBe(BackendKind.FOXXYCODE);
  });
});
