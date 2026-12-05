import { opensTurn } from "../chat/backgroundWake";
import type { TranscriptItem } from "../chat/types";

type TextRow = Extract<
  TranscriptItem,
  { type: "thinking" | "assistant_message" }
>;

type OpenFence = {
  marker: "`" | "~";
  length: number;
  prefix: string;
};

const fenceLine = /^( {0,3})(`{3,}|~{3,})(.*)$/;

function nextFenceState(
  state: OpenFence | null,
  text: string,
): OpenFence | null {
  for (const raw of text.split("\n")) {
    // A CRLF line leaves its `\r` at the end, where the marker regex reads it
    // as part of the info string and misses the fence line entirely - while
    // the markdown renderer, which normalizes line endings, does see it.
    const line = raw.endsWith("\r") ? raw.slice(0, -1) : raw;
    const match = fenceLine.exec(line);
    if (!match) continue;
    const run = match[2]!;
    const info = match[3]!;
    if (state) {
      if (
        run[0] === state.marker &&
        run.length >= state.length &&
        info.trim() === ""
      ) {
        state = null;
      }
      continue;
    }
    const marker = run[0] as OpenFence["marker"];
    if (marker === "`" && info.includes("`")) continue;
    state = { marker, length: run.length, prefix: line + "\n" };
  }
  return state;
}

/**
 * The opening fence of every reasoning and assistant row, keyed by row id.
 *
 * The scan follows channel-arrival order, not the display order: a late
 * reasoning delta is displayed above the assistant bubble it continues (so the
 * answer does not split around it), while its text follows that bubble's text
 * in the stream. Such a row carries `afterAssistantId` and is read just after
 * that row. A turn whose rows carry no marks - history rebuilt from a message
 * without segments - is read in the order it stands.
 */
export function markdownFencePrefixes(
  items: readonly TranscriptItem[],
): ReadonlyMap<string, string> {
  const prefixes = new Map<string, string>();
  let open: OpenFence | null = null;
  let turnRows: TextRow[] = [];
  const scan = (row: TextRow) => {
    if (open) prefixes.set(row.id, open.prefix);
    open = nextFenceState(open, row.content);
  };
  const flushTurn = () => {
    if (turnRows.length > 0) {
      const rowAt = new Map<string, number>();
      turnRows.forEach((row, index) => rowAt.set(row.id, index));
      const ordered = turnRows
        .map((row, index) => {
          const anchor =
            row.type === "thinking" ? row.afterAssistantId : undefined;
          const at = anchor === undefined ? undefined : rowAt.get(anchor);
          // Half a step after its anchor; ties keep the display order, which
          // for hoisted rows is the order they arrived in.
          return { row, key: at === undefined ? index : at + 0.5, index };
        })
        .sort((a, b) => a.key - b.key || a.index - b.index);
      for (const { row } of ordered) scan(row);
      turnRows = [];
    }
  };
  for (const item of items) {
    if (!item) continue;
    if (opensTurn(item) || item.type === "compaction") {
      flushTurn();
      open = null;
      continue;
    }
    if (item.type !== "thinking" && item.type !== "assistant_message") {
      continue;
    }
    turnRows.push(item);
  }
  flushTurn();
  return prefixes;
}
