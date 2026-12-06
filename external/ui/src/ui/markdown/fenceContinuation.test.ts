import { expect, test } from "vitest";
import type { TranscriptItem } from "../chat/types";
import { markdownFencePrefixes } from "./fenceContinuation";

test("closing a fence stops the continuation and a new turn resets it", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "```js\nconst a = 1",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "const b = 2\n```",
    },
    { id: "r2", type: "thinking", status: "completed", content: "plain" },
    { id: "u1", type: "user_message", content: "next" },
    {
      id: "r3",
      type: "thinking",
      status: "completed",
      content: "```js\nconst unclosed = true",
    },
    { id: "u2", type: "user_message", content: "reset" },
    { id: "a2", type: "assistant_message", content: "fresh answer" },
  ];

  const prefixes = markdownFencePrefixes(items);
  expect(prefixes.get("a1")).toBe("```js\n");
  expect(prefixes.has("r2")).toBe(false);
  expect(prefixes.get("a2")).toBeUndefined();
  expect(prefixes.has("r3")).toBe(false);
});

test("a longer fence is not closed by a shorter marker and tilde fences also continue", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "````js\nconst a = 1\n```",
    },
    { id: "a1", type: "assistant_message", content: "const b = 2\n````" },
    {
      id: "r2",
      type: "thinking",
      status: "completed",
      content: "~~~text\ncontinued",
    },
    { id: "a2", type: "assistant_message", content: "done\n~~~" },
    { id: "a3", type: "assistant_message", content: "plain" },
  ];

  const prefixes = markdownFencePrefixes(items);
  expect(prefixes.get("a1")).toBe("````js\n");
  expect(prefixes.get("a2")).toBe("~~~text\n");
  expect(prefixes.has("a3")).toBe(false);
});

test("a backtick in a backtick fence info string is not an opening fence", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "prefix\n```js`not-a-fence\nconst a = 1",
    },
    { id: "a1", type: "assistant_message", content: "plain" },
  ];

  expect(markdownFencePrefixes(items).size).toBe(0);
});

test("fence lines ending in CRLF open, continue and close", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "```js\r\nconst a = 1\r\n",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "const b = 2\r\n```\r\n\r\nAfter.",
    },
  ];

  const prefixes = markdownFencePrefixes(items);
  expect(prefixes.get("a1")).toBe("```js\n");
});

test("a CRLF closing line ends the continuation", () => {
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "```js\nconst a = 1\n```\r\n",
    },
    { id: "a1", type: "assistant_message", content: "plain" },
  ];

  expect(markdownFencePrefixes(items).has("a1")).toBe(false);
});

test("a compaction resets an open fence", () => {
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

  expect(markdownFencePrefixes(items).has("a1")).toBe(false);
});

test("late reasoning that continues a fence in an answer is read after it", () => {
  // Production display order: the hoisted reasoning row stands above the
  // bubble it continues, while its text follows that bubble's text.
  const items: TranscriptItem[] = [
    {
      id: "r1",
      type: "thinking",
      status: "completed",
      content: "const second = 2\n```\n\nDone.",
      afterAssistantId: "a1",
    },
    {
      id: "a1",
      type: "assistant_message",
      content: "```ts\nconst first = 1",
    },
  ];

  const prefixes = markdownFencePrefixes(items);
  expect(prefixes.has("a1")).toBe(false);
  expect(prefixes.get("r1")).toBe("```ts\n");
});
