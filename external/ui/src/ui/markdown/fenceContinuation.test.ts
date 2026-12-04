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
