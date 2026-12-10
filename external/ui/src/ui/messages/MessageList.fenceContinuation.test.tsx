import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

afterEach(() => {
  cleanup();
});
import {
  consumeComposerSseReader,
  type ContextUsageUpdate,
} from "../chat/consumeComposerSse";
import type { TranscriptItem } from "../chat/types";
import { MessageList } from "./MessageList";

function openThinking(container: HTMLElement) {
  const details = container.querySelector<HTMLDetailsElement>(
    "details.thinking-details",
  );
  if (!details) throw new Error("thinking details missing");
  details.open = true;
  fireEvent(details, new Event("toggle"));
}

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

function sseHarness(reader: ReadableStreamDefaultReader<Uint8Array>) {
  let items: TranscriptItem[] = [];
  let seq = 0;
  return {
    reader,
    dec: new TextDecoder(),
    carry: { buf: "" },
    assistantId: "a_live",
    applyStreamItems: (fn: (prev: TranscriptItem[]) => TranscriptItem[]) => {
      items = fn(items);
    },
    setTokenUsage: () => {},
    setContextUsage: (_u: ContextUsageUpdate) => {},
    tokenBaselineRef: { current: { input: 0, output: 0, total: 0 } },
    reasoningDurationMsByContentRef: { current: new Map<string, number>() },
    newId: (p: string) => `${p}${++seq}`,
    applyMemoryRunToItems: (prev: TranscriptItem[]) => prev,
    getItems: () => items,
  };
}

const textFrame = (s: string) =>
  `data: ${JSON.stringify({ choices: [{ delta: { content: s } }] })}\n\n`;
const reasoningFrame = (s: string) =>
  `data: ${JSON.stringify({ choices: [{ delta: { reasoning_content: s } }] })}\n\n`;
const DONE = "data: [DONE]\n\n";

test("a fence opened in reasoning continues in assistant content across a tool row and a render slice", () => {
  const items: TranscriptItem[] = [
    { id: "u1", type: "user_message", content: "inspect the code" },
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "Recent versions have:\n\n ```js\nconst before = 1",
    },
    {
      id: "t1",
      type: "tool_call",
      toolCallId: "call-1",
      title: "read",
      status: "completed",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "const after = 2\n```\n\nAfter the fence.",
    },
  ];

  const { container } = render(
    <MessageList items={items} renderStart={1} renderEnd={items.length} />,
  );
  openThinking(container);

  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).toHaveTextContent("const before = 1");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).toHaveTextContent("const after = 2");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).not.toHaveTextContent("After the fence.");
  expect(screen.getByText("After the fence.")).toBeInTheDocument();
});

test("a fence opened before the rendered slice still continues inside it", () => {
  const items: TranscriptItem[] = [
    { id: "u1", type: "user_message", content: "inspect the code" },
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "```js\nconst before = 1",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "const after = 2\n```\n\nAfter the fence.",
    },
  ];

  // The opening row `r1` stands before the window; only the answer renders.
  const { container } = render(
    <MessageList items={items} renderStart={2} renderEnd={items.length} />,
  );

  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).toHaveTextContent("const after = 2");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).not.toHaveTextContent("After the fence.");
  expect(screen.getByText("After the fence.")).toBeInTheDocument();
});

test("a fence opened in an answer continues in late reasoning", () => {
  const items: TranscriptItem[] = [
    {
      id: "a1",
      type: "assistant_message",
      content: "Example:\n\n```ts\nconst first = 1",
    },
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "const second = 2\n```\n\nDone.",
      afterAssistantId: "a1",
    },
  ];

  const { container } = render(<MessageList items={items} />);
  openThinking(container);

  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).toHaveTextContent("const second = 2");
  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).not.toHaveTextContent("Done.");
  expect(screen.getByText("Done.")).toBeInTheDocument();
});

test("a compaction between an open fence and the next answer resets it", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "```js\nconst unclosed = true",
    },
    { id: "c1", type: "compaction", summary: "earlier turns folded" },
    { id: "a1", type: "assistant_message", content: "fresh answer" },
  ];

  const { container } = render(<MessageList items={items} />);

  expect(container.querySelector(".msg-assistant .md-code")).toBeNull();
  expect(screen.getByText("fresh answer")).toBeInTheDocument();
});

test("a fence opened in streamed answer text continues in reasoning that lands above it", async () => {
  // The production path: answer text first, then a late reasoning delta. The
  // stream hoists the thinking row above the bubble it continues, and the
  // fence must still follow the order the two channels arrived in.
  const p = sseHarness(
    readerFromChunks([
      textFrame("```ts\nconst first = 1"),
      reasoningFrame("const second = 2\n```\n\nDone."),
      DONE,
    ]),
  );
  await consumeComposerSseReader(p);
  const items = p.getItems();
  expect(items.map((x) => x.type)).toEqual(["thinking", "assistant_message"]);

  const { container } = render(<MessageList items={items} />);
  openThinking(container);

  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).toHaveTextContent("const second = 2");
  expect(
    container.querySelector(".thinking-body .md-code pre"),
  ).not.toHaveTextContent("Done.");
  expect(screen.getByText("Done.")).toBeInTheDocument();
  // The answer row renders its own fence as code, never the fence line as content.
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).toHaveTextContent("const first = 1");
  expect(
    container.querySelector(".msg-assistant .md-code pre"),
  ).not.toHaveTextContent("```ts");
});
