import { opensTurn } from "../chat/backgroundWake";
import type { TranscriptItem } from "../chat/types";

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
  for (const line of text.split("\n")) {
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

export function markdownFencePrefixes(
  items: readonly TranscriptItem[],
): ReadonlyMap<string, string> {
  const prefixes = new Map<string, string>();
  let open: OpenFence | null = null;
  for (const item of items) {
    if (!item) continue;
    if (opensTurn(item) || item.type === "compaction") {
      open = null;
      continue;
    }
    if (item.type !== "thinking" && item.type !== "assistant_message") {
      continue;
    }
    if (open) prefixes.set(item.id, open.prefix);
    open = nextFenceState(open, item.content);
  }
  return prefixes;
}
