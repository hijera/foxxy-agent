import { t, tp } from "../i18n/i18n";
import { svnOperation } from "../messages/svnActionDisplay";
import {
  browserActionLabel,
  isBrowserToolName,
} from "../messages/browserActionDisplay";
import { readsADirectory } from "../messages/toolDisplayName";
import {
  flattenDiffLines,
  parseDiffPatch,
  type ParsedDiffLine,
} from "../messages/parseDiff";
import { buildTodoToolPreview, type TodoPlanEntry } from "./todoToolPreview";
import { permissionPromptDetail } from "./permissionPromptDisplay";
import type { FoxxyCodePermissionPayload } from "./permissionTypes";
import { permissionBodyText } from "./permissionTypes";
import { parseLoadSkillName } from "./loadSkillDisplay";
import { parseMcpToolName, toolDisplayName } from "../messages/toolDisplayName";

export type PermissionToolCallContext = {
  title?: string | undefined;
  kind?: string | undefined;
  argsText?: string | undefined;
  status?: string | undefined;
  /** Rows captured for this call, including removed or archived items. */
  todoPlan?: TodoPlanEntry[] | undefined;
};

type PermissionPreviewBase = {
  toolName: string;
  title: string;
  header: string;
  meta: string[];
  copyText: string;
  line?: number;
};

export type PermissionToolPreview =
  | (PermissionPreviewBase & { kind: "svn"; argsText: string })
  | (PermissionPreviewBase & { kind: "browser"; argsText: string })
  | (PermissionPreviewBase & { kind: "code"; text: string })
  | (PermissionPreviewBase & { kind: "shell"; text: string })
  | (PermissionPreviewBase & { kind: "action" })
  | (PermissionPreviewBase & { kind: "path" })
  | (PermissionPreviewBase & {
      kind: "move";
      sourcePath: string;
      destinationPath: string;
    })
  | (PermissionPreviewBase & {
      kind: "diff";
      lines: ParsedDiffLine[];
      hunkHeaders: Array<{ at: number; text: string }>;
    })
  | (PermissionPreviewBase & {
      kind: "todo";
      variant: "item" | "plan";
      entries: TodoPlanEntry[];
    })
  | (PermissionPreviewBase & { kind: "plan_exit" });

function normalizedToolName(value: string | undefined): string {
  return (value || "").replace(/^run:\s*/i, "").trim();
}

/** Concrete FoxxyCode tool id, preferring the matching transcript call over its generic ACP kind. */
export function permissionPromptToolName(
  payload: FoxxyCodePermissionPayload,
  context?: PermissionToolCallContext | undefined,
): string {
  return (
    normalizedToolName(context?.title) ||
    normalizedToolName(payload.toolCall.title) ||
    normalizedToolName(context?.kind) ||
    normalizedToolName(payload.toolCall.kind) ||
    "tool"
  );
}

function parseArgsText(text: string): Record<string, unknown> | null {
  const raw = text.trim();
  if (!raw) return null;
  const match = /^Arguments:\s*(\{[\s\S]*\})\s*$/i.exec(raw);
  const candidate = match?.[1] || raw;
  if (!candidate.startsWith("{")) return null;
  try {
    const parsed = JSON.parse(candidate) as unknown;
    return parsed && typeof parsed === "object" && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

function stringArg(args: Record<string, unknown>, ...names: string[]): string {
  for (const name of names) {
    const value = args[name];
    if (typeof value === "string") return value;
  }
  return "";
}

/** Longest argument value that still reads as a label on a row rather than as a body. */
const MAX_LABEL_ARG_CHARS = 120;

/**
 * The first argument of a call that reads as a label: a non-empty single-line string
 * short enough for the row. Arguments are taken in the order the model wrote them, so
 * the leading one wins, which is where a tool puts what it acts on.
 */
function firstLabelArg(args: Record<string, unknown>): string {
  for (const value of Object.values(args)) {
    if (typeof value !== "string" || /[\r\n]/.test(value)) continue;
    const label = value.trim();
    if (label !== "" && label.length <= MAX_LABEL_ARG_CHARS) return label;
  }
  return "";
}

/** A repeated string argument, e.g. the uci commands `config_set` stages. */
function stringListArg(args: Record<string, unknown>, name: string): string[] {
  const value = args[name];
  if (!Array.isArray(value)) return [];
  return value
    .filter((item): item is string => typeof item === "string")
    .map((item) => item.trim())
    .filter((item) => item !== "");
}

function boolArg(
  args: Record<string, unknown>,
  name: string,
  fallback: boolean,
): boolean {
  return typeof args[name] === "boolean" ? args[name] : fallback;
}

function numberArg(
  args: Record<string, unknown>,
  name: string,
  fallback: number,
): number {
  const value = args[name];
  return typeof value === "number" && Number.isFinite(value) ? value : fallback;
}

/**
 * Short "what is this tool acting on" string: file path, command, or search pattern.
 * Never localized — the caller renders it verbatim next to a localized verb.
 *
 * Deliberately not derived from buildToolCallPreview: that one localizes `header` for
 * shell/move tools, puts the whole file body in `text` for write, and re-parses diffs on
 * every call. The live status label recomputes on every transcript change, so it needs a
 * cheap accessor.
 *
 * Returns "" when the arguments have not arrived yet (a `pending` tool call legitimately
 * has none until its `tool_call_update` frame).
 */
export function toolCallTargetText(context: PermissionToolCallContext): string {
  const toolName = (
    normalizedToolName(context.title) ||
    normalizedToolName(context.kind) ||
    ""
  ).toLowerCase();
  const args = parseArgsText(context.argsText || "");
  if (!args) {
    return "";
  }
  // Every scheduler tool acts on, or reads, one job.
  if (toolName.startsWith("foxxycode_scheduler_")) {
    return stringArg(args, "job_id");
  }
  switch (toolName) {
    case "run_command":
    case "ssh_run_command":
      return stringArg(args, "command");
    case "grep":
    case "glob":
      return stringArg(args, "pattern");
    case "websearch":
    case "foxxycode_docs_search":
      return stringArg(args, "query");
    case "foxxycode_docs_read":
      // A page of the documentation built into the binary, with its section.
      return stringArg(args, "page");
    case "http_request": {
      // The method is half of what a request does; the url alone reads like a fetch.
      const method = stringArg(args, "method").toUpperCase();
      const url = stringArg(args, "url");
      return method && url ? method + " " + url : url;
    }
    case "mv":
      return stringArg(args, "src");
    case "worktree_create":
      return stringArg(args, "branch");
    case "spawn_agent":
      return stringArg(args, "agent");
    case "load_skill":
      // Same spelling as the preview header: no leading slash, however it was called.
      return parseLoadSkillName(context.argsText);
    case "question":
      return "";
    case "session_describe":
      // The new name, when the call carries one; filing that only moves tags
      // has no target worth a row's width.
      return stringArg(args, "title");
    case "config_set":
      // Staged uci commands are what the call is about, the way a command is for
      // run_command. One row, so they read as a list rather than as lines.
      return stringListArg(args, "commands").join(", ");
    default: {
      // read / write / edit / apply_patch / mkdir / touch / rm / rmdir / print_tree /
      // plan_* take a path; webfetch takes a url; config_get and config_revert take a
      // dotted config key.
      const known = stringArg(
        args,
        "path",
        "filePath",
        "file_path",
        "url",
        "name",
      );
      if (known || !parseMcpToolName(toolName)) return known;
      // An MCP server names its own arguments, so a call taking none of the above
      // would show nothing at all beside a label that cannot say what it does. The
      // first argument that reads as a label is what such a call is about. Only for
      // those: a FoxxyCode tool landing here keeps naming the argument it is documented
      // to take, so a write without its path never shows the file body instead.
      return firstLabelArg(args);
    }
  }
}

/**
 * The lines a file read takes, spelled the way a mention writes a range: ":120-180"
 * for a 1-based inclusive window (`read` takes a 1-based `offset` and a line count
 * `limit`), ":1-40" for a limit alone, ":120-" for an offset that reads to the end
 * of the file. Returns "" for a read of the whole file, of a directory, and for
 * every other tool:
 * an offset of `foxxycode_docs_read` or `keep_result` is not a line of the path the
 * row names. Kept apart from `toolCallTargetText`, which stays the path alone for
 * the live status line and for `relativeToolTarget`.
 */
export function toolCallTargetRange(
  context: PermissionToolCallContext,
): string {
  const toolName = (
    normalizedToolName(context.title) ||
    normalizedToolName(context.kind) ||
    ""
  ).toLowerCase();
  // A listing has no lines: the tool ignores offset and limit on a directory,
  // and the row calls it one on the same evidence (toolDisplayName).
  if (toolName !== "read" || readsADirectory(context.argsText)) return "";
  const args = parseArgsText(context.argsText || "");
  if (!args) return "";
  // Only a whole number is a line: the tool refuses a call that passes
  // anything else, so such a call names no range at all.
  const lineArg = (name: string): number | null => {
    const value = args[name];
    if (value === undefined || value === null) return 0;
    return typeof value === "number" && Number.isInteger(value) ? value : null;
  };
  const offset = lineArg("offset");
  const limit = lineArg("limit");
  if (offset === null || limit === null) return "";
  // An offset below 1 reads from the first line, as the tool does.
  const start = Math.max(1, offset);
  if (limit > 0) return `:${start}-${start + limit - 1}`;
  return start > 1 ? `:${start}-` : "";
}

/** Argument names whose value is a filesystem path rather than a url or a name. */
const PATH_ARGS = ["path", "filePath", "file_path", "src"];

/**
 * Whether the target of this call is a filesystem path, so a row may spell it
 * relative to the session's directory (see `relativeToolTarget`). A command, a
 * search pattern, a url, a skill or an agent name is not one, and rewriting it
 * against a directory would say something the call never meant.
 */
export function toolCallTargetIsPath(
  context: PermissionToolCallContext,
): boolean {
  const toolName = (
    normalizedToolName(context.title) ||
    normalizedToolName(context.kind) ||
    ""
  ).toLowerCase();
  switch (toolName) {
    case "run_command":
    case "ssh_run_command":
    case "grep":
    case "glob":
    case "websearch":
    case "webfetch":
    case "http_request":
    case "foxxycode_docs_search":
    case "foxxycode_docs_read":
    case "spawn_agent":
    case "load_skill":
    case "question":
    case "config_get":
    case "config_set":
    case "config_revert":
      // A dotted config key looks like nothing on disk; respelling it against the
      // session directory would say something the call never meant.
      return false;
    default: {
      const args = parseArgsText(context.argsText || "");
      return !!args && stringArg(args, ...PATH_ARGS) !== "";
    }
  }
}

function questionForTool(
  toolName: string,
  args: Record<string, unknown>,
): string {
  switch (toolName.toLowerCase()) {
    case "run_command":
    case "ssh_run_command":
      return t("prompts.permissionQuestion.runCommand");
    case "write":
    case "write_file":
      return t("prompts.permissionQuestion.write");
    case "edit":
      return t("prompts.permissionQuestion.edit");
    case "apply_patch":
      return t("prompts.permissionQuestion.applyPatch");
    case "mkdir":
      return t("prompts.permissionQuestion.mkdir");
    case "touch":
      return t("prompts.permissionQuestion.touch");
    case "mv":
      return t("prompts.permissionQuestion.mv");
    case "rm":
      return boolArg(args, "recursive", false)
        ? t("prompts.permissionQuestion.rmRecursive")
        : t("prompts.permissionQuestion.rm");
    case "rmdir":
      return t("prompts.permissionQuestion.rmdir");
    case "http_request":
      return t("prompts.permissionQuestion.httpRequest");
    default:
      return t("prompts.permissionQuestion.fallback");
  }
}

function editDiffLines(oldString: string, newString: string): ParsedDiffLine[] {
  const oldLines = oldString === "" ? [] : oldString.split(/\r?\n/);
  const newLines = newString === "" ? [] : newString.split(/\r?\n/);
  let prefix = 0;
  while (
    prefix < oldLines.length &&
    prefix < newLines.length &&
    oldLines[prefix] === newLines[prefix]
  ) {
    prefix++;
  }
  let suffix = 0;
  while (
    suffix < oldLines.length - prefix &&
    suffix < newLines.length - prefix &&
    oldLines[oldLines.length - 1 - suffix] ===
      newLines[newLines.length - 1 - suffix]
  ) {
    suffix++;
  }

  const contextBefore = Math.min(prefix, 2);
  const contextAfter = Math.min(suffix, 2);
  const rows: ParsedDiffLine[] = [];
  for (let i = prefix - contextBefore; i < prefix; i++) {
    rows.push({
      kind: "ctx",
      oldNo: i + 1,
      newNo: i + 1,
      content: oldLines[i] || "",
    });
  }
  for (let i = prefix; i < oldLines.length - suffix; i++) {
    rows.push({
      kind: "del",
      oldNo: i + 1,
      newNo: null,
      content: oldLines[i] || "",
    });
  }
  for (let i = prefix; i < newLines.length - suffix; i++) {
    rows.push({
      kind: "add",
      oldNo: null,
      newNo: i + 1,
      content: newLines[i] || "",
    });
  }
  for (let offset = contextAfter; offset > 0; offset--) {
    const oldIndex = oldLines.length - offset;
    const newIndex = newLines.length - offset;
    rows.push({
      kind: "ctx",
      oldNo: oldIndex + 1,
      newNo: newIndex + 1,
      content: oldLines[oldIndex] || "",
    });
  }
  return rows;
}

function diffMeta(lines: ParsedDiffLine[]): string[] {
  const additions = lines.filter((line) => line.kind === "add").length;
  const deletions = lines.filter((line) => line.kind === "del").length;
  return ["+" + additions, "−" + deletions];
}

/**
 * Render-ready diff body for a unified patch.
 *
 * Shared by the apply_patch permission preview and the session changes viewer so
 * both count and lay out a diff the same way; the viewer overrides toolName and
 * title, which only affect the permission question and the aria-label.
 */
export function diffPreviewFromPatch(
  patch: string,
  path: string,
): PermissionToolPreview {
  const parsed = parseDiffPatch(patch, path);
  const lines = flattenDiffLines(parsed);
  let at = 0;
  const hunkHeaders = parsed.hunks.map((hunk) => {
    const row = { at, text: hunk.header };
    at += hunk.lines.length;
    return row;
  });
  return {
    toolName: "apply_patch",
    title: "",
    header: parsed.filePath || path,
    meta: diffMeta(lines),
    copyText: patch,
    kind: "diff",
    lines,
    hunkHeaders,
  };
}

/**
 * Whether a preview body carries nothing but an empty argument object. Decided on the
 * parsed value, so `{ }` and a pretty-printed `{\n}` count as empty too, while text that
 * does not parse - a truncated history preview, an ACP rationale - stays a body worth
 * showing rather than being mistaken for a call without arguments.
 */
function isEmptyArgsText(text: string): boolean {
  const raw = text.trim();
  if (raw === "") return true;
  const parsed = parseArgsText(raw);
  return parsed !== null && Object.keys(parsed).length === 0;
}

/** Tool-specific, render-ready preview shared by permission gates and transcript foldouts. */
export function buildToolCallPreview(
  context: PermissionToolCallContext,
  fallback = "",
): PermissionToolPreview {
  const toolName =
    normalizedToolName(context.title) ||
    normalizedToolName(context.kind) ||
    "tool";
  const normalized = toolName.toLowerCase();
  const parsedArgs = parseArgsText(context.argsText || "");
  const args = parsedArgs || {};
  const title = questionForTool(normalized, args);
  const svnOp = svnOperation(normalized);
  if (svnOp) {
    const argsText = parsedArgs
      ? JSON.stringify(parsedArgs)
      : context.argsText || fallback;
    return {
      toolName,
      title,
      header: t(`messages.svn.operation.${svnOp}`),
      meta: [],
      copyText: argsText,
      kind: "svn",
      argsText,
    };
  }
  if (isBrowserToolName(normalized)) {
    const argsText = Object.keys(args).length
      ? JSON.stringify(args)
      : context.argsText || fallback;
    return {
      toolName,
      title,
      header: browserActionLabel(toolName, argsText, "pending", t),
      meta: [],
      copyText: argsText,
      kind: "browser",
      argsText,
    };
  }
  const todoPreview = buildTodoToolPreview({
    toolName,
    argsText: context.argsText,
    planSnapshot: context.todoPlan,
  });
  if (todoPreview) {
    let header = t("todoPreview.header.plan");
    let meta: string[];
    if (todoPreview.variant === "item") {
      const { position, fromPosition, total } = todoPreview;
      switch (normalized) {
        case "foxxycode_todo_item_add":
          header = t("todoPreview.header.add");
          break;
        case "foxxycode_todo_item_remove":
          header = t("todoPreview.header.remove");
          break;
        case "foxxycode_todo_item_move":
          header =
            fromPosition === position
              ? t("todoPreview.header.unchanged")
              : t("todoPreview.header.move");
          break;
        default:
          header = t("todoPreview.header.item");
      }
      meta = [];
      if (fromPosition && fromPosition !== position && !total) {
        meta.push(String(fromPosition) + " → " + String(position));
      } else if (position && todoPreview.entries[0]?.status !== "unknown") {
        const label = total
          ? t("todoPreview.meta.position", { position, total })
          : t("todoPreview.meta.positionOnly", { position });
        meta.push(
          fromPosition && fromPosition !== position
            ? String(fromPosition) + " → " + label
            : label,
        );
      }
    } else {
      if (normalized === "foxxycode_todo_plan_archive")
        header = t("todoPreview.header.archive");
      meta = [
        tp("todoPreview.meta.completed", todoPreview.completed),
        tp("todoPreview.meta.items", todoPreview.total),
      ];
    }
    return {
      toolName,
      title,
      header:
        context.status !== undefined && context.status !== "completed"
          ? toolDisplayName(toolName)
          : header,
      meta,
      copyText: "",
      kind: "todo",
      variant: todoPreview.variant,
      // A row rebuilt from the arguments alone has no text of its own.
      entries: todoPreview.entries.map((entry) =>
        entry.content
          ? entry
          : {
              ...entry,
              content: t("todoPreview.item.fallback", {
                position:
                  todoPreview.variant === "item"
                    ? (todoPreview.fromPosition ?? todoPreview.position)
                    : 0,
              }),
            },
      ),
    };
  }

  if (normalized === "plan_exit") {
    return {
      toolName,
      title,
      header: t("planExit.preview.header"),
      meta: [],
      copyText: "",
      kind: "plan_exit",
    };
  }

  if (normalized === "run_command" || normalized === "ssh_run_command") {
    const command = stringArg(args, "command") || fallback;
    const timeout = numberArg(args, "timeout_seconds", 30);
    return {
      toolName,
      title,
      header:
        normalized === "ssh_run_command"
          ? t("prompts.permissionHeader.sshShell")
          : t("prompts.permissionHeader.shell"),
      meta: [t("prompts.permissionMeta.timeout", { seconds: timeout })],
      copyText: command,
      kind: "shell",
      text: command,
    };
  }

  if (normalized === "load_skill") {
    // The skill is what the call is about, and the transcript row already names it next
    // to the label; a `{"name": "..."}` code block would only repeat it.
    const skill = parseLoadSkillName(context.argsText);
    return {
      toolName,
      title,
      header: skill,
      meta: [],
      copyText: skill,
      kind: "path",
    };
  }

  if (normalized === "websearch" || normalized === "webfetch") {
    // The query and the url are the whole of the call; a `{"query": "..."}` block
    // beside a row that already shows it is punctuation, not information.
    const subject = stringArg(args, "query", "url");
    const meta: string[] = [];
    if (normalized === "websearch") {
      // Every parameter the search ran with, defaults included, so the header
      // says what was asked for without opening the arguments: the tool starts
      // at page 1 and returns 15 rows, never more than 25.
      const page = Math.max(1, numberArg(args, "page", 1));
      meta.push(t("prompts.permissionMeta.page", { page }));
      const requested = numberArg(args, "max_results", 0);
      const maxResults = requested > 0 ? Math.min(requested, 25) : 15;
      meta.push(t("prompts.permissionMeta.maxResults", { count: maxResults }));
      const site = stringArg(args, "site");
      if (site) meta.push(t("prompts.permissionMeta.site", { site }));
    }
    return {
      toolName,
      title,
      header: subject,
      meta,
      copyText: subject,
      kind: "path",
    };
  }

  if (normalized === "config_get" || normalized === "config_revert") {
    // The dotted key is the whole of the call and the row already names it, so a
    // `{"path": "..."}` block would only repeat it - same reasoning as load_skill.
    const key = stringArg(args, "path");
    return {
      toolName,
      title,
      header: key,
      meta: [],
      copyText: key,
      kind: "path",
    };
  }

  if (normalized === "config_set") {
    // Staged edits are uci command lines. Read as lines they are a command block
    // like a shell call; read as a JSON array of strings they are punctuation.
    const commands = stringListArg(args, "commands");
    const text = commands.join("\n");
    return {
      toolName,
      title,
      header: "",
      meta: [],
      copyText: text,
      kind: "code",
      text,
    };
  }

  if (normalized === "apply_patch") {
    const path = stringArg(args, "path", "filePath");
    const patch = stringArg(args, "patch", "diff");
    return { ...diffPreviewFromPatch(patch, path), toolName, title };
  }

  if (normalized === "edit") {
    const path = stringArg(args, "path");
    const oldString = stringArg(args, "oldString");
    const newString = stringArg(args, "newString");
    const lines = editDiffLines(oldString, newString);
    const meta = diffMeta(lines);
    if (boolArg(args, "replaceAll", false)) {
      meta.push(t("prompts.permissionMeta.replaceAll"));
    }
    return {
      toolName,
      title,
      header: path,
      meta,
      copyText: newString,
      kind: "diff",
      lines,
      hunkHeaders: [],
    };
  }

  if (normalized === "write" || normalized === "write_file") {
    const path = stringArg(args, "path", "filePath");
    const content = stringArg(args, "content");
    return {
      toolName,
      title,
      header: path,
      meta: [tp("prompts.permissionMeta.chars", content.length)],
      copyText: content,
      kind: "code",
      text: content,
    };
  }

  if (normalized === "mv") {
    const sourcePath = stringArg(args, "src");
    const destinationPath = stringArg(args, "dst");
    return {
      toolName,
      title,
      header: t("prompts.permissionHeader.move"),
      meta: [],
      copyText: (sourcePath + "\n" + destinationPath).trim(),
      kind: "move",
      sourcePath,
      destinationPath,
    };
  }

  const path = stringArg(args, "path");
  if (normalized === "mkdir") {
    return {
      toolName,
      title,
      header: path,
      meta: [
        boolArg(args, "parents", true)
          ? t("prompts.permissionMeta.createParents")
          : t("prompts.permissionMeta.directParentOnly"),
      ],
      copyText: path,
      kind: "path",
    };
  }
  if (normalized === "touch") {
    return {
      toolName,
      title,
      header: path,
      meta: [
        boolArg(args, "create_parents", true)
          ? t("prompts.permissionMeta.createParents")
          : t("prompts.permissionMeta.existingParentsOnly"),
      ],
      copyText: path,
      kind: "path",
    };
  }
  if (normalized === "rm") {
    const recursive = boolArg(args, "recursive", false);
    return {
      toolName,
      title,
      header: path,
      meta: recursive ? [t("prompts.permissionMeta.recursive")] : [],
      copyText: path,
      kind: "path",
    };
  }
  if (normalized === "rmdir") {
    return {
      toolName,
      title,
      header: path,
      meta: [t("prompts.permissionMeta.emptyDirectoryOnly")],
      copyText: path,
      kind: "path",
    };
  }

  if (normalized === "read" || normalized === "list_dir") {
    const meta: string[] = [];
    const offset = numberArg(args, "offset", 0);
    const limit = numberArg(args, "limit", 0);
    if (offset > 0)
      meta.push(t("prompts.permissionMeta.fromLine", { line: offset }));
    if (limit > 0) meta.push(tp("prompts.permissionMeta.lines", limit));
    if (boolArg(args, "recursive", false)) {
      meta.push(t("prompts.permissionMeta.recursive"));
    }
    if (boolArg(args, "show_hidden", false)) {
      meta.push(t("prompts.permissionMeta.hiddenFiles"));
    }
    return {
      toolName,
      title,
      header:
        stringArg(args, "path") || t("prompts.permissionHeader.workspace"),
      meta,
      copyText: stringArg(args, "path"),
      kind: "path",
      line: Math.max(1, offset),
    };
  }

  if (normalized === "grep" || normalized === "glob") {
    const pattern = stringArg(args, "pattern");
    const meta: string[] = [];
    const glob = stringArg(args, "glob");
    if (glob) meta.push(glob);
    if (boolArg(args, "case_sensitive", false)) {
      meta.push(t("prompts.permissionMeta.caseSensitive"));
    }
    const maxResults = numberArg(args, "max_results", 0);
    if (maxResults > 0) {
      meta.push(t("prompts.permissionMeta.maxResults", { count: maxResults }));
    }
    return {
      toolName,
      title,
      header:
        stringArg(args, "path") || t("prompts.permissionHeader.workspace"),
      meta,
      copyText: pattern,
      kind: "code",
      text: pattern,
    };
  }

  if (normalized === "print_tree") {
    const depth = numberArg(args, "depth", 0);
    return {
      toolName,
      title,
      header:
        stringArg(args, "path") || t("prompts.permissionHeader.workspace"),
      meta: depth > 0 ? [t("prompts.permissionMeta.depth", { depth })] : [],
      copyText: stringArg(args, "path"),
      kind: "path",
    };
  }

  const text =
    fallback ||
    (Object.keys(args).length > 0 ? JSON.stringify(args, null, 2) : "");
  // A call that takes no input has nothing to preview, and an empty JSON object is not
  // information. Name the action instead, the way plan_exit names its transition.
  if (Object.keys(args).length === 0 && isEmptyArgsText(text)) {
    return {
      toolName,
      title,
      header: toolDisplayName(toolName),
      meta: [],
      copyText: "",
      kind: "action",
    };
  }
  return {
    toolName,
    title,
    header: "",
    meta: [],
    copyText: text,
    kind: "code",
    text,
  };
}

/** Permission wrapper that can fall back to the ACP content when transcript args are absent. */
export function buildPermissionToolPreview(
  payload: FoxxyCodePermissionPayload,
  context?: PermissionToolCallContext | undefined,
): PermissionToolPreview {
  const toolName = permissionPromptToolName(payload, context);
  const argsText = context?.argsText || permissionBodyText(payload);
  return buildToolCallPreview(
    { title: toolName, kind: context?.kind, argsText, status: "pending" },
    permissionPromptDetail(payload),
  );
}
