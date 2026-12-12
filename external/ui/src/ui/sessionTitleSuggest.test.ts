import { expect, test, vi } from "vitest";
import {
  scheduleSessionTitleRefresh,
  startSuggestSessionTitle,
} from "./sessionTitleSuggest";

test("refreshes the session at each delay once the id is known", async () => {
  const scheduled: Array<{ ms: number; run: () => void }> = [];
  const refreshed: string[] = [];

  scheduleSessionTitleRefresh({
    sessionIdPromise: Promise.resolve("sess_x"),
    refresh: (sid) => refreshed.push(sid),
    delaysMs: [10, 20, 30],
    schedule: (fn, ms) => scheduled.push({ ms, run: fn }),
  });

  // Wait for the async id resolution to schedule the refreshes.
  await Promise.resolve();
  await Promise.resolve();

  expect(scheduled.map((s) => s.ms)).toEqual([10, 20, 30]);

  // Fire the scheduled callbacks: each refreshes the resolved session id.
  scheduled.forEach((s) => s.run());
  expect(refreshed).toEqual(["sess_x", "sess_x", "sess_x"]);
});

test("does nothing when the session id resolves empty", async () => {
  const scheduled: number[] = [];
  const refreshed: string[] = [];

  scheduleSessionTitleRefresh({
    sessionIdPromise: Promise.resolve("   "),
    refresh: (sid) => refreshed.push(sid),
    delaysMs: [10],
    schedule: (fn, ms) => {
      scheduled.push(ms);
      fn();
    },
  });

  await Promise.resolve();
  await Promise.resolve();

  expect(scheduled).toEqual([]);
  expect(refreshed).toEqual([]);
});

test("does nothing when the session id promise rejects", async () => {
  const scheduled: number[] = [];

  scheduleSessionTitleRefresh({
    sessionIdPromise: Promise.reject(new Error("no id")),
    refresh: () => scheduled.push(-1),
    delaysMs: [10],
    schedule: (_fn, ms) => scheduled.push(ms),
  });

  await Promise.resolve();
  await Promise.resolve();

  expect(scheduled).toEqual([]);
});

// Issue #435: a first message that invokes a slash command is named by what
// the command does, and the command is the one of the chat's own workspace.
// The new chat's session may not exist on the server yet, so the folder rides
// as the cwd query next to the session header.
test("describe names the workspace of the new chat", async () => {
  const calls: Array<{ url: string; headers: Record<string, string> }> = [];
  const fetchImpl = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input.toString();
      calls.push({
        url,
        headers: (init?.headers ?? {}) as Record<string, string>,
      });
      return new Response(JSON.stringify({ short: "" }), { status: 200 });
    },
  );

  startSuggestSessionTitle({
    userText: "/rpa-init",
    sessionIdPromise: Promise.resolve("sess_x"),
    scope: {
      headers: { "X-FoxxyCode-Session-ID": "sess_x" },
      cwd: "/work/папка",
    },
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });

  await vi.waitFor(() => {
    expect(calls.length).toBe(1);
  });
  const [call] = calls;
  expect(call?.url).toBe(
    `/foxxycode/describe?cwd=${encodeURIComponent("/work/папка")}`,
  );
  expect(call?.headers["X-FoxxyCode-Session-ID"]).toBe("sess_x");
  expect(call?.headers["Content-Type"]).toBe("application/json");
});

// A text that names nothing (settings commands alone) comes back with an
// empty short: the chat keeps its name and nothing is patched.
test("an empty short patches nothing", async () => {
  const urls: string[] = [];
  const fetchImpl = vi.fn(async (input: RequestInfo | URL) => {
    const url = typeof input === "string" ? input : input.toString();
    urls.push(url);
    return new Response(JSON.stringify({ short: "", tags: [] }), {
      status: 200,
    });
  });
  const onShortReady = vi.fn();

  startSuggestSessionTitle({
    userText: "/plan",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    onShortReady,
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });

  await vi.waitFor(() => {
    expect(urls.length).toBe(1);
  });
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(urls).toEqual(["/foxxycode/describe"]);
  expect(onShortReady).not.toHaveBeenCalled();
});

// While describe is in flight the chat header and its History row show a
// placeholder instead of a name (issue #435). The placeholder needs one signal
// that the naming is over, whatever its outcome.
test("describe settling is reported after the short is ready", async () => {
  const order: string[] = [];
  const fetchImpl = vi.fn(async (input: RequestInfo | URL) => {
    const url = typeof input === "string" ? input : input.toString();
    if (url.includes("/foxxycode/describe")) {
      return new Response(JSON.stringify({ short: "Named" }), { status: 200 });
    }
    return new Response("{}", { status: 200 });
  });
  startSuggestSessionTitle({
    userText: "/rpa-init",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    onShortReady: () => order.push("short"),
    onDescribeSettled: () => order.push("settled"),
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => {
    expect(order).toEqual(["short", "settled"]);
  });
});

test.each([
  [
    "an empty short",
    () => new Response(JSON.stringify({ short: "" }), { status: 200 }),
  ],
  ["a refusal", () => new Response("{}", { status: 503 })],
  [
    "a network failure",
    () => {
      throw new TypeError("network");
    },
  ],
])("describe settling is reported after %s", async (_name, answer) => {
  const settled = vi.fn();
  const onShortReady = vi.fn();
  const fetchImpl = vi.fn(async () => answer());
  startSuggestSessionTitle({
    userText: "/plan",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    onShortReady,
    onDescribeSettled: settled,
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => {
    expect(settled).toHaveBeenCalledTimes(1);
  });
  expect(onShortReady).not.toHaveBeenCalled();
});

// A model slow to answer must not leave the placeholder shimmering for the
// life of the page: it gives way after a bound, and a name that arrives
// later still names the chat.
test("the placeholder gives way after its bound and a late name still lands", async () => {
  const order: string[] = [];
  let answer!: (res: Response) => void;
  const fetchImpl = vi.fn(async (input: RequestInfo | URL) => {
    const url = typeof input === "string" ? input : input.toString();
    if (url.includes("/foxxycode/describe")) {
      return new Promise<Response>((resolve) => {
        answer = resolve;
      });
    }
    order.push("patch");
    return new Response("{}", { status: 200 });
  });
  startSuggestSessionTitle({
    userText: "/rpa-init",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    placeholderTimeoutMs: 20,
    onShortReady: () => order.push("short"),
    onDescribeSettled: () => order.push("settled"),
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => {
    expect(order).toEqual(["settled"]);
  });
  answer(new Response(JSON.stringify({ short: "Late name" }), { status: 200 }));
  await vi.waitFor(() => {
    expect(order).toEqual(["settled", "short", "patch"]);
  });
});

// A first send of attachments alone has no text to name the chat by: nothing
// is asked, and the placeholder that was put up for it gives way at once.
test("a send without text settles the naming at once", async () => {
  const settled = vi.fn();
  const fetchImpl = vi.fn();
  startSuggestSessionTitle({
    userText: "   ",
    sessionIdPromise: Promise.resolve("sess_x"),
    onDescribeSettled: settled,
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => {
    expect(settled).toHaveBeenCalledTimes(1);
  });
  expect(fetchImpl).not.toHaveBeenCalled();
});

// The first send was not admitted, so the chat will never exist: a name that
// comes afterwards is neither shown nor sent, the describe request is
// aborted, and the placeholder goes at once.
test("a cancelled naming reports and patches nothing", async () => {
  let answerDescribe!: () => void;
  let describeSignal: AbortSignal | undefined;
  const patches: string[] = [];
  const fetchImpl = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/foxxycode/describe")) {
        describeSignal = init?.signal ?? undefined;
        await new Promise<void>((resolve) => {
          answerDescribe = resolve;
        });
        return new Response(JSON.stringify({ short: "Too late" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      patches.push(url);
      return new Response("not found", { status: 404 });
    },
  );
  const onShortReady = vi.fn();
  const onApplied = vi.fn();
  const onDescribeSettled = vi.fn();

  const naming = startSuggestSessionTitle({
    userText: "/rpa-init",
    sessionIdPromise: Promise.resolve("sess_gone"),
    getPreviewSessionId: () => "sess_gone",
    fetchImpl: fetchImpl as unknown as typeof fetch,
    onShortReady,
    onApplied,
    onDescribeSettled,
  });
  await vi.waitFor(() => expect(describeSignal).toBeDefined());

  naming.cancel();
  expect(describeSignal?.aborted).toBe(true);
  expect(onDescribeSettled).toHaveBeenCalledTimes(1);

  answerDescribe();
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(onShortReady).not.toHaveBeenCalled();
  expect(onApplied).not.toHaveBeenCalled();
  expect(patches).toEqual([]);
  expect(onDescribeSettled).toHaveBeenCalledTimes(1);
});

test("the title the server kept wins over the late suggestion", async () => {
  const applied = vi.fn();
  const fetchImpl = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes("/foxxycode/describe")) {
      return new Response(JSON.stringify({ short: "Automatic" }), { status: 200 });
    }
    return new Response(JSON.stringify({ title: "Pinned by operator" }), {
      status: 200,
    });
  });
  startSuggestSessionTitle({
    userText: "name this chat",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    onApplied: applied,
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => {
    expect(applied).toHaveBeenCalledWith("sess_x", "Pinned by operator");
  });
});

test("cancellation while reading a patch response blocks onApplied", async () => {
  let releaseBody!: (value: { title: string }) => void;
  const patch = new Response(null, { status: 200 });
  patch.json = () => new Promise((resolve) => {
    releaseBody = resolve;
  });
  const applied = vi.fn();
  const fetchImpl = vi.fn(async (input: RequestInfo | URL) => {
    if (String(input).includes("/foxxycode/describe")) {
      return new Response(JSON.stringify({ short: "Automatic" }), { status: 200 });
    }
    return patch;
  });
  const naming = startSuggestSessionTitle({
    userText: "name this chat",
    sessionIdPromise: Promise.resolve("sess_x"),
    getPreviewSessionId: () => "sess_x",
    onApplied: applied,
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  await vi.waitFor(() => expect(fetchImpl).toHaveBeenCalledTimes(2));
  naming.cancel();
  releaseBody({ title: "Too late" });
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(applied).not.toHaveBeenCalled();
});
