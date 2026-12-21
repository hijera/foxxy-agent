export type TodoPlanEntry = {
  content: string;
  status: string;
};

// Counts only: the caller localizes the header and meta line (the fork routes
// every visible string through t()/tp(), so this module stays pure).
export type TodoToolPreview =
  | {
      variant: "item";
      /** 1-based position, or 0 for an append without a snapshot. */
      position: number;
      fromPosition?: number;
      /** Plan length; 0 when the row was rebuilt from the call arguments alone. */
      total: number;
      /** A row with empty content was rebuilt from the arguments: the caller labels it. */
      entries: TodoPlanEntry[];
    }
  | {
      variant: "plan";
      completed: number;
      total: number;
      entries: TodoPlanEntry[];
    };

type TodoToolPreviewInput = {
  toolName: string;
  argsText?: string | undefined;
  planSnapshot?: readonly TodoPlanEntry[] | undefined;
};

const todoStatuses = new Set([
  "pending",
  "in_progress",
  "completed",
  "failed",
  "cancelled",
]);

function objectArgs(text: string | undefined): Record<string, unknown> | null {
  if (!text?.trim()) return null;
  try {
    const value = JSON.parse(text) as unknown;
    return value && typeof value === "object" && !Array.isArray(value)
      ? (value as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

function validIndex(value: unknown, min = 0): value is number {
  return (
    typeof value === "number" && Number.isSafeInteger(value) && value >= min
  );
}

/** Validates untyped HTTP/SSE data before it enters the transcript state. */
export function normalizeTodoPlanSnapshot(
  value: unknown,
): TodoPlanEntry[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const entries: TodoPlanEntry[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) {
      return undefined;
    }
    const row = item as Record<string, unknown>;
    const content = typeof row.content === "string" ? row.content.trim() : "";
    const status = typeof row.status === "string" ? row.status.trim() : "";
    if (!content || !todoStatuses.has(status)) return undefined;
    entries.push({ content, status });
  }
  return entries;
}

/**
 * Parses the markdown checklist foxxycode_todo_plan_replace takes as its argument,
 * mirroring internal/tools/todo/markdown.go: a `- ` / `* ` list line is an entry,
 * `[x]` marks it completed, anything else on the line is pending; other lines
 * are ignored.
 */
export function parsePlanMarkdown(markdown: string): TodoPlanEntry[] {
  const entries: TodoPlanEntry[] = [];
  const normalized = markdown.replace(/\\n/g, "\n");
  for (const raw of normalized.split("\n")) {
    const line = raw.trim();
    if (!line) continue;
    const prefix = ["- ", "* "].find((p) => line.startsWith(p));
    if (prefix === undefined) continue;
    let rest = line.slice(prefix.length).trim();
    let status = "pending";
    if (/^\[[xX]\]/.test(rest)) {
      status = "completed";
      rest = rest.slice(3).trim();
    } else if (rest.startsWith("[ ]")) {
      rest = rest.slice(3).trim();
    }
    if (!rest) continue;
    entries.push({ content: rest, status });
  }
  return entries;
}

export function isTodoPreviewTool(toolName: string): boolean {
  return /^foxxycode_todo_(item_(add|update|remove|move)|plan_(read|replace|archive))$/.test(
    toolName.trim().toLowerCase(),
  );
}

/**
 * Builds a stable timeline preview for a todo tool call. The plan snapshot saved
 * with the call is the source of truth; when a reloaded transcript carries none
 * (older session, branch, snapshot lost) the call arguments still describe the
 * change, so the card keeps its todo shape instead of falling back to raw JSON.
 */
export function buildTodoToolPreview(
  input: TodoToolPreviewInput,
): TodoToolPreview | null {
  const toolName = input.toolName.trim().toLowerCase();
  if (!isTodoPreviewTool(toolName)) return null;
  const entries = normalizeTodoPlanSnapshot(input.planSnapshot);
  const args = objectArgs(input.argsText);

  if (toolName.startsWith("foxxycode_todo_item_")) {
    if (!args) return null;
    const total = entries?.length ?? 0;
    const content = typeof args.content === "string" ? args.content.trim() : "";
    let index: number;
    let from: number | undefined;
    if (toolName === "foxxycode_todo_item_add") {
      if (!content) return null;
      const after = args.after_index;
      if (after != null && !validIndex(after, -1)) return null;
      index = after == null ? total - 1 : after + 1;
    } else if (toolName === "foxxycode_todo_item_move") {
      if (!validIndex(args.from_index) || !validIndex(args.to_index))
        return null;
      from = args.from_index;
      index = args.to_index;
    } else {
      if (!validIndex(args.index)) return null;
      index = args.index;
    }
    if (total && (index >= total || (from !== undefined && from >= total)))
      return null;
    const status =
      from !== undefined || toolName === "foxxycode_todo_item_remove"
        ? "unknown"
        : typeof args.status === "string" &&
            todoStatuses.has(args.status.trim())
          ? args.status.trim()
          : "pending";
    return {
      variant: "item",
      position: index + 1,
      ...(from === undefined ? {} : { fromPosition: from + 1 }),
      total,
      entries: [entries?.[index] ?? { content, status }],
    };
  }

  if (toolName.startsWith("foxxycode_todo_plan_")) {
    const rows =
      entries && entries.length > 0
        ? entries
        : toolName === "foxxycode_todo_plan_replace" &&
            typeof args?.markdown === "string"
          ? parsePlanMarkdown(args.markdown)
          : [];
    if (rows.length === 0) return null;
    const completed = rows.filter(
      (entry) => entry.status === "completed",
    ).length;
    return {
      variant: "plan",
      completed,
      total: rows.length,
      entries: rows,
    };
  }

  return null;
}

// Only suppress the complete native response. A hook can replace the result
// or append feedback even on success. Keep those responses and archive paths.
export function isTodoBoilerplate(
  name: string,
  result: string,
  rows: readonly TodoPlanEntry[],
): boolean {
  const text = result.trim();
  switch (name) {
    case "foxxycode_todo_item_add":
      return /^added plan item \(\d+ rows total\)$/.test(text);
    case "foxxycode_todo_item_remove":
      return /^removed item at index \d+ \(\d+ items remaining\)$/.test(text);
    case "foxxycode_todo_item_update":
      return /^updated item \d+$/.test(text);
    case "foxxycode_todo_item_move":
      return /^(?:moved item from index \d+ to index \d+|item \d+ unchanged \(from_index equals to_index\))$/.test(
        text,
      );
    case "foxxycode_todo_plan_replace":
      return /^replaced todo plan with \d+ items$/.test(text);
    case "foxxycode_todo_plan_read":
      // Mirror FormatPlanMarkdown so an extra line is never discarded.
      return (
        text ===
        rows
          .map(({ status, content }) => {
            const mark = status === "completed" ? "[x]" : "[ ]";
            const detail =
              status === "pending" || status === "completed"
                ? ""
                : " `" + status + "`";
            return "- " + mark + " " + content + detail;
          })
          .join("\n")
      );
    default:
      return false;
  }
}
