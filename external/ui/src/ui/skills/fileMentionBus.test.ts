import { expect, test } from "vitest";
import {
  MAX_PENDING_MENTIONS,
  emitFileMentions,
  subscribeFileMentions,
} from "./fileMentionBus";

/** Drains anything a previous test left queued so each test starts from an empty bus. */
function drainPending(): void {
  subscribeFileMentions(() => {})();
}

test("delivers emitted paths to subscribers and unsubscribes", () => {
  drainPending();
  const seen: (readonly string[])[] = [];
  const off = subscribeFileMentions((paths) => seen.push(paths));
  emitFileMentions(["src/foo.ts", "src/"]);
  expect(seen).toEqual([["src/foo.ts", "src/"]]);
  off();
  emitFileMentions(["src/bar.ts"]);
  expect(seen).toEqual([["src/foo.ts", "src/"]]);
  drainPending();
});

test("a throwing listener does not block others", () => {
  drainPending();
  const seen: string[] = [];
  const offA = subscribeFileMentions(() => {
    throw new Error("boom");
  });
  const offB = subscribeFileMentions((paths) => seen.push(...paths));
  emitFileMentions(["x.ts"]);
  expect(seen).toEqual(["x.ts"]);
  offA();
  offB();
  drainPending();
});

test("a path emitted before anyone listens reaches the first subscriber", () => {
  drainPending();
  emitFileMentions(["src/early.ts"]);
  const seen: string[] = [];
  const off = subscribeFileMentions((paths) => seen.push(...paths));
  expect(seen).toEqual(["src/early.ts"]);
  off();
  drainPending();
});

test("the queue is drained once, not replayed to later subscribers", () => {
  drainPending();
  emitFileMentions(["a.ts"]);
  emitFileMentions(["b.ts"]);
  const first: (readonly string[])[] = [];
  const offFirst = subscribeFileMentions((paths) => first.push(paths));
  expect(first).toEqual([["a.ts", "b.ts"]]);
  const second: string[] = [];
  const offSecond = subscribeFileMentions((paths) => second.push(...paths));
  expect(second).toEqual([]);
  offFirst();
  offSecond();
  drainPending();
});

test("the queue is capped and keeps the most recent paths", () => {
  drainPending();
  for (let i = 0; i < MAX_PENDING_MENTIONS + 5; i++) {
    emitFileMentions([`f${i}.ts`]);
  }
  const seen: string[] = [];
  const off = subscribeFileMentions((paths) => seen.push(...paths));
  expect(seen).toHaveLength(MAX_PENDING_MENTIONS);
  expect(seen[0]).toBe("f5.ts");
  expect(seen[seen.length - 1]).toBe(`f${MAX_PENDING_MENTIONS + 4}.ts`);
  off();
  drainPending();
});
