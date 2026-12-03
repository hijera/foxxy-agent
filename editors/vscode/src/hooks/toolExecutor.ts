import * as vscode from "vscode";
import { isUtf8 } from "node:buffer";
import { existsSync, readFileSync, statSync } from "node:fs";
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
  constructor(
    private readonly workspaceRoot: string | undefined,
    private readonly enabled: () => boolean,
  ) {}

  async execute(payload: HookPayload): Promise<Record<string, unknown>> {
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
    const before = document?.getText() ?? "";
    let after: string;
    try {
      after = applyHookEdit(tool, input, before);
    } catch (error) {
      return failed((error as Error).message);
    }

    const edit = new vscode.WorkspaceEdit();
    if (!exists) {
      await vscode.workspace.fs.createDirectory(vscode.Uri.file(path.dirname(file)));
      edit.createFile(uri);
      edit.insert(uri, new vscode.Position(0, 0), stripBom(after));
    } else {
      edit.replace(uri, fullRange(document!), normalizeEol(stripBom(after)));
    }
    if (!(await vscode.workspace.applyEdit(edit))) return failed("the editor rejected the workspace edit");
    if (exists) {
      if (!(await document!.save())) return failed("could not save the editor document");
    } else {
      const created = await vscode.workspace.openTextDocument(uri);
      if (created && !(await created.save())) return failed("could not save the new document");
    }
    return handled(exists ? "applied through the IDE document" : `created ${file}`);
  }

  private owns(cwd: string | undefined): boolean {
    return !!cwd && !!this.workspaceRoot && this.insideWorkspace(path.resolve(cwd));
  }

  private insideWorkspace(target: string): boolean {
    if (!this.workspaceRoot) return false;
    const root = path.resolve(this.workspaceRoot);
    const relative = path.relative(root, path.resolve(target));
    const outside = relative === ".." || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative);
    return !outside;
  }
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
