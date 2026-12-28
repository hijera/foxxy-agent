import * as vscode from "vscode";
import { isUtf8 } from "node:buffer";
import { existsSync, readFileSync, realpathSync, statSync } from "node:fs";
import path from "node:path";
import { applyHookEdit } from "./editTransform";

export interface HookPayload {
  hook_event_name?: string;
  tool_name?: string;
  tool_input?: Record<string, unknown>;
  cwd?: string;
  subagent?: unknown;
}

export class CoddyToolExecutor {
  private queue: Promise<unknown> = Promise.resolve();

  constructor(
    private readonly workspaceRoot: string | undefined,
    private readonly enabled: () => boolean,
  ) {}

  async execute(payload: HookPayload, signal?: AbortSignal): Promise<Record<string, unknown>> {
    if (signal?.aborted) return {};
    const run = this.queue.then(() => this.executeOne(payload, signal), () => this.executeOne(payload, signal));
    this.queue = run.catch(() => undefined);
    return run;
  }

  private async executeOne(payload: HookPayload, signal?: AbortSignal): Promise<Record<string, unknown>> {
    if (signal?.aborted) return {};
    if (payload.hook_event_name !== "ToolExecute" || payload.subagent !== undefined || !this.enabled()) return {};
    const tool = payload.tool_name ?? "";
    if (!["write", "edit", "apply_patch"].includes(tool)) return {};
    const input = payload.tool_input;
    if (!input || typeof input.path !== "string" || !this.owns(payload.cwd)) return {};
    const file = path.resolve(payload.cwd!, input.path);
    if (!this.insideWorkspace(file)) return {};

    let exists = false;
    try { exists = statSync(file).isFile(); } catch { /* a write may create it */ }
    if (!exists && tool !== "write") return failed(`${tool}: read: file does not exist`);
    if (exists) {
      try {
        if (!isUtf8(readFileSync(file))) return {};
      } catch {
        return {};
      }
    }

    const uri = vscode.Uri.file(file);
    let document: vscode.TextDocument | undefined;
    if (exists) {
      try { document = await vscode.workspace.openTextDocument(uri); } catch { return {}; }
      if (document.isDirty) return failed("unsaved changes in the editor; save or revert them and retry");
    }
    const version = document?.version ?? 0;
    const before = document?.getText() ?? "";
    let after: string;
    try {
      after = applyHookEdit(tool, input, before);
    } catch (error) {
      return failed((error as Error).message);
    }

    if (signal?.aborted) return {};
    const edit = new vscode.WorkspaceEdit();
    if (!exists) {
      // Document insertion cannot reliably set the new file's encoding.
      if (after.startsWith("\uFEFF")) return {};
      await vscode.workspace.fs.createDirectory(vscode.Uri.file(path.dirname(file)));
      edit.createFile(uri);
      edit.insert(uri, new vscode.Position(0, 0), after);
    } else {
      if (document!.isDirty || (document!.version ?? 0) !== version) {
        return failed("the editor document changed while the edit was prepared; re-read and retry");
      }
      edit.replace(uri, fullRange(document!), normalizeEol(stripBom(after)));
    }
    let applied: boolean;
    try {
      if (signal?.aborted) return {};
      applied = await vscode.workspace.applyEdit(edit);
    } catch (error) {
      return failed(`IDE edit outcome is unknown (${(error as Error).message}); inspect the document before retrying`);
    }
    if (!applied) return failed("the editor rejected the workspace edit; inspect the document before retrying");
    const expected = normalizeEol(stripBom(after));
    if (document) {
      // A single replacement advances the version once. A later change may
      // already be visible by the time the extension receives the result.
      const editedVersion = version + 1;
      if (document.version !== editedVersion || normalizeEol(document.getText()) !== expected) {
        return failed("document changed during the IDE edit; inspect the buffer before retrying");
      }
      try {
        if (await document.save()) return handled("applied through the IDE document");
      } catch {
        // Roll back below.
      }
      const restored = await this.restore(document, before, editedVersion, expected);
      return failed(restored
        ? "could not save the editor document; the original text was restored"
        : "could not save the editor document; inspect the mutated buffer before retrying");
    }

    try {
      const created = await vscode.workspace.openTextDocument(uri);
      if (created && normalizeEol(created.getText()) === expected && await created.save()) return handled(`created ${file}`);
    } catch {
      // The creation may already be visible in the editor or on disk.
    }
    return failed("the new document was created but its save outcome is unknown; inspect it before retrying");
  }

  private async restore(document: vscode.TextDocument, before: string, editedVersion: number, editedText: string): Promise<boolean> {
    if (document.version !== editedVersion || normalizeEol(document.getText()) !== editedText) return false;
    try {
      const rollback = new vscode.WorkspaceEdit();
      rollback.replace(vscode.Uri.file(document.uri.fsPath), fullRange(document), before);
      return await vscode.workspace.applyEdit(rollback);
    } catch {
      return false;
    }
  }

  private owns(cwd: string | undefined): boolean {
    return !!cwd && !!this.workspaceRoot && this.insideWorkspace(path.resolve(cwd));
  }

  private insideWorkspace(target: string): boolean {
    if (!this.workspaceRoot) return false;
    const root = canonicalExisting(path.resolve(this.workspaceRoot));
    const resolved = canonicalWithExistingParent(target);
    const fold = process.platform === "win32" || process.platform === "darwin";
    const comparableRoot = fold ? root.toLowerCase() : root;
    const comparableTarget = fold ? resolved.toLowerCase() : resolved;
    const relative = path.relative(comparableRoot, comparableTarget);
    const outside = relative === ".." || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative);
    return !outside;
  }
}

function canonicalExisting(target: string): string {
  try { return realpathSync.native(target); } catch { return path.resolve(target); }
}

function canonicalWithExistingParent(target: string): string {
  const resolved = path.resolve(target);
  let current = resolved;
  const suffix: string[] = [];
  while (!existsSync(current)) {
    const parent = path.dirname(current);
    if (parent === current) break;
    suffix.unshift(path.basename(current));
    current = parent;
  }
  return path.join(canonicalExisting(current), ...suffix);
}

function handled(output: string): Record<string, unknown> {
  return { hookSpecificOutput: { hookEventName: "ToolExecute", handled: true, toolResult: output } };
}

function failed(error: string): Record<string, unknown> {
  return { hookSpecificOutput: { hookEventName: "ToolExecute", handled: true, toolError: error } };
}

function fullRange(document: vscode.TextDocument): vscode.Range {
  const last = Math.max(0, document.lineCount - 1);
  return new vscode.Range(
    new vscode.Position(0, 0),
    new vscode.Position(last, document.lineAt(last).text.length),
  );
}

function normalizeEol(text: string): string {
  return text.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
}

function stripBom(text: string): string {
  return text.startsWith("\uFEFF") ? text.slice(1) : text;
}
