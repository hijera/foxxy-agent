import { afterEach, describe, it, expect, vi } from "vitest";
import {
  consumeComposerSseReader,
  type ContextUsageUpdate,
} from "./consumeComposerSse";
import type { TranscriptItem } from "./types";

// A test that dies before its own vi.restoreAllMocks() must not leave Date.now
// pinned for every test after it.
afterEach(() => vi.restoreAllMocks());

function readerFromChunks(
  chunks: string[],
): ReadableStreamDefaultReader<Uint8Array> {
  const enc = new TextEncoder();
  let i = 0;
  return new ReadableStream<Uint8Array>({
    pull(controller) {
      if (i < chunks.length) {
        controller.enqueue(enc.encode(chunks[i++]!));
      } else {
        controller.close();
      }
    },
  }).getReader();
}

function harness(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  resume?: {
    /** The transcript a re-attach starts from: the turn is already on screen. */
    items: TranscriptItem[];
    /** The fresh id the re-attach mints; the resumed bubble keeps its own. */
    assistantId: string;
  },
) {
  let items: TranscriptItem[] = resume ? [...resume.items] : [];
  const contextUsage: ContextUsageUpdate[] = [];
  return {
    reader,
    dec: new TextDecoder(),
    carry: { buf: "" },
    assistantId: resume?.assistantId ?? "a1",
    applyStreamItems: (fn: (prev: TranscriptItem[]) => TranscriptItem[]) => {
      items = fn(items);
    },
    setTokenUsage: () => {},
    setContextUsage: (u: ContextUsageUpdate) => {
      contextUsage.push(u);
    },
    getContextUsage: () => contextUsage,
    tokenBaselineRef: { current: { input: 0, output: 0, total: 0 } },
    reasoningDurationMsByContentRef: { current: new Map<string, number>() },
    newId: (p: string) => `${p}${++seq}`,
    applyMemoryRunToItems: (prev: TranscriptItem[]) => prev,
    getItems: () => items,
  };
}

let seq = 0;

const text = (s: string) =>
  `data: ${JSON.stringify({ choices: [{ delta: { content: s } }] })}\n\n`;
const reasoning = (s: string) =>
  `data: ${JSON.stringify({ choices: [{ delta: { reasoning_content: s } }] })}\n\n`;
const toolCall = (id: string) =>
  `event: tool_call\ndata: ${JSON.stringify({ toolCallId: id, title: "edit", status: "pending" })}\n\n`;
const DONE = "data: [DONE]\n\n";
const usageUpdate = (used: number, size: number) =>
  `event: usage_update\ndata: ${JSON.stringify({ sessionUpdate: "usage_update", used, size })}\n\n`;

describe("consumeComposerSseReader context usage", () => {
  // "usage_update replaces the displayed current context after compaction"
  // lives in consumeComposerSse.order.test.ts; it was asserted twice.

  it("ignores a usage_update without a positive window size", async () => {
    seq = 0;
    const p = harness(readerFromChunks([usageUpdate(42000, 0), DONE]));
    await consumeComposerSseReader(p);

    expect(p.getContextUsage()).toEqual([]);
  });

  // The last frame never gets its blank line, so only the tail flush at the end
  // of the stream parses it - the shape a reconnect replay leaves behind. It
  // must reach the same handlers the read loop uses, not fall through a shorter
  // copy of the dispatch.
  it("applies an event left in the tail buffer without its blank line", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([
        text("Done."),
        usageUpdate(42000, 200000).replace(/\n\n$/, ""),
      ]),
    );
    await consumeComposerSseReader(p);

    expect(p.getContextUsage()).toEqual([{ used: 42000, size: 200000 }]);
  });
});

describe("consumeComposerSseReader chronological ordering", () => {
  it("keeps thinking, text and actions in arrival order", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([
        reasoning("pondering"),
        text("I will edit the file:"),
        toolCall("call_1"),
        text("Done, it now compiles."),
        DONE,
      ]),
    );
    await consumeComposerSseReader(p);

    expect(p.getItems().map((x) => x.type)).toEqual([
      "thinking",
      "assistant_message",
      "tool_call",
      "assistant_message",
    ]);
  });

  it("keeps reasoning in the middle of an answer from splitting its text bubble", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([
        text("The answer starts "),
        reasoning("a late thought"),
        text("and finishes on the same line."),
        DONE,
      ]),
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual(["thinking", "assistant_message"]);
    expect(items[1]).toMatchObject({
      content: "The answer starts and finishes on the same line.",
    });
  });

  it("keeps reasoning after an action below it and the next text in a new bubble", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([
        text("The answer starts "),
        toolCall("call_1"),
        reasoning("a late thought"),
        text("and finishes below the action."),
        DONE,
      ]),
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual([
      "assistant_message",
      "tool_call",
      "thinking",
      "assistant_message",
    ]);
    expect(items[3]).toMatchObject({
      content: "and finishes below the action.",
    });
  });

  // A re-attach (a mid-turn reconnect, a reloaded page) runs a fresh reader
  // against a transcript that already shows the turn's open bubble, under the
  // id a previous reader gave it. The answer must keep going into that bubble.
  it("keeps a resumed answer whole when late reasoning lands after a reconnect", async () => {
    seq = 100;
    const p = harness(
      readerFromChunks([
        reasoning("a late thought"),
        text("and finishes on the same line."),
        DONE,
      ]),
      {
        assistantId: "a2",
        items: [
          {
            id: "u1",
            type: "user_message",
            content: "Question?",
            createdAtUtc: "2026-11-28T00:00:00Z",
          },
          {
            id: "a1",
            type: "assistant_message",
            content: "The answer starts ",
            streaming: true,
          },
        ],
      },
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual([
      "user_message",
      "thinking",
      "assistant_message",
    ]);
    expect(items[2]).toMatchObject({
      content: "The answer starts and finishes on the same line.",
    });
  });

  // The rows that landed after the resumed bubble before its reader was
  // watching still rotate it: the next text goes below them, not above.
  it("rotates the resumed bubble when rows landed after it", async () => {
    seq = 100;
    const p = harness(
      readerFromChunks([text("and finishes below the action."), DONE]),
      {
        assistantId: "a2",
        items: [
          {
            id: "u1",
            type: "user_message",
            content: "Question?",
            createdAtUtc: "2026-11-28T00:00:00Z",
          },
          {
            id: "a1",
            type: "assistant_message",
            content: "The answer starts ",
            streaming: true,
          },
          {
            id: "t1",
            type: "tool_call",
            toolCallId: "call_1",
            title: "edit",
            status: "completed",
          },
        ],
      },
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual([
      "user_message",
      "assistant_message",
      "tool_call",
      "assistant_message",
    ]);
    expect(items[1]).toMatchObject({
      content: "The answer starts ",
      streaming: false,
    });
    expect(items[3]).toMatchObject({
      content: "and finishes below the action.",
    });
  });

  // A turn that ran tools only can end on a leftover empty assistant row. The
  // next turn opens with its goal row: the goal answer belongs under that row,
  // never in the empty bubble of the turn before it.
  it("keeps a goal turn's answer out of the previous turn's leftover empty bubble", async () => {
    seq = 100;
    const p = harness(
      readerFromChunks([
        reasoning("the goal's thought"),
        text("The goal answer."),
        DONE,
      ]),
      {
        assistantId: "a2",
        items: [
          {
            id: "u1",
            type: "user_message",
            content: "Run the tests.",
            createdAtUtc: "2026-11-28T00:00:00Z",
          },
          {
            id: "t1",
            type: "tool_call",
            toolCallId: "call_1",
            title: "make test",
            status: "completed",
          },
          {
            id: "a1",
            type: "assistant_message",
            content: "",
            streaming: false,
          },
          {
            id: "goal1",
            type: "goal_turn",
            turn: {
              kind: "continue",
              index: 1,
              limit: 10,
              objective: "Ship it",
              reason: "",
              remaining: [],
            },
            createdAtUtc: "2026-11-28T00:01:00Z",
          },
        ],
      },
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual([
      "user_message",
      "tool_call",
      "assistant_message",
      "goal_turn",
      "thinking",
      "assistant_message",
    ]);
    // the leftover bubble of the turn before stays empty and closed
    expect(items[2]).toMatchObject({ content: "", streaming: false });
    expect(items[5]).toMatchObject({ content: "The goal answer." });
  });

  // The same walk past a goal row in a session that has no user message at all.
  it("does not adopt the previous goal turn's bubble for the next goal turn", async () => {
    seq = 100;
    const p = harness(
      readerFromChunks([text("The continuation's answer."), DONE]),
      {
        assistantId: "a2",
        items: [
          {
            id: "goal1",
            type: "goal_turn",
            turn: {
              kind: "kickoff",
              index: 0,
              limit: 10,
              objective: "Ship it",
              reason: "",
              remaining: [],
            },
            createdAtUtc: "2026-11-28T00:00:00Z",
          },
          {
            id: "a1",
            type: "assistant_message",
            content: "",
            streaming: false,
          },
          {
            id: "goal2",
            type: "goal_turn",
            turn: {
              kind: "continue",
              index: 1,
              limit: 10,
              objective: "Ship it",
              reason: "",
              remaining: [],
            },
            createdAtUtc: "2026-11-28T00:01:00Z",
          },
        ],
      },
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    expect(items.map((x) => x.type)).toEqual([
      "goal_turn",
      "assistant_message",
      "goal_turn",
      "assistant_message",
    ]);
    expect(items[1]).toMatchObject({ content: "" });
    expect(items[3]).toMatchObject({
      content: "The continuation's answer.",
    });
  });

  it("puts text after an action into a new bubble below it", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([
        text("before"),
        toolCall("call_1"),
        text("after"),
        DONE,
      ]),
    );
    await consumeComposerSseReader(p);

    const items = p.getItems();
    const bubbles = items.filter(
      (x): x is Extract<TranscriptItem, { type: "assistant_message" }> =>
        x.type === "assistant_message",
    );
    expect(bubbles).toHaveLength(2);
    expect(bubbles[0]?.content).toBe("before");
    expect(bubbles[1]?.content).toBe("after");
    // the action sits between them, not above both
    expect(items.map((x) => x.type)).toEqual([
      "assistant_message",
      "tool_call",
      "assistant_message",
    ]);
  });

  it("does not leave an empty bubble when the turn ends on an action", async () => {
    seq = 0;
    const p = harness(
      readerFromChunks([text("running it"), toolCall("call_1"), DONE]),
    );
    const res = await consumeComposerSseReader(p);
    // Callers drain the RAF-batched tool queue once the stream ends (see App.tsx).
    res.flushToolQueue();

    expect(p.getItems().map((x) => x.type)).toEqual([
      "assistant_message",
      "tool_call",
    ]);
    // the live bubble stays the one that actually holds text
    expect(res.finalAssistantId).toBe("a1");
  });

  it("merges consecutive deltas into a single bubble", async () => {
    seq = 0;
    const p = harness(readerFromChunks([text("Hello "), text("world"), DONE]));
    await consumeComposerSseReader(p);

    const bubbles = p
      .getItems()
      .filter(
        (x): x is Extract<TranscriptItem, { type: "assistant_message" }> =>
          x.type === "assistant_message",
      );
    expect(bubbles).toHaveLength(1);
    expect(bubbles[0]?.content).toBe("Hello world");
  });
});

describe("consumeComposerSseReader tool row timing", () => {
  // The last frame never gets its blank line, so only the tail flush at the end
  // of the stream parses it - the shape a reconnect replay leaves behind. The
  // pending update is a progress ping, not a state change, so the row's start
  // time must survive it.
  it("keeps a pending tool ping replayed from the tail buffer from resetting the row's start time", async () => {
    seq = 0;
    const now = 1_700_000_000_000;
    vi.spyOn(Date, "now").mockReturnValue(now);
    const p = harness(
      readerFromChunks([
        `age: 12000\nevent: tool_call\ndata: ${JSON.stringify({
          toolCallId: "call_1",
          title: "edit",
          status: "pending",
        })}\n\n`,
        `age: 5000\nevent: tool_call_update\ndata: ${JSON.stringify({
          toolCallId: "call_1",
          status: "pending",
        })}`,
      ]),
    );
    const res = await consumeComposerSseReader(p);
    // Callers drain the RAF-batched tool queue once the stream ends (see App.tsx).
    res.flushToolQueue();

    const call = p.getItems().find((x) => x.type === "tool_call");
    expect(call?.type === "tool_call" && call.startedAtMs).toBe(now - 12000);
    expect(call?.type === "tool_call" && call.status).toBe("pending");
  });

  // Only the tool_call frame dates the row's start. An update that carried
  // startedAtMs would slide the clock on every streamed-arguments frame and on
  // every replay: the row's duration collapsed toward zero.
  it("keeps the row's start across in_progress argument frames and their replay", async () => {
    seq = 0;
    const now = 1_700_000_000_000;
    vi.spyOn(Date, "now").mockReturnValue(now);
    const p = harness(
      readerFromChunks([
        `age: 12000\nevent: tool_call\ndata: ${JSON.stringify({
          toolCallId: "call_1",
          title: "edit",
          status: "pending",
        })}\n\n`,
        `age: 5000\nevent: tool_call_update\ndata: ${JSON.stringify({
          toolCallId: "call_1",
          status: "in_progress",
          content: [{ type: "text", content: { type: "text", text: "args" } }],
        })}\n\n`,
        `age: 0\nevent: tool_call_update\ndata: ${JSON.stringify({
          toolCallId: "call_1",
          status: "completed",
          content: [
            { type: "text", content: { type: "text", text: "result" } },
          ],
        })}`,
      ]),
    );
    const res = await consumeComposerSseReader(p);
    // Callers drain the RAF-batched tool queue once the stream ends (see App.tsx).
    res.flushToolQueue();

    const call = p.getItems().find((x) => x.type === "tool_call");
    expect(call?.type === "tool_call" && call.startedAtMs).toBe(now - 12000);
    expect(call?.type === "tool_call" && call.finishedAtMs).toBe(now);
    expect(call?.type === "tool_call" && call.durationMs).toBe(12000);
    expect(call?.type === "tool_call" && call.status).toBe("completed");
  });
});
