import React from "react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { App } from "./App";
import {
  FakeLocks,
  fakeChannels,
  fakeWorkers,
} from "./chat/sharedServerEvents.fakes";
import { ConfirmProvider } from "./components/useConfirm";
import { initLocale } from "./i18n/i18n";

const A = "sess_a";
const B = "sess_b";
const HDR = "X-FoxxyCode-Session-ID";
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

class ControlledStream {
  controller!: ReadableStreamDefaultController<Uint8Array>;
  closed = false;
  onClose?: () => void;
  response: Response;
  constructor(
    readonly signal?: AbortSignal | null,
    abortReads = true,
  ) {
    this.response = new Response(
      new ReadableStream<Uint8Array>({
        start: (controller) => {
          this.controller = controller;
        },
        cancel: () => {
          this.closed = true;
          this.onClose?.();
        },
      }),
      { headers: { "Content-Type": "text/event-stream" } },
    );
    if (abortReads)
      signal?.addEventListener("abort", () =>
        this.fail(new DOMException("Aborted", "AbortError")),
      );
  }
  frame(event: string, data: unknown) {
    if (!this.closed)
      this.controller.enqueue(
        new TextEncoder().encode(
          `${event ? `event: ${event}\n` : ""}data: ${JSON.stringify(data)}\n\n`,
        ),
      );
  }
  text(content: string) {
    this.frame("", { choices: [{ delta: { content } }] });
  }
  raw(bytes: string) {
    if (!this.closed) this.controller.enqueue(new TextEncoder().encode(bytes));
  }
  end() {
    if (this.closed) return;
    this.closed = true;
    this.controller.close();
    this.onClose?.();
  }
  fail(error = new TypeError("Connection lost")) {
    if (this.closed) return;
    this.closed = true;
    this.controller.error(error);
    this.onClose?.();
  }
}

type QueuedRow = {
  id: string;
  text: string;
  imageParts?: { name?: string; mimeType?: string; sizeBytes?: number }[];
};
type Queue = { messages: QueuedRow[]; version: number };
type Request = { path: string; method: string; init: RequestInit };
class Backend {
  activity = new Map([
    [A, false],
    [B, false],
  ]);
  history = [A, B];
  created = new Map<string, string>();
  queues = new Map<string, Queue>();
  // The images a queued row carries, by id: the server keeps them and hands
  // them back only to the DELETE that takes the row back.
  queuedFiles = new Map<string, { name: string; data_url: string }[]>();
  messages = new Map<string, { role: string; content: string }[]>([
    [
      A,
      [
        { role: "user", content: "Earlier A prompt" },
        { role: "assistant", content: "Earlier A answer" },
      ],
    ],
    [
      B,
      [
        { role: "user", content: "Earlier B prompt" },
        { role: "assistant", content: "Earlier B answer" },
      ],
    ],
  ]);
  requests: Request[] = [];
  events: ControlledStream[] = [];
  posts: { sid: string; stream: ControlledStream }[] = [];
  relays: { sid: string; stream: ControlledStream }[] = [];
  messagesRev = new Map<string, number>();
  /** The model every session's transcript read names as its own. */
  sessionModel = "";
  abortPostReads = true;
  /** Model the composer relay as the server runs it: every frame of the turn's
   *  POST stream is recorded and numbered, and a subscriber is replayed the
   *  frames after its Last-Event-ID (all of them without one), each with its
   *  `id:`, before the live ones. Off by default: most tests feed the relay
   *  by hand. */
  replayTurn = false;
  turnFrames = new Map<string, string[]>();
  override?: (request: Request) => Response | Promise<Response> | undefined;
  /** Connections the browser keeps open to this host, shared by every tab of
   *  the profile: six over HTTP/1.1. A stream holds one until it closes or is
   *  aborted, a request beyond the limit waits for one to free up. Unlimited
   *  unless a test models the other tabs taking the rest. */
  connectionLimit = Infinity;
  connections = 0;
  private waiting: (() => void)[] = [];
  private streaming = new WeakSet<Response>();
  private connect(signal?: AbortSignal | null): Promise<void> | undefined {
    if (this.connections < this.connectionLimit) {
      this.connections++;
      return undefined;
    }
    return new Promise((resolve, reject) => {
      const grant = () => {
        signal?.removeEventListener("abort", drop);
        this.connections++;
        resolve();
      };
      const drop = () => {
        this.waiting = this.waiting.filter((w) => w !== grant);
        reject(new DOMException("Aborted", "AbortError"));
      };
      this.waiting.push(grant);
      signal?.addEventListener("abort", drop, { once: true });
    });
  }
  private disconnect() {
    this.connections--;
    if (this.connections < this.connectionLimit) this.waiting.shift()?.();
  }
  private hold(stream: ControlledStream, signal?: AbortSignal | null) {
    let open = true;
    const close = () => {
      if (!open) return;
      open = false;
      this.disconnect();
    };
    stream.onClose = close;
    signal?.addEventListener("abort", close, { once: true });
    this.streaming.add(stream.response);
    return stream;
  }
  fetch = vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const request = { path: String(input), method: init.method ?? "GET", init };
    const connecting = this.connect(init.signal);
    if (connecting) await connecting;
    this.requests.push(request);
    let response: Response | Promise<Response>;
    try {
      response = this.respond(request);
    } catch (err) {
      this.disconnect();
      throw err;
    }
    if (response instanceof Response) {
      if (!this.streaming.has(response)) this.disconnect();
      return response;
    }
    return response.finally(() => this.disconnect());
  });
  private respond(request: Request): Response | Promise<Response> {
    const { path, init } = request;
    const overridden = this.override?.(request);
    if (overridden) return overridden;
    if (path === "/foxxycode/events") {
      const stream = this.hold(new ControlledStream(init.signal), init.signal);
      this.events.push(stream);
      return stream.response;
    }
    if (path === "/v1/responses") {
      const sid = new Headers(init.headers).get(HDR)!;
      this.activity.set(sid, true);
      const body = JSON.parse(String(init.body));
      this.messages.get(sid)?.push({ role: "user", content: body.input });
      const stream = this.hold(
        new ControlledStream(init.signal, this.abortPostReads),
        init.signal,
      );
      this.posts.push({ sid, stream });
      this.turnFrames.set(sid, []);
      return stream.response;
    }
    if (path.startsWith("/foxxycode/sessions?"))
      return json({
        sessions: this.history.map((id) => ({
          id,
          title: `Chat ${id}`,
          turnActive: this.activity.get(id),
        })),
      });
    const match = path.match(/^\/foxxycode\/sessions\/([^/]+)(.*)$/);
    if (match) {
      const sid = decodeURIComponent(match[1]!);
      const suffix = match[2]!.split("?")[0];
      if (!suffix) return json({});
      if (suffix === "/activity")
        return json({
          sessionId: sid,
          turnActive: this.activity.get(sid) ?? false,
        });
      if (suffix === "/messages")
        return json({
          sessionCreatedAt: this.created.get(sid),
          messages: this.messages.get(sid) ?? [],
          ...(this.messagesRev.has(sid)
            ? { messagesRev: this.messagesRev.get(sid) }
            : {}),
          ...(this.sessionModel ? { model: this.sessionModel } : {}),
        });
      if (suffix === "/tool-calls") return json({ toolCalls: [] });
      if (suffix === "/rewind")
        return json({
          object: "foxxycode.session_rewound",
          sessionId: sid,
          messagesRev: 1,
        });
      if (suffix === "/stats") return json({ stats: {} });
      if (suffix === "/background-tasks") return json({ data: [], running: 0 });
      if (suffix === "/composer-stream") {
        const stream = this.hold(
          new ControlledStream(init.signal),
          init.signal,
        );
        this.relays.push({ sid, stream });
        if (this.replayTurn) {
          const after = Number(
            new Headers(init.headers).get("Last-Event-ID") ?? "0",
          );
          const frames = this.turnFrames.get(sid) ?? [];
          frames.forEach((frame, i) => {
            if (i + 1 > after) stream.raw(`id: ${i + 1}\n${frame}`);
          });
        }
        return stream.response;
      }
      if (suffix === "/cancel") return json({});
      if (suffix === "/permission") return json({});
      if (suffix?.startsWith("/queue/") && request.method === "DELETE") {
        const queue = this.queues.get(sid) ?? { messages: [], version: 1 };
        const id = decodeURIComponent(suffix.slice("/queue/".length));
        if (!queue.messages.some((m) => m.id === id))
          return json({ error: { code: "not_found" } }, 404);
        const taken = queue.messages.find((m) => m.id === id)!;
        const next = {
          messages: queue.messages.filter((m) => m.id !== id),
          version: queue.version + 1,
        };
        this.queues.set(sid, next);
        return json({
          ...next,
          message: { ...taken, inline_files: this.queuedFiles.get(id) ?? [] },
        });
      }
      if (suffix === "/queue") {
        const queue = this.queues.get(sid) ?? { messages: [], version: 1 };
        if (request.method === "POST") {
          const next = {
            messages: [
              ...queue.messages,
              {
                id: `q_${queue.version}`,
                text: JSON.parse(String(init.body)).text,
              },
            ],
            version: queue.version + 1,
          };
          this.queues.set(sid, next);
          return json(next, 201);
        }
        return json(queue);
      }
    }
    if (path === "/v1/models")
      return json({ data: [{ id: "test-model", owned_by: "test" }] });
    if (path === "/foxxycode/config")
      return json({ agent: { queue_mode: "steer" } });
    if (path.startsWith("/foxxycode/slash-commands"))
      return json({ items: [] });
    if (path === "/foxxycode/workspace/context")
      return json({ cwd: "/workspace", is_git_repo: false });
    return json({}, 404);
  }
  // Reads are counted by path: a transcript read carries its page in the
  // query string (?limit= on open, ?from= on a reload).
  count(path: string, method = "GET") {
    return this.requests.filter(
      (r) => r.path.split("?")[0] === path && r.method === method,
    ).length;
  }
  turn(sid: string, active: boolean) {
    this.activity.set(sid, active);
    this.events
      .at(-1)!
      .frame(active ? "turn_started" : "turn_ended", { sessionId: sid });
  }
  /** One frame of the running turn, as the server sends it: on the POST
   *  stream that started the turn while the tab still reads it, recorded for
   *  the relay, and live to every attached relay subscriber with its id. */
  emit(sid: string, event: string, data: unknown) {
    const frame = `${event ? `event: ${event}\n` : ""}data: ${JSON.stringify(data)}\n\n`;
    const frames = this.turnFrames.get(sid) ?? [];
    frames.push(frame);
    this.turnFrames.set(sid, frames);
    const post = this.posts.filter((p) => p.sid === sid).at(-1);
    if (post && !post.stream.signal?.aborted) post.stream.raw(frame);
    for (const r of this.relays)
      if (r.sid === sid && !r.stream.signal?.aborted)
        r.stream.raw(`id: ${frames.length}\n${frame}`);
  }
  emitText(sid: string, content: string) {
    this.emit(sid, "", { choices: [{ delta: { content } }] });
  }
  queue(sid: string, queue: Queue) {
    this.queues.set(sid, queue);
    this.events.at(-1)!.frame("message_queue", { sessionId: sid, ...queue });
  }
}
let backend: Backend;
beforeEach(() => {
  initLocale("en");
  localStorage.clear();
  history.replaceState(null, "", `/#/s/${A}`);
  backend = new Backend();
  vi.stubGlobal("fetch", backend.fetch);
});
afterEach(async () => {
  await act(async () => {
    cleanup();
    for (const { stream } of [...backend.posts, ...backend.relays])
      stream.fail(new DOMException("Aborted", "AbortError"));
    for (const stream of backend.events)
      stream.fail(new DOMException("Aborted", "AbortError"));
  });
  vi.unstubAllGlobals();
  delete (navigator as { locks?: unknown }).locks;
});
async function mount() {
  render(
    <ConfirmProvider>
      <App />
    </ConfirmProvider>,
  );
  await screen.findByText("Earlier A prompt");
  await screen.findByRole("textbox", { name: "Message" });
}

test("rewinding the first message removes the old visible tail before resending", async () => {
  backend.override = ({ path }) => {
    if (path === `/foxxycode/sessions/${A}/rewind`) {
      backend.messages.set(A, []);
      return json({ sessionId: A, messagesRev: 2 });
    }
  };
  await mount();
  fireEvent.click(screen.getAllByRole("button", { name: "Edit message" })[0]!);
  await send("Corrected first prompt", "Send edit");
  await waitFor(() =>
    expect(screen.queryByText("Earlier A prompt")).not.toBeInTheDocument(),
  );
  expect(screen.getByText("Corrected first prompt")).toBeInTheDocument();
  expect(backend.posts[0]!.sid).toBe(A);
});
const composer = () => screen.getByRole("textbox", { name: "Message" });
const stop = () => screen.getByRole("button", { name: "Stop generation" });

test.each([true, false])(
  "Stop retires only acknowledged permission prompts (success=%s)",
  async (success) => {
    await mount();
    await send("Run a command");
    const stream = backend.posts[0]!.stream;
    await act(async () => {
      stream.frame("tool_call", {
        toolCallId: "call_stop",
        title: "run_command",
        status: "in_progress",
      });
      stream.frame("permission", {
        sessionId: A,
        toolCall: { toolCallId: "call_stop", title: "Run: run_command" },
        options: [{ optionId: "allow", name: "Allow", kind: "allow_once" }],
      });
    });
    await screen.findByTestId("permission-prompt-card");
    backend.override = (r) =>
      r.path.endsWith("/cancel") ? json({}, success ? 200 : 500) : undefined;
    fireEvent.click(stop());
    if (success) {
      await waitFor(() =>
        expect(
          screen.queryByTestId("permission-prompt-card"),
        ).not.toBeInTheDocument(),
      );
      expect(
        JSON.parse(localStorage.getItem(`foxxycode_pp_v1:${A}`)!)[0].resolved,
      ).toBeTruthy();
    } else {
      await screen.findAllByText(/stop.*try again/i);
      expect(screen.getByTestId("permission-prompt-card")).toBeInTheDocument();
    }
  },
);
async function send(text: string, buttonName: string = "Send") {
  fireEvent.change(composer(), { target: { value: text } });
  fireEvent.click(screen.getByRole("button", { name: buttonName }));
  await waitFor(() => expect(backend.posts.length).toBeGreaterThan(0));
}
async function navigate(sid: string) {
  await act(async () => {
    history.replaceState(null, "", `/#/s/${sid}`);
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await screen.findByText(sid === A ? "Earlier A prompt" : "Earlier B prompt");
}

test.each(["post", "relay", "first post"])(
  "a live question on the %s stream immediately offers clickable answers",
  async (transport) => {
    if (transport === "first post") {
      history.replaceState(null, "", "/#/");
      render(
        <ConfirmProvider>
          <App />
        </ConfirmProvider>,
      );
      await screen.findByRole("textbox", { name: "Message" });
    } else {
      if (transport === "relay") backend.activity.set(A, true);
      await mount();
    }
    if (transport === "relay")
      await waitFor(() => expect(backend.relays).toHaveLength(1));
    else await send("Ask what to inspect");
    const { sid, stream } = (
      transport === "relay" ? backend.relays : backend.posts
    )[0]!;
    const questions = [
      {
        question: "What should be checked in this project?",
        options: [{ label: "Active file" }, { label: "Whole project" }],
      },
    ];
    await act(async () => {
      stream.frame("tool_call", {
        toolCallId: "call_question",
        title: "question",
        status: "in_progress",
        content: [
          {
            type: "content",
            content: { type: "text", text: JSON.stringify({ questions }) },
          },
        ],
      });
      stream.frame("question", {
        sessionId: sid,
        requestId: "q_live",
        toolCallId: "call_question",
        questions,
      });
    });
    const choice = await screen.findByRole("radio", { name: /Whole project/ });
    fireEvent.click(choice);
    expect(choice).toBeChecked();
    backend.override = (r) =>
      r.path.endsWith("/question") ? json({}) : undefined;
    fireEvent.click(screen.getByTestId("question-submit"));
    await waitFor(() =>
      expect(backend.count(`/foxxycode/sessions/${sid}/question`, "POST")).toBe(
        1,
      ),
    );
    const submitted = backend.requests.find(
      (r) => r.path.endsWith("/question") && r.method === "POST",
    )!;
    expect(JSON.parse(String(submitted.init.body))).toEqual({
      requestId: "q_live",
      answers: [["Whole project"]],
    });
  },
);

test("a pending question missing from SSE is recovered from session activity", async () => {
  backend.activity.set(A, true);
  const pendingQuestion = {
    sessionId: A,
    requestId: "q_recovered",
    toolCallId: "call_question",
    questions: [
      {
        question: "What should be checked?",
        options: [{ label: "Whole project" }],
      },
    ],
  };
  backend.override = (r) =>
    r.path.endsWith("/activity")
      ? json({ sessionId: A, turnActive: true, pendingQuestion })
      : r.path.endsWith("/question")
        ? json({}, 200)
        : undefined;
  await mount();
  const choice = await screen.findByRole("radio", { name: /Whole project/ });
  fireEvent.click(choice);
  fireEvent.click(screen.getByTestId("question-submit"));
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/question`, "POST")).toBe(1),
  );
  const submitted = backend.requests.find(
    (r) => r.path.endsWith("/question") && r.method === "POST",
  )!;
  expect(JSON.parse(String(submitted.init.body))).toEqual({
    requestId: "q_recovered",
    answers: [["Whole project"]],
  });
});

test.each(["post", "relay"])(
  "a late provider window replaces the model-list fallback on the %s stream",
  async (transport) => {
    // Both sessions run on test-model: an open session shows its own model,
    // never the one a cookie remembers for a new chat.
    backend.sessionModel = "test-model";
    backend.override = (r) => {
      if (r.path === "/v1/models")
        return json({
          data: [
            { id: "test-model", owned_by: "test", max_context_tokens: 128000 },
            { id: "other-model", owned_by: "test", max_context_tokens: 512000 },
          ],
        });
      if (r.path.endsWith("/stats"))
        return json({
          stats: { contextBreakdown: { estimatedTotal: 120000 } },
        });
      return undefined;
    };
    if (transport === "relay") backend.activity.set(A, true);
    await mount();
    const expectWindow = async (size: number) => {
      await waitFor(() => {
        const ring = document.querySelector(".context-ring-fg")!;
        const offset = Number(ring.getAttribute("stroke-dashoffset"));
        expect(offset).toBeCloseTo(2 * Math.PI * 12 * (1 - 120000 / size), 1);
      });
    };
    await expectWindow(128000);
    if (transport === "post") await send("Continue A");
    else await waitFor(() => expect(backend.relays).toHaveLength(1));
    const stream = (transport === "post" ? backend.posts : backend.relays)[0]!
      .stream;
    // The listing missed the HTTP wait deadline. A later usage update carries
    // the provider's resolved window without another /v1/models request.
    await act(async () =>
      stream.frame("usage_update", { used: 120000, size: 262144 }),
    );
    await expectWindow(262144);
    const statsReads = backend.count(`/foxxycode/sessions/${A}/stats`);
    fireEvent.click(screen.getByTestId("composer-context-ring-host"));
    await waitFor(() =>
      expect(backend.count(`/foxxycode/sessions/${A}/stats`)).toBeGreaterThan(
        statsReads,
      ),
    );
    await expectWindow(262144);
    expect(backend.count("/v1/models")).toBe(1);

    await navigate(B);
    await expectWindow(128000);
    await act(async () =>
      stream.frame("usage_update", { used: 120000, size: 524288 }),
    );
    await expectWindow(128000);
    await navigate(A);
    await expectWindow(262144);
    await act(async () => {
      backend.turn(A, false);
      stream.end();
    });
    fireEvent.click(screen.getByRole("button", { name: "Model" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "other-model" }));
    await expectWindow(512000);
    document.cookie = "foxxycode_llm_model=; Path=/; Max-Age=0";
  },
);

test("an active session outside the History page gets Stop and queues text, not a new POST", async () => {
  backend.history = [B];
  backend.activity.set(A, true);
  await mount();
  await waitFor(() => expect(stop()).toBeEnabled());
  fireEvent.change(composer(), { target: { value: "Follow up A" } });
  fireEvent.click(screen.getByRole("button", { name: "Queue this message" }));
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/queue`, "POST")).toBe(1),
  );
  // The queue body is the message as it was written: its text, the mode it
  // was queued with, its files and the locale of the interface it came from.
  const queued = backend.requests.find(
    (r) => r.path === `/foxxycode/sessions/${A}/queue` && r.method === "POST",
  );
  expect(JSON.parse(String(queued!.init.body))).toEqual({
    text: "Follow up A",
    mode: "steer",
    inline_files: [],
    lang: "en",
  });
  expect(backend.posts).toHaveLength(0);
  expect(await screen.findByTestId("composer-queue")).toHaveTextContent(
    "Follow up A",
  );
});

test.each(["http", "eof", "network", "no-live-turn"])(
  "relay %s does not make an active server turn idle",
  async (failure) => {
    backend.activity.set(A, true);
    if (failure === "http")
      backend.override = (r) =>
        r.path.endsWith("/composer-stream") ? json({}, 503) : undefined;
    await mount();
    if (failure !== "http") {
      await waitFor(() => expect(backend.relays).toHaveLength(1));
      await act(async () => {
        const relay = backend.relays[0]!.stream;
        if (failure === "eof") relay.end();
        else if (failure === "network") relay.fail();
        else
          relay.frame("error", {
            error: { code: "no_active_turn", message: "No live turn" },
          });
      });
    }
    await waitFor(() =>
      expect(
        backend.count(`/foxxycode/sessions/${A}/messages`),
      ).toBeGreaterThan(1),
    );
    expect(stop()).toBeEnabled();
    fireEvent.change(composer(), { target: { value: "Still working" } });
    expect(
      screen.getByRole("button", { name: "Queue this message" }),
    ).toBeEnabled();
  },
);

test("late attach hydrates the queue and ready after reconnect reconciles a missed turn end", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, {
    messages: [{ id: "q_saved", text: "Already queued" }],
    version: 7,
  });
  await mount();
  expect(await screen.findByTestId("composer-queue")).toHaveTextContent(
    "Already queued",
  );
  await act(async () => {
    backend.events[0]!.end();
  });
  backend.activity.set(A, false);
  backend.queues.set(A, { messages: [], version: 8 });
  await waitFor(() => expect(backend.events).toHaveLength(2), {
    timeout: 2500,
  });
  await act(async () => {
    backend.events[1]!.frame("ready", { object: "foxxycode.events_ready" });
  });
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: "Stop generation" }),
    ).not.toBeInTheDocument(),
  );
  expect(screen.queryByTestId("composer-queue")).not.toBeInTheDocument();
});

test("a stale activity/queue snapshot cannot override newer server events", async () => {
  const activity = deferred<Response>();
  const queue = deferred<Response>();
  backend.override = (r) =>
    r.path.endsWith("/activity")
      ? activity.promise
      : r.path.endsWith("/queue")
        ? queue.promise
        : undefined;
  await mount();
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/activity`)).toBeGreaterThan(
      0,
    ),
  );
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/queue`)).toBeGreaterThan(0),
  );
  await act(async () => {
    backend.turn(A, true);
    backend.queue(A, {
      messages: [{ id: "q_new", text: "Newer queue" }],
      version: 9,
    });
  });
  await waitFor(() => expect(stop()).toBeEnabled());
  await act(async () => {
    activity.resolve(json({ sessionId: A, turnActive: false }));
    queue.resolve(
      json({ messages: [{ id: "q_old", text: "Stale queue" }], version: 8 }),
    );
  });
  expect(stop()).toBeEnabled();
  expect(screen.getByTestId("composer-queue")).toHaveTextContent("Newer queue");
  expect(screen.queryByText("Stale queue")).not.toBeInTheDocument();
});

test.each(["post", "relay"])(
  "Stop reaches the server while other tabs hold every other connection to the host, through this tab's %s",
  async (transport) => {
    if (transport === "relay") backend.activity.set(A, true);
    await mount();
    if (transport === "post") await send("Own A turn");
    else await waitFor(() => expect(backend.relays).toHaveLength(1));
    const stream = (transport === "post" ? backend.posts : backend.relays)[0]!
      .stream;
    await act(async () => {
      stream.text("Partial answer A");
    });
    await screen.findByText("Partial answer A");
    // Other tabs of this server hold the rest of the six connections a browser
    // keeps to a host; this tab holds its events stream and the turn stream.
    backend.connectionLimit = backend.connections;
    fireEvent.click(stop());
    await waitFor(() =>
      expect(backend.count(`/foxxycode/sessions/${A}/cancel`, "POST")).toBe(1),
    );
    expect(stream.signal!.aborted).toBe(true);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByText("Partial answer A")).toBeInTheDocument();
  },
);

test.each(["worker", "locks"] as const)(
  "tabs of one server share a single events stream through a %s and leave room for a prompt",
  async (transport) => {
    if (transport === "worker") {
      const workers = fakeWorkers(backend.fetch as unknown as typeof fetch);
      vi.stubGlobal(
        "SharedWorker",
        function (_url: URL, options: WorkerOptions) {
          return workers.factory(options.name!);
        },
      );
    } else {
      const channels = fakeChannels();
      vi.stubGlobal("BroadcastChannel", function (name: string) {
        return channels.create(name);
      });
      Object.defineProperty(navigator, "locks", {
        value: new FakeLocks(),
        configurable: true,
      });
    }
    const tabs = [0, 1, 2].map(
      () =>
        render(
          <ConfirmProvider>
            <App />
          </ConfirmProvider>,
        ).container,
    );
    await waitFor(() =>
      expect(screen.getAllByText("Earlier A prompt")).toHaveLength(3),
    );
    await waitFor(() => expect(backend.events.length).toBeGreaterThan(0));
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(backend.count("/foxxycode/events")).toBe(1);
    // Three tabs streaming on their own would hold all three connections.
    backend.connectionLimit = 3;
    const first = within(tabs[0]!);
    // Three apps in one document share the composer's id, so its label names
    // only one of them: reach the field through its tab.
    fireEvent.change(tabs[0]!.querySelector("textarea#composer")!, {
      target: { value: "From the first tab" },
    });
    fireEvent.click(first.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.posts).toHaveLength(1));
    // The one stream still tells every tab that the turn started.
    await act(async () => {
      backend.turn(A, true);
    });
    for (const tab of tabs)
      await waitFor(() =>
        expect(
          within(tab).getByRole("button", { name: "Stop generation" }),
        ).toBeInTheDocument(),
      );
  },
);

test("a failed cancel rejoins the running turn and offers a visible retryable Stop error", async () => {
  backend.override = (r) =>
    r.path.endsWith("/cancel")
      ? json({ error: { message: "Unavailable" } }, 503)
      : undefined;
  await mount();
  await send("Own A turn");
  await act(async () => {
    backend.posts[0]!.stream.text("Partial answer A");
  });
  fireEvent.click(stop());
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/cancel`, "POST")).toBe(1),
  );
  expect(backend.posts[0]!.stream.signal!.aborted).toBe(true);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    /stop.*try again/i,
  );
  // The turn Stop did not take is watched again through the relay.
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  expect(backend.relays[0]!.stream.signal!.aborted).toBe(false);
  expect(stop()).toBeEnabled();
  fireEvent.click(stop());
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/cancel`, "POST")).toBe(2),
  );
  expect(backend.relays[0]!.stream.signal!.aborted).toBe(true);
  expect(screen.getByText("Partial answer A")).toBeInTheDocument();
});

// The relay replays a turn from its first frame to a subscriber that names
// none. The tab that ran the turn on its own POST stream already shows those
// frames, so after a failed Stop it resumes after the last one it read: the
// answer goes on in the row it was being written into, once.
test("a failed Stop rejoins the turn after what the tab read, in the same row", async () => {
  backend.replayTurn = true;
  backend.override = (r) =>
    r.path.endsWith("/cancel")
      ? json({ error: { message: "Unavailable" } }, 500)
      : undefined;
  await mount();
  await send("Own A turn");
  await act(async () => {
    backend.emitText(A, "Partial answer A");
  });
  fireEvent.click(stop());
  expect(await screen.findByRole("alert")).toHaveTextContent(
    /stop.*try again/i,
  );
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await act(async () => {
    backend.emitText(A, " goes on");
  });
  await waitFor(() =>
    expect(screen.getByText("Partial answer A goes on")).toBeInTheDocument(),
  );
  expect(screen.queryAllByText(/Partial answer A/)).toHaveLength(1);
  // The row the answer was written into stays above the error.
  const answer = screen.getByText("Partial answer A goes on");
  const alert = screen.getByRole("alert");
  expect(
    answer.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("a failed Stop of a watched turn resumes the relay after the frame it showed", async () => {
  backend.replayTurn = true;
  backend.activity.set(A, true);
  backend.override = (r) =>
    r.path.endsWith("/cancel")
      ? json({ error: { message: "Unavailable" } }, 500)
      : undefined;
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await act(async () => {
    backend.emitText(A, "Watched answer");
  });
  await screen.findByText("Watched answer");
  fireEvent.click(stop());
  await act(async () => {});
  const stopAlert = await screen.findByRole("alert");
  expect(stopAlert).toBeVisible();
  expect(stopAlert).toHaveTextContent(/stop.*try again/i);
  await waitFor(() => expect(backend.relays).toHaveLength(2));
  const rejoin = backend.requests
    .filter((r) =>
      r.path.startsWith(`/foxxycode/sessions/${A}/composer-stream`),
    )
    .at(-1)!;
  expect(new Headers(rejoin.init.headers).get("Last-Event-ID")).toBe("1");
  await act(async () => {
    backend.emitText(A, " continues");
  });
  await screen.findByText("Watched answer continues");
  expect(screen.queryAllByText(/Watched answer/)).toHaveLength(1);
});

// The relay numbers every turn's frames from 1. A cursor kept from an earlier
// turn would ask the next turn's relay to skip its own opening frames.
test("a second turn watched through the relay shows its opening frames", async () => {
  backend.replayTurn = true;
  backend.activity.set(A, true);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await act(async () => {
    backend.emitText(A, "First");
    backend.emitText(A, " turn");
    backend.emitText(A, " answer");
  });
  await screen.findByText("First turn answer");
  backend.messages
    .get(A)!
    .push({ role: "assistant", content: "First turn answer" });
  await act(async () => {
    backend.relays[0]!.stream.raw("data: [DONE]\n\n");
    backend.relays[0]!.stream.end();
    backend.turn(A, false);
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Send" })).toBeInTheDocument(),
  );
  // Another surface starts the next turn; its opening is out before this tab
  // attaches.
  backend.turnFrames.set(A, []);
  backend.emitText(A, "Second opening");
  await act(async () => {
    backend.turn(A, true);
  });
  await waitFor(() => expect(backend.relays).toHaveLength(2));
  expect(await screen.findByText("Second opening")).toBeInTheDocument();
});

test("a failed Stop does not bring an answered permission prompt back", async () => {
  backend.replayTurn = true;
  backend.override = (r) =>
    r.path.endsWith("/cancel")
      ? json({ error: { message: "Unavailable" } }, 500)
      : undefined;
  await mount();
  await send("Own A turn");
  await act(async () => {
    backend.emit(A, "tool_call", {
      toolCallId: "call_1",
      title: "run_command: make test",
      kind: "execute",
      status: "pending",
    });
    backend.emit(A, "permission", {
      sessionId: A,
      toolCall: {
        toolCallId: "call_1",
        title: "run_command: make test",
        kind: "execute",
      },
      options: [
        { optionId: "allow", name: "Allow", kind: "allow_once" },
        { optionId: "reject", name: "Deny", kind: "reject_once" },
      ],
    });
  });
  fireEvent.click(await screen.findByRole("button", { name: /^Allow/ }));
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/permission`, "POST")).toBe(
      1,
    ),
  );
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: /^Allow/ })).toBeNull(),
  );
  await act(async () => {
    backend.emitText(A, "Tool output read");
  });
  fireEvent.click(stop());
  expect(await screen.findByRole("alert")).toHaveTextContent(
    /stop.*try again/i,
  );
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await act(async () => {
    backend.emitText(A, ", still going");
  });
  await waitFor(() =>
    expect(
      screen.getByText("Tool output read, still going"),
    ).toBeInTheDocument(),
  );
  expect(screen.queryByRole("button", { name: /^Allow/ })).toBeNull();
  expect(screen.queryByText("Waiting for your approval")).toBeNull();
  expect(screen.queryAllByText(/Tool output read/)).toHaveLength(1);
});

// A turn stopped while its permission prompt was open answered nothing: the
// server records the call as refused and waits for nobody. The card does not
// come back on the next read, and History does not mark the chat as waiting.
test("a turn stopped at its permission prompt leaves nothing waiting for the reader", async () => {
  await mount();
  await send("Own A turn");
  await act(async () => {
    backend.emit(A, "tool_call", {
      toolCallId: "call_1",
      title: "run_command: make test",
      kind: "execute",
      status: "pending",
    });
    backend.emit(A, "permission", {
      sessionId: A,
      toolCall: {
        toolCallId: "call_1",
        title: "run_command: make test",
        kind: "execute",
      },
      options: [
        { optionId: "allow", name: "Allow", kind: "allow_once" },
        { optionId: "reject", name: "Deny", kind: "reject_once" },
      ],
    });
  });
  await screen.findByRole("button", { name: /^Allow/ });
  fireEvent.click(stop());
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/cancel`, "POST")).toBe(1),
  );
  backend.messages.get(A)!.push(
    {
      role: "assistant",
      content: "",
      tool_calls: [
        {
          id: "call_1",
          type: "function",
          function: {
            name: "run_command",
            arguments: JSON.stringify({ command: "make test" }),
          },
        },
      ],
    } as never,
    {
      role: "tool",
      content: "permission denied by user",
      tool_call_id: "call_1",
    } as never,
  );
  await act(async () => {
    backend.turn(A, false);
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Send" })).toBeInTheDocument(),
  );
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/messages`)).toBeGreaterThan(
      2,
    ),
  );
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 300));
  });
  expect(screen.queryByRole("button", { name: /^Allow/ })).toBeNull();
  await act(async () => {
    history.replaceState(null, "", "/#/history");
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await screen.findByTestId(`session-idle-${B}`);
  expect(screen.queryByTestId(`session-permission-${A}`)).toBeNull();
});

test("Stop releases its own stream at once, targets its original session and preserves partial text", async () => {
  const cancel = deferred<Response>();
  backend.override = (r) =>
    r.path.endsWith("/cancel") ? cancel.promise : undefined;
  await mount();
  await send("Own A turn");
  await act(async () => {
    backend.posts[0]!.stream.text("Partial answer A");
  });
  fireEvent.click(stop());
  expect(backend.posts[0]!.stream.signal!.aborted).toBe(true);
  // No relay takes the released stream's place while the answer is pending.
  await new Promise((resolve) => setTimeout(resolve, 2300));
  expect(backend.relays).toHaveLength(0);
  await navigate(B);
  await send("Own B turn");
  await act(async () => {
    cancel.resolve(json({}));
  });
  expect(backend.posts[0]!.stream.signal!.aborted).toBe(true);
  expect(backend.posts[1]!.stream.signal!.aborted).toBe(false);
  const request = backend.requests.find((r) => r.path.endsWith("/cancel"))!;
  expect(request.path).toBe(`/foxxycode/sessions/${A}/cancel`);
  expect(new Headers(request.init.headers).get(HDR)).toBe(A);
  expect(screen.queryByText("Partial answer A")).not.toBeInTheDocument();
  await navigate(A);
  expect(await screen.findByText("Partial answer A")).toBeInTheDocument();
  expect(stop()).toBeEnabled(); // An acknowledgement is not a released turn.
});

test("a late Stop acknowledgement and old POST completion cannot reset a newer stream", async () => {
  const cancel = deferred<Response>();
  backend.abortPostReads = false;
  backend.override = (r) =>
    r.path.endsWith("/cancel") ? cancel.promise : undefined;
  await mount();
  await send("First turn");
  fireEvent.click(stop());
  await act(async () => {
    backend.turn(A, false);
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Send" })).toBeInTheDocument(),
  );
  await send("Second turn");
  await waitFor(() => expect(backend.posts).toHaveLength(2));
  await act(async () => {
    backend.posts[1]!.stream.text("New stream text");
  });
  await act(async () => {
    cancel.resolve(json({}));
    backend.posts[0]!.stream.fail(new DOMException("Aborted", "AbortError"));
  });
  expect(backend.posts[1]!.stream.signal!.aborted).toBe(false);
  expect(stop()).toBeEnabled();
  expect(screen.getByText("New stream text")).toBeInTheDocument();
  expect(backend.relays).toHaveLength(0); // An own POST must not also be watched.
});

test("a rejected queue request never restores its draft into another session", async () => {
  const queued = deferred<Response>();
  backend.activity.set(A, true);
  backend.override = (r) =>
    r.path.endsWith("/queue") && r.method === "POST"
      ? queued.promise
      : undefined;
  await mount();
  await waitFor(() => expect(stop()).toBeEnabled());
  fireEvent.change(composer(), { target: { value: "A follow-up" } });
  fireEvent.click(screen.getByRole("button", { name: "Queue this message" }));
  await navigate(B);
  fireEvent.change(composer(), { target: { value: "B draft" } });
  await act(async () => {
    queued.resolve(json({ error: { code: "queue_full" } }, 409));
  });
  expect(composer()).toHaveValue("B draft");
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  await navigate(A);
  expect(composer()).toHaveValue("A follow-up");
});

test("relay EOF preserves partial text when persistence still has only the previous answer", async () => {
  backend.activity.set(A, true);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await act(async () => {
    backend.relays[0]!.stream.text("Unpersisted relay answer");
  });
  expect(screen.getByText("Unpersisted relay answer")).toBeInTheDocument();
  await act(async () => {
    backend.relays[0]!.stream.end();
  });
  expect(screen.getByText("Unpersisted relay answer")).toBeInTheDocument();
  expect(stop()).toBeEnabled();
});

// A reloaded tab holds the transcript it just loaded, so it asks the relay only for what
// that transcript lacks; replaying the whole turn put the finished steps on screen twice.
test("attaching to a running turn asks the relay only for what the loaded transcript lacks", async () => {
  backend.activity.set(A, true);
  backend.messagesRev.set(A, 7);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  expect(
    backend.requests.some(
      (r) => r.path === `/foxxycode/sessions/${A}/composer-stream?since_rev=7`,
    ),
  ).toBe(true);
});

// The fork trims the running turn off the loaded transcript on the first relay
// byte, because a full replay sends that turn again from its start. A relay asked
// with since_rev sends only what the transcript lacks, so trimming there would drop
// the finished steps of the turn: they are never sent again, and they vanished from
// the screen until the turn ended and the transcript was reloaded.
test("attaching with since_rev keeps the steps the loaded transcript already shows", async () => {
  backend.activity.set(A, true);
  backend.messagesRev.set(A, 7);
  backend.messages.set(A, [
    { role: "user", content: "Earlier A prompt" },
    { role: "assistant", content: "Step one is persisted already" },
  ]);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  expect(screen.getByText("Step one is persisted already")).toBeInTheDocument();
  await act(async () => {
    backend.relays[0]!.stream.text("Step two arrives live");
  });
  // The continuation is appended to the answer the loaded transcript already
  // shows - one bubble, the shape a reload that merges the persisted messages
  // renders - instead of a second bubble beside its own first half.
  expect(
    screen.getByText("Step one is persisted alreadyStep two arrives live"),
  ).toBeInTheDocument();
});

test("a resumed answer keeps its unfinished diagram in the streaming state", async () => {
  backend.activity.set(A, true);
  backend.messagesRev.set(A, 7);
  backend.messages.set(A, [
    { role: "user", content: "Earlier A prompt" },
    { role: "assistant", content: "```svg\n<svg " },
  ]);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  await screen.findByTestId("md-figure-error");

  const { stream } = backend.relays[0]!;
  await act(async () => {
    stream.frame("", {
      choices: [{ delta: { reasoning_content: "Continuing the diagram" } }],
    });
    stream.text('viewBox="0 0 100 100"');
  });
  expect(stop()).toBeEnabled();
  expect(screen.getByTestId("md-figure-pending")).toBeInTheDocument();
  expect(screen.queryByTestId("md-figure-error")).toBeNull();

  await act(async () => {
    stream.text(
      ' xmlns="http://www.w3.org/2000/svg"><circle r="8"/></svg>\n```',
    );
  });
  expect(await screen.findByTestId("md-figure-img")).toBeInTheDocument();
  expect(screen.getAllByTestId("md-figure")).toHaveLength(1);
});

// Without a revision the relay replays the turn from its start, and the persisted
// half of it must go on the first byte, or it would render twice.
test("a full replay still trims the running turn it is about to send again", async () => {
  backend.activity.set(A, true);
  backend.messages.set(A, [
    { role: "user", content: "Earlier A prompt" },
    { role: "assistant", content: "Replayed step" },
  ]);
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  expect(
    backend.requests.some(
      (r) => r.path === `/foxxycode/sessions/${A}/composer-stream`,
    ),
  ).toBe(true);
  await act(async () => {
    backend.relays[0]!.stream.text("Replayed step");
  });
  expect(screen.getAllByText("Replayed step")).toHaveLength(1);
});

// A queued message is still the operator's until the agent reads it, and taking it
// back is how it gets edited: the text returns to the composer rather than vanishing.
test("taking a queued message back puts its text in the composer", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, {
    messages: [{ id: "q1", text: "Use the EU prices" }],
    version: 3,
  });
  await mount();
  await screen.findByText("Use the EU prices");
  fireEvent.click(screen.getByTestId("composer-queue-remove-q1"));
  await waitFor(() => expect(composer()).toHaveValue("Use the EU prices"));
  expect(screen.queryByTestId("composer-queue")).not.toBeInTheDocument();
});

// The images of a queued message never ride the list every client is sent; they
// come back in the answer that takes the message back, into the draft with the text.
test("taking a queued message back puts its image back in the composer", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, {
    messages: [
      {
        id: "q1",
        text: "Compare with this screenshot",
        imageParts: [{ name: "shot.png", mimeType: "image/png", sizeBytes: 5 }],
      },
    ],
    version: 3,
  });
  backend.queuedFiles.set("q1", [
    { name: "shot.png", data_url: "data:image/png;base64,aGVsbG8=" },
  ]);
  await mount();
  await screen.findByText("Compare with this screenshot");
  fireEvent.click(screen.getByTestId("composer-queue-remove-q1"));
  await waitFor(() =>
    expect(composer()).toHaveValue("Compare with this screenshot"),
  );
  await waitFor(() =>
    expect(
      screen
        .getAllByTestId("composer-attachment-chip")
        .map((c) => c.textContent),
    ).toEqual(expect.arrayContaining([expect.stringContaining("shot.png")])),
  );
});

test("a message the agent read before it was taken back does not return", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, {
    messages: [{ id: "q1", text: "Already read" }],
    version: 3,
  });
  await mount();
  await screen.findByText("Already read");
  backend.override = (r) =>
    r.method === "DELETE" && r.path.includes("/queue/")
      ? json({ error: { code: "not_found" } }, 404)
      : undefined;
  fireEvent.click(screen.getByTestId("composer-queue-remove-q1"));
  await waitFor(() =>
    expect(
      backend.requests.some(
        (r) => r.method === "DELETE" && r.path.includes("/queue/q1"),
      ),
    ).toBe(true),
  );
  await act(async () => {
    await new Promise((r) => setTimeout(r, 50));
  });
  expect(composer()).toHaveValue("");
});

test("reconciliation does not repeatedly abort a slow activity read", async () => {
  const activity = deferred<Response>();
  backend.override = (r) =>
    r.path.endsWith("/activity") ? activity.promise : undefined;
  await mount();
  const request = backend.requests.find((r) => r.path.endsWith("/activity"))!;
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 2100));
  });
  expect(request.init.signal!.aborted).toBe(false);
  await act(async () => {
    activity.resolve(json({ sessionId: A, turnActive: true }));
  });
  expect(stop()).toBeEnabled();
});

test("a slow queue read cannot block recovery from a missed turn end", async () => {
  const queue = deferred<Response>();
  backend.activity.set(A, true);
  backend.override = (r) =>
    r.path.endsWith("/queue") ? queue.promise : undefined;
  await mount();
  await waitFor(() => expect(stop()).toBeEnabled());
  backend.activity.set(A, false);
  await waitFor(
    () =>
      expect(
        screen.queryByRole("button", { name: "Stop generation" }),
      ).not.toBeInTheDocument(),
    { timeout: 3000 },
  );
  await act(async () => {
    queue.resolve(json({ messages: [], version: 2 }));
  });
});

test("a cancel network error rewatches the turn through a new relay and a retry can acknowledge it", async () => {
  backend.activity.set(A, true);
  backend.override = (r) => {
    if (r.path.endsWith("/cancel")) throw new TypeError("Offline");
    return undefined;
  };
  await mount();
  await waitFor(() => expect(backend.relays).toHaveLength(1));
  fireEvent.click(stop());
  expect(await screen.findByRole("alert")).toHaveTextContent(
    /stop.*try again/i,
  );
  expect(backend.relays[0]!.stream.signal!.aborted).toBe(true);
  await waitFor(() => expect(backend.relays).toHaveLength(2));
  expect(backend.relays[1]!.stream.signal!.aborted).toBe(false);
  delete backend.override;
  fireEvent.click(stop());
  await waitFor(() =>
    expect(backend.relays[1]!.stream.signal!.aborted).toBe(true),
  );
  expect(stop()).toBeEnabled();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});

test("an acknowledged Stop eventually becomes idle if the turn-ended event was missed", async () => {
  await mount();
  await send("Stop this turn");
  fireEvent.click(stop());
  await waitFor(() =>
    expect(backend.posts[0]!.stream.signal!.aborted).toBe(true),
  );
  expect(stop()).toBeEnabled();
  backend.activity.set(A, false); // No turn_ended frame reaches this browser.
  await waitFor(
    () =>
      expect(
        screen.queryByRole("button", { name: "Stop generation" }),
      ).not.toBeInTheDocument(),
    { timeout: 3000 },
  );
  expect(backend.relays).toHaveLength(0);
});

test("turn-start replay and ready cannot attach a watcher beside this page's own POST", async () => {
  await mount();
  await send("Own turn");
  await act(async () => {
    backend.turn(A, true);
    backend.events[0]!.frame("ready", { object: "foxxycode.events_ready" });
    backend.posts[0]!.stream.text("One live answer");
  });
  expect(backend.relays).toHaveLength(0);
  expect(screen.getAllByText("One live answer")).toHaveLength(1);
});

test("replayed turn-start events do not reset the queue version high-water mark", async () => {
  backend.activity.set(A, true);
  await mount();
  await act(async () => {
    backend.queue(A, {
      messages: [{ id: "q", text: "Read already" }],
      version: 10,
    });
  });
  expect(screen.getByTestId("composer-queue")).toHaveTextContent(
    "Read already",
  );
  await act(async () => {
    backend.queue(A, { messages: [], version: 11 });
    backend.turn(A, true);
    backend.events[0]!.frame("message_queue", {
      sessionId: A,
      messages: [{ id: "q", text: "Read already" }],
      version: 10,
    });
  });
  expect(screen.queryByTestId("composer-queue")).not.toBeInTheDocument();
});

test("unseen off-screen turn events do not fetch remote transcripts", async () => {
  await mount();
  await act(async () => {
    backend.turn(B, true);
    backend.turn(B, false);
  });
  expect(backend.count(`/foxxycode/sessions/${B}/messages`)).toBe(0);
  expect(backend.relays).toHaveLength(0);
});

test("a stale active snapshot cannot resurrect an ended turn", async () => {
  const activity = deferred<Response>();
  let reads = 0;
  backend.override = (r) => {
    if (r.path.endsWith("/activity") && reads++ === 0) return activity.promise;
    return undefined;
  };
  await mount();
  await act(async () => {
    backend.turn(A, true);
  });
  await waitFor(() => expect(stop()).toBeEnabled());
  await act(async () => {
    backend.turn(A, false);
    activity.resolve(json({ sessionId: A, turnActive: true }));
  });
  expect(
    screen.queryByRole("button", { name: "Stop generation" }),
  ).not.toBeInTheDocument();
});

test("a failed own stream stays queueable until server activity confirms release", async () => {
  await mount();
  await send("Own turn");
  await act(async () => {
    backend.posts[0]!.stream.fail();
  });
  expect(stop()).toBeEnabled();
  fireEvent.change(composer(), {
    target: { value: "Follow up after disconnect" },
  });
  expect(
    screen.getByRole("button", { name: "Queue this message" }),
  ).toBeEnabled();
});

test.each(["post", "relay"])(
  "a restarted queue recovers lower versions and fences the old %s stream",
  async (kind) => {
    backend.activity.set(A, kind === "relay");
    await mount();
    if (kind === "post") await send("Old own turn");
    else await waitFor(() => expect(backend.relays).toHaveLength(1));
    const oldStream = (kind === "post" ? backend.posts : backend.relays)[0]!
      .stream;
    await act(async () => {
      backend.queue(A, {
        messages: [{ id: "old", text: "Before restart" }],
        version: 100,
      });
      backend.events[0]!.end();
    });
    backend.queues.set(A, {
      messages: [{ id: "new", text: "After restart" }],
      version: 1,
    });
    await waitFor(() => expect(backend.events).toHaveLength(2), {
      timeout: 2500,
    });
    await act(async () => {
      backend.events[1]!.frame("ready", {});
    });
    expect(screen.getByTestId("composer-queue")).toHaveTextContent(
      "After restart",
    );
    await act(async () => {
      backend.queue(A, {
        messages: [{ id: "next", text: "New process update" }],
        version: 2,
      });
      oldStream.frame("message_queue", {
        messages: [{ id: "old", text: "Old stream update" }],
        version: 101,
      });
    });
    expect(screen.getByTestId("composer-queue")).toHaveTextContent(
      "New process update",
    );
    expect(screen.queryByText("Old stream update")).not.toBeInTheDocument();
  },
);

test("same-server ready and turn-start replay still reject older queue frames", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, { messages: [], version: 100 });
  await mount();
  await act(async () => {
    backend.turn(A, true);
    backend.events[0]!.frame("ready", {});
  });
  await act(async () => {
    backend.events[0]!.frame("message_queue", {
      sessionId: A,
      messages: [{ id: "old", text: "Already consumed" }],
      version: 99,
    });
  });
  expect(screen.queryByTestId("composer-queue")).not.toBeInTheDocument();
});

test.each(["POST", "DELETE", "GET"])(
  "a delayed old queue %s reply cannot overwrite restart recovery",
  async (method) => {
    backend.activity.set(A, true);
    backend.queues.set(A, {
      messages: [{ id: "old", text: "Old queued message" }],
      version: 100,
    });
    await mount();
    await screen.findByText("Old queued message");
    const reply = deferred<Response>();
    let held = false;
    backend.override = (r) => {
      if (!held && r.path.includes("/queue") && r.method === method) {
        held = true;
        return reply.promise;
      }
      return undefined;
    };
    if (method === "POST") {
      fireEvent.change(composer(), { target: { value: "Old follow-up" } });
      fireEvent.click(
        screen.getByRole("button", { name: "Queue this message" }),
      );
    } else if (method === "DELETE") {
      fireEvent.click(screen.getByTestId("composer-queue-remove-old"));
    } else {
      await act(async () => {
        backend.events[0]!.frame("ready", {});
      });
    }
    await waitFor(() => expect(held).toBe(true));
    backend.queues.set(A, {
      messages: [{ id: "new", text: "Recovered queue" }],
      version: 1,
    });
    await act(async () => {
      backend.events[0]!.frame("ready", {});
    });
    expect(screen.getByTestId("composer-queue")).toHaveTextContent(
      "Recovered queue",
    );
    await act(async () => {
      reply.resolve(
        json(
          {
            messages: [{ id: "old", text: "Delayed old reply" }],
            version: 101,
          },
          method === "POST" ? 201 : 200,
        ),
      );
    });
    expect(screen.getByTestId("composer-queue")).toHaveTextContent(
      "Recovered queue",
    );
    expect(screen.queryByText("Delayed old reply")).not.toBeInTheDocument();
  },
);

test("a lower snapshot crossed by a newer pushed queue waits for a fresh read", async () => {
  backend.activity.set(A, true);
  backend.queues.set(A, {
    messages: [{ id: "old", text: "Pre-restart queue" }],
    version: 100,
  });
  await mount();
  const reply = deferred<Response>();
  backend.override = (r) =>
    r.path.endsWith("/queue") ? reply.promise : undefined;
  await act(async () => {
    backend.events[0]!.frame("ready", {});
  });
  await act(async () => {
    backend.queue(A, {
      messages: [{ id: "new", text: "Latest restarted queue" }],
      version: 2,
    });
    reply.resolve(
      json({
        messages: [{ id: "stale", text: "Crossed snapshot" }],
        version: 1,
      }),
    );
  });
  expect(screen.queryByText("Crossed snapshot")).not.toBeInTheDocument();
  delete backend.override;
  await act(async () => {
    backend.events[0]!.frame("ready", {});
  });
  expect(screen.getByTestId("composer-queue")).toHaveTextContent(
    "Latest restarted queue",
  );
});

test.each([true, false])(
  "an immediate follow-up waits for the local prompt (accepted=%s)",
  async (accepted) => {
    await mount();
    const admission = deferred<Response>();
    backend.override = (r) => {
      if (r.path !== "/v1/responses") return undefined;
      backend.posts.push({
        sid: A,
        stream: new ControlledStream(r.init.signal),
      });
      return admission.promise;
    };
    await send("First message");
    await act(async () => {
      fireEvent.change(composer(), { target: { value: "Second message" } });
      fireEvent.click(
        screen.getByRole("button", { name: "Queue this message" }),
      );
    });
    const queued = () =>
      backend.count(`/foxxycode/sessions/${A}/queue`, "POST");
    expect(queued()).toBe(0);
    await act(async () => {
      backend.activity.set(A, accepted);
      admission.resolve(
        accepted
          ? backend.posts[0]!.stream.response
          : json({ error: { message: "Refused" } }, 409),
      );
    });
    if (accepted) {
      expect(await screen.findByTestId("composer-queue")).toHaveTextContent(
        "Second message",
      );
      expect(queued()).toBe(1);
    } else {
      expect(queued()).toBe(0);
      expect(composer()).toHaveValue("First message\n\nSecond message");
    }
    expect(backend.posts).toHaveLength(1);
  },
);

describe("follow-ups before admission", () => {
  afterEach(() => {
    document.cookie = "foxxycode_llm_model=; Path=/; Max-Age=0";
  });
  async function startPrompt() {
    document.cookie = "foxxycode_llm_model=test-model; Path=/";
    const admission = deferred<Response>();
    const submitted: string[] = [];
    backend.override = (r) => {
      if (r.path === "/v1/models")
        return json({
          data: [{ id: "test-model", owned_by: "test", multimodal: true }],
        });
      if (r.path.endsWith("/queue") && r.method === "POST")
        submitted.push(JSON.parse(r.init.body as string).text);
      if (r.path !== "/v1/responses") return undefined;
      backend.posts.push({
        sid: A,
        stream: new ControlledStream(r.init.signal),
      });
      return admission.promise;
    };
    await mount();
    await waitFor(() =>
      expect(screen.getByTestId("composer-attach-btn")).toBeInTheDocument(),
    );
    await send("First message");
    return { admission, submitted };
  }

  async function attachFollowUp(name = "two.png") {
    fireEvent.change(screen.getByTestId("composer-file-input"), {
      target: {
        files: [
          new File([new Uint8Array([137, 80, 78, 71])], name, {
            type: "image/png",
          }),
        ],
      },
    });
    await screen.findByText(name);
  }

  async function fullQueue() {
    document.cookie = "foxxycode_llm_model=test-model; Path=/";
    const queued = deferred<Response>();
    backend.activity.set(A, true);
    backend.created.set(A, "2026-01-01T00:00:00Z");
    backend.override = (r) => {
      if (r.path === "/v1/models")
        return json({
          data: [{ id: "test-model", owned_by: "test", multimodal: true }],
        });
      if (r.path.endsWith("/queue") && r.method === "POST")
        return queued.promise.then((res) => res.clone());
      return undefined;
    };
    await mount();
    await waitFor(() => expect(stop()).toBeEnabled());
    await screen.findByTestId("composer-attach-btn");
    return async () => {
      await act(async () => {
        queued.resolve(json({ error: { code: "queue_full" } }, 409));
      });
    };
  }

  function queueText(value: string) {
    fireEvent.change(composer(), { target: { value } });
    fireEvent.click(screen.getByRole("button", { name: "Queue this message" }));
  }

  test.each(["A3", "A2"])(
    "queue refusals keep A2 and %s ahead of a newer draft",
    async (second) => {
      const refuse = await fullQueue();
      await attachFollowUp();
      queueText("A2");
      await attachFollowUp("three.png");
      queueText(second);
      fireEvent.change(composer(), { target: { value: "A4" } });
      await refuse();
      await waitFor(() =>
        expect(composer()).toHaveValue(["A2", second, "A4"].join("\n\n")),
      );
      expect(
        screen.getAllByText(/^(two|three)\.png$/).map((el) => el.textContent),
      ).toEqual(["two.png", "three.png"]);
    },
  );

  test.each([true, false])(
    "a reused session ID discards old queue refusals (late=%s)",
    async (late) => {
      const refuse = await fullQueue();
      await attachFollowUp();
      queueText("private draft from original session");
      await waitFor(() =>
        expect(
          backend.count("/foxxycode/sessions/" + A + "/queue", "POST"),
        ).toBe(1),
      );
      await navigate(B);
      if (!late) await refuse();
      backend.activity.delete(A);
      backend.created.set(A, "2026-01-02T00:00:00Z");
      backend.messages.set(A, [
        { role: "user", content: "Completely new session" },
      ]);
      await act(async () => {
        history.replaceState(null, "", "/#/s/" + A);
        window.dispatchEvent(new HashChangeEvent("hashchange"));
      });
      await screen.findByText("Completely new session");
      if (late) await refuse();
      expect(composer()).toHaveValue("");
      expect(screen.queryByText("two.png")).not.toBeInTheDocument();
    },
  );

  test("a queue refusal waits for the original session before restoring files", async () => {
    const refuse = await fullQueue();
    await attachFollowUp();
    queueText("return this");
    await waitFor(() =>
      expect(backend.count("/foxxycode/sessions/" + A + "/queue", "POST")).toBe(
        1,
      ),
    );
    await navigate(B);
    await refuse();
    expect(composer()).toHaveValue("");
    expect(screen.queryByText("two.png")).not.toBeInTheDocument();
    await navigate(A);
    await screen.findByText("two.png");
    expect(composer()).toHaveValue("return this");
  });

  test("a confirmed deletion discards a late queue refusal", async () => {
    const refuse = await fullQueue();
    queueText("do not restore");
    await waitFor(() =>
      expect(backend.count("/foxxycode/sessions/" + A + "/queue", "POST")).toBe(
        1,
      ),
    );
    await navigate(B);
    await act(async () => {
      history.replaceState(null, "", "/#/history");
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    fireEvent.click(await screen.findByTestId("session-menu-" + A));
    fireEvent.click(await screen.findByTestId("session-menu-delete-" + A));
    fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
    await waitFor(() =>
      expect(backend.count("/foxxycode/sessions/" + A, "DELETE")).toBe(1),
    );
    await refuse();
    // Even an older server without distinctive creation stamps must respect
    // deletion confirmed in this tab.
    await navigate(A);
    expect(composer()).toHaveValue("");
  });

  test("pending follow-ups retain submission order while files load", async () => {
    const { admission, submitted } = await startPrompt();
    const releases: Array<() => void> = [];
    class Delayed extends globalThis.FileReader {
      override readAsDataURL(blob: Blob) {
        releases.push(() => super.readAsDataURL(blob));
      }
    }
    vi.stubGlobal("FileReader", Delayed);
    await attachFollowUp();
    for (const value of ["A2", "A3"]) {
      await act(async () => {
        fireEvent.change(composer(), { target: { value } });
        fireEvent.click(
          screen.getByRole("button", { name: "Queue this message" }),
        );
      });
    }
    expect(submitted).toEqual([]);
    await act(async () => {
      backend.activity.set(A, true);
      admission.resolve(backend.posts[0]!.stream.response);
    });
    await waitFor(() => expect(releases).toHaveLength(1));
    expect(submitted).toEqual([]);
    await act(async () => {
      for (const release of releases) release();
    });
    await waitFor(() => expect(submitted.length).toBe(2));
    expect(submitted).toEqual(["A2", "A3"]);
  });

  test.each([409, 413])(
    "a refused prompt and follow-up return to their own chat after navigation (%s)",
    async (status) => {
      const { admission, submitted } = await startPrompt();
      await attachFollowUp();
      await act(async () => {
        fireEvent.change(composer(), { target: { value: "Second message" } });
        fireEvent.click(
          screen.getByRole("button", { name: "Queue this message" }),
        );
      });
      expect(submitted).toEqual([]);
      await navigate(B);
      fireEvent.change(composer(), { target: { value: "B draft" } });
      expect(composer()).toHaveValue("B draft");
      await act(async () => {
        backend.activity.set(A, false);
        admission.resolve(
          json(
            {
              error: {
                code: status === 409 ? "session_busy" : "too_large",
                sessionId: A,
                message: "Refused",
              },
            },
            status,
          ),
        );
      });
      expect(composer()).toHaveValue("B draft");
      expect(screen.queryByText("two.png")).not.toBeInTheDocument();
      await navigate(A);
      expect(await screen.findByText("two.png")).toBeInTheDocument();
      expect(submitted).toEqual([]);
      expect(composer()).toHaveValue("First message\n\nSecond message");
    },
  );

  test("refusal restores pending messages before a newer draft", async () => {
    const { admission, submitted } = await startPrompt();
    for (const value of ["A2", "A3"]) {
      fireEvent.change(composer(), { target: { value } });
      fireEvent.click(
        screen.getByRole("button", { name: "Queue this message" }),
      );
    }
    fireEvent.change(composer(), { target: { value: "Still typing" } });
    await act(async () => {
      admission.resolve(json({ error: { message: "Refused" } }, 413));
    });
    expect(composer()).toHaveValue("First message\n\nA2\n\nA3\n\nStill typing");
    expect(submitted).toEqual([]);
  });
});

test("an old turn end cannot unlock a pending own POST, but its real end releases a wedged reader", async () => {
  await mount();
  const admitted = deferred<Response>();
  backend.override = (r) => {
    if (r.path !== "/v1/responses") return undefined;
    backend.posts.push({ sid: A, stream: new ControlledStream(r.init.signal) });
    return admitted.promise;
  };
  await send("Pending new turn");
  await act(async () => {
    // The preceding turn ended; the new request has not been admitted yet.
    backend.events[0]!.frame("turn_ended", { sessionId: A });
  });
  expect(stop()).toBeEnabled();
  fireEvent.change(composer(), {
    target: { value: "Follow-up while admitting" },
  });
  expect(
    screen.getByRole("button", { name: "Queue this message" }),
  ).toBeEnabled();
  fireEvent.change(composer(), { target: { value: "" } });
  await navigate(B);
  expect(
    screen.queryByRole("button", { name: "Stop generation" }),
  ).not.toBeInTheDocument();
  const reads = backend.count(`/foxxycode/sessions/${A}/activity`);
  await act(async () => {
    backend.activity.set(A, true);
    admitted.resolve(backend.posts[0]!.stream.response);
  });
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${A}/activity`)).toBeGreaterThan(
      reads,
    ),
  );
  expect(
    screen.queryByRole("button", { name: "Stop generation" }),
  ).not.toBeInTheDocument();
  await navigate(A);
  expect(stop()).toBeEnabled();
  await act(async () => {
    backend.turn(A, false);
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Send" })).toBeInTheDocument(),
  );
  expect(backend.posts[0]!.stream.closed).toBe(false);
});

test("an old turn end waits for authoritative activity before unlocking an admitted own POST", async () => {
  await mount();
  await send("New admitted turn");
  const activity = deferred<Response>();
  backend.override = (r) =>
    r.path.endsWith("/activity") ? activity.promise : undefined;
  await act(async () => {
    // Unlike a real end, this delayed event disagrees with current server activity.
    backend.events[0]!.frame("turn_ended", { sessionId: A });
  });
  expect(stop()).toBeEnabled();
  await act(async () => {
    activity.resolve(json({ sessionId: A, turnActive: true }));
  });
  expect(stop()).toBeEnabled();
  expect(backend.posts[0]!.stream.signal!.aborted).toBe(false);
});

test("a first send does not hydrate the queue before local POST admission", async () => {
  history.replaceState(null, "", "/");
  const admitted = deferred<Response>();
  backend.override = (r) => {
    if (r.path !== "/v1/responses") return undefined;
    const sid = new Headers(r.init.headers).get(HDR)!;
    backend.posts.push({ sid, stream: new ControlledStream(r.init.signal) });
    return admitted.promise;
  };
  render(
    <ConfirmProvider>
      <App />
    </ConfirmProvider>,
  );
  await screen.findByRole("textbox", { name: "Message" });
  await send("First prompt");
  const { sid, stream } = backend.posts[0]!;
  await act(async () => {
    backend.events[0]!.frame("ready", {});
  });
  expect(backend.count(`/foxxycode/sessions/${sid}/activity`)).toBe(0);
  expect(backend.count(`/foxxycode/sessions/${sid}/queue`)).toBe(0);
  await act(async () => {
    backend.activity.set(sid, true);
    admitted.resolve(stream.response);
  });
  await waitFor(() =>
    expect(backend.count(`/foxxycode/sessions/${sid}/queue`)).toBeGreaterThan(
      0,
    ),
  );
});

test("an observer keeps Stop when an unpaired end is followed by a failed activity read", async () => {
  backend.activity.set(A, true);
  await mount();
  await waitFor(() => expect(stop()).toBeEnabled());
  let failNext = true;
  backend.override = (r) => {
    if (r.path === `/foxxycode/sessions/${A}/activity` && failNext) {
      failNext = false;
      return json({}, 503);
    }
    return undefined;
  };
  const reads = backend.count(`/foxxycode/sessions/${A}/activity`);
  await act(async () => {
    backend.events[0]!.frame("turn_ended", { sessionId: A });
  });
  await waitFor(() => expect(failNext).toBe(false));
  expect(stop()).toBeEnabled();
  await waitFor(
    () =>
      expect(
        backend.count(`/foxxycode/sessions/${A}/activity`),
      ).toBeGreaterThan(reads + 1),
    { timeout: 3000 },
  );
  fireEvent.change(composer(), {
    target: { value: "Follow the current turn" },
  });
  expect(
    screen.getByRole("button", { name: "Queue this message" }),
  ).toBeEnabled();
});

test.each(["turn_started", "ready"])(
  "an observer rejoins after Stop and %s without seeing the idle edge",
  async (event) => {
    backend.activity.set(A, true);
    await mount();
    await waitFor(() => expect(backend.relays).toHaveLength(1));
    fireEvent.click(stop());
    await waitFor(() =>
      expect(backend.relays[0]!.stream.signal!.aborted).toBe(true),
    );
    await act(async () => {
      // A successor is already active when the missed-idle stream recovers.
      backend.events[0]!.frame(
        event,
        event === "ready" ? {} : { sessionId: A },
      );
    });
    await waitFor(() => expect(backend.relays.length).toBeGreaterThan(1), {
      timeout: 3000,
    });
    expect(backend.relays.at(-1)!.stream.signal!.aborted).toBe(false);
    expect(stop()).toBeEnabled();
  },
);

test.each(["turn_started", "ready"])(
  "a late Stop acknowledgement cannot fence an observer recovered by %s",
  async (event) => {
    const cancel = deferred<Response>();
    backend.activity.set(A, true);
    backend.override = (r) =>
      r.path.endsWith("/cancel") ? cancel.promise : undefined;
    await mount();
    await waitFor(() => expect(backend.relays).toHaveLength(1));
    fireEvent.click(stop());
    await act(async () => {
      backend.events[0]!.frame(
        event,
        event === "ready" ? {} : { sessionId: A },
      );
    });
    await act(async () => {
      cancel.resolve(json({}));
    });
    expect(backend.relays[0]!.stream.signal!.aborted).toBe(true);
    await waitFor(() => expect(backend.relays).toHaveLength(2), {
      timeout: 3000,
    });
    expect(backend.relays[1]!.stream.signal!.aborted).toBe(false);
    expect(stop()).toBeEnabled();
  },
);

test("a hung Stop times out, keeps the turn watched and becomes retryable", async () => {
  await mount();
  await send("Keep this turn readable");
  backend.override = (r) => {
    if (!r.path.endsWith("/cancel")) return undefined;
    return new Promise<Response>((_resolve, reject) => {
      r.init.signal?.addEventListener("abort", () =>
        reject(new DOMException("Timed out", "AbortError")),
      );
    });
  };
  vi.useFakeTimers();
  try {
    fireEvent.click(stop());
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5100);
    });
    expect(screen.getByRole("alert")).toHaveTextContent(/stop.*try again/i);
    expect(backend.posts[0]!.stream.signal!.aborted).toBe(true);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(100);
    });
    expect(backend.relays).toHaveLength(1);
    expect(backend.relays[0]!.stream.signal!.aborted).toBe(false);
    delete backend.override;
    await act(async () => {
      fireEvent.click(stop());
    });
    expect(backend.count(`/foxxycode/sessions/${A}/cancel`, "POST")).toBe(2);
    expect(backend.relays[0]!.stream.signal!.aborted).toBe(true);
  } finally {
    vi.useRealTimers();
  }
});

// A prompt with images the server never took must not vanish: the red notice
// said why, and then a reload of the transcript wiped the notice, the
// optimistic bubble, the text and the pictures together.
describe("a send the server never took keeps the prompt and its images", () => {
  const images = (type = "image/png") =>
    ["one.png", "two.png", "three.png"].map(
      (name) =>
        new File([new Uint8Array([137, 80, 78, 71])], name, {
          type,
        }),
    );
  async function composeWithImages(text: string, type = "image/png") {
    document.cookie = "foxxycode_llm_model=test-model; Path=/";
    const models = backend.override;
    backend.override = (r) =>
      r.path === "/v1/models"
        ? json({
            data: [
              { id: "test-model", owned_by: "test", multimodal: true },
              { id: "text-model", owned_by: "test" },
            ],
          })
        : models?.(r);
    await mount();
    await waitFor(() =>
      expect(screen.getByTestId("composer-attach-btn")).toBeInTheDocument(),
    );
    fireEvent.change(screen.getByTestId("composer-file-input"), {
      target: { files: images(type) },
    });
    fireEvent.change(composer(), { target: { value: text } });
    await waitFor(() =>
      expect(
        within(screen.getByLabelText("Attached files")).getByText("three.png"),
      ).toBeInTheDocument(),
    );
  }
  async function expectPromptBack(text: string) {
    await waitFor(() => expect(composer()).toHaveValue(text));
    const chips = within(screen.getByLabelText("Attached files"));
    for (const name of ["one.png", "two.png", "three.png"])
      expect(chips.getByText(name)).toBeInTheDocument();
  }
  afterEach(() => {
    document.cookie = "foxxycode_llm_model=; Path=/; Max-Age=0";
  });

  test("a refused image draft stays with its chat when starting a new one", async () => {
    backend.override = (r) =>
      r.path === "/v1/responses"
        ? json({ error: { message: "images refused" } }, 400)
        : undefined;
    const text = "/model text-model inspect";
    await composeWithImages(text);
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.count("/v1/responses", "POST")).toBe(1));
    await expectPromptBack(text);
    fireEvent.click(screen.getByRole("link", { name: "FoxxyCode agent home" }));
    await waitFor(() => expect(composer()).toHaveValue(""));
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    expect(document.cookie).toContain("foxxycode_llm_model=test-model");
    await navigate(A);
    await expectPromptBack(text);
  });

  test("switching chats isolates unsent files and restores them on return", async () => {
    await composeWithImages("private draft");
    await navigate(B);
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    fireEvent.change(composer(), { target: { value: "only text" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.count("/v1/responses", "POST")).toBe(1));
    const request = backend.requests.find((r) => r.path === "/v1/responses")!;
    expect(JSON.parse(String(request.init.body)).inline_files).toBeUndefined();
    await navigate(A);
    await expectPromptBack("private draft");
  });

  test("Back and Forward keep only the current files of a local draft", async () => {
    const localId = "draft_194";
    localStorage.setItem(
      "foxxycode_draft_sessions_v1",
      JSON.stringify([
        { localId, draftText: "local", updatedAt: new Date().toISOString() },
      ]),
    );
    const openLocal = async () => {
      await act(async () => {
        history.replaceState(null, "", "/#/draft/" + localId);
        window.dispatchEvent(new HashChangeEvent("hashchange"));
      });
      await waitFor(() => expect(composer()).toHaveValue("local"));
    };
    await composeWithImages("original");
    await openLocal();
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    fireEvent.change(screen.getByTestId("composer-file-input"), {
      target: { files: images().slice(0, 1) },
    });
    await screen.findByText("one.png");
    await navigate(B);
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    await openLocal();
    fireEvent.click(
      await screen.findByRole("button", { name: "Remove one.png" }),
    );
    await navigate(B);
    await openLocal();
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
  });

  test("leaving the start screen by history gives unsent files a draft", async () => {
    await composeWithImages("original");
    fireEvent.click(screen.getByRole("link", { name: "FoxxyCode agent home" }));
    await waitFor(() => expect(composer()).toHaveValue(""));
    fireEvent.change(screen.getByTestId("composer-file-input"), {
      target: { files: images() },
    });
    await screen.findByText("three.png");
    await navigate(B);
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    const drafts = JSON.parse(
      localStorage.getItem("foxxycode_draft_sessions_v1") ?? "[]",
    );
    expect(drafts).toHaveLength(1);
    await act(async () => {
      history.replaceState(null, "", "/#/draft/" + drafts[0].localId);
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    await expectPromptBack("");
  });

  test("a delayed first send cannot adopt another chat's files", async () => {
    const info = deferred<Response>();
    backend.override = (r) =>
      r.path === "/foxxycode/info" ? info.promise : undefined;
    await composeWithImages("original");
    fireEvent.click(screen.getByRole("link", { name: "FoxxyCode agent home" }));
    await waitFor(() => expect(composer()).toHaveValue(""));
    fireEvent.change(composer(), { target: { value: "first" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(backend.posts).toHaveLength(0);
    await navigate(B);
    fireEvent.change(screen.getByTestId("composer-file-input"), {
      target: { files: images() },
    });
    await screen.findByText("three.png");
    await act(async () => info.resolve(json({})));
    await waitFor(() => expect(backend.posts).toHaveLength(1));
    expect(screen.queryByLabelText("Attached files")).not.toBeInTheDocument();
    const path = "/foxxycode/sessions/" + backend.posts[0]!.sid + "/queue";
    fireEvent.change(composer(), { target: { value: "follow-up" } });
    fireEvent.click(
      await screen.findByRole("button", { name: "Queue this message" }),
    );
    await waitFor(() => expect(backend.count(path, "POST")).toBe(1));
    const queued = backend.requests.find(
      (r) => r.path === path && r.method === "POST",
    )!;
    expect(JSON.parse(String(queued.init.body)).inline_files).toEqual([]);
    await navigate(B);
    await expectPromptBack("");
  });

  test("an accepted inline model pick becomes the new default", async () => {
    await composeWithImages("/model text-model inspect");
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(document.cookie).toContain("foxxycode_llm_model=text-model"),
    );
  });

  test("requires delivery of images on an idle turn", async () => {
    await composeWithImages("Read these screenshots");
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.count("/v1/responses", "POST")).toBe(1));
    const request = backend.requests.find(
      (r) => r.path === "/v1/responses" && r.method === "POST",
    )!;
    const body = JSON.parse(String(request.init.body));
    expect(body.inline_files).toHaveLength(3);
    expect(body.require_inline_files).toBe(true);
  });

  test("queues multiple MIME-less pasted screenshots as image data URLs", async () => {
    backend.activity.set(A, true);
    await composeWithImages("Queue these screenshots", "");

    fireEvent.click(screen.getByRole("button", { name: "Queue this message" }));
    await waitFor(() =>
      expect(backend.count(`/foxxycode/sessions/${A}/queue`, "POST")).toBe(1),
    );
    const request = backend.requests.find(
      (r) => r.path === `/foxxycode/sessions/${A}/queue` && r.method === "POST",
    )!;
    const body = JSON.parse(String(request.init.body));
    expect(body.inline_files).toHaveLength(3);
    expect(body.require_inline_files).toBe(true);
    expect(
      body.inline_files.every((file: { data_url: string }) =>
        file.data_url.startsWith("data:image/png;base64,"),
      ),
    ).toBe(true);
  });

  test("a connection lost on the way keeps the reason on screen", async () => {
    let posted = 0;
    backend.override = (r) => {
      if (r.path !== "/v1/responses") return undefined;
      posted++;
      return Promise.reject(new TypeError("Failed to fetch"));
    };
    await composeWithImages("Fix what the screenshots show");
    const reads = backend.count(`/foxxycode/sessions/${A}/messages`);
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(posted).toBe(1));
    await expectPromptBack("Fix what the screenshots show");
    // The transcript is not read again: that read is what wiped the notice,
    // and the server has nothing of this send to show.
    await act(async () => {
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(backend.count(`/foxxycode/sessions/${A}/messages`)).toBe(reads);
    expect(
      await screen.findByText(/Failed to fetch/, {
        selector: ".msg-system-preview",
      }),
    ).toBeInTheDocument();
    // Not left behind as a bubble the conversation does not have.
    expect(
      screen
        .queryAllByText("Fix what the screenshots show")
        .filter((el) => !el.closest('[class*="composer"]')),
    ).toHaveLength(0);
  });

  test("an attachment the browser cannot read is named and nothing is sent", async () => {
    const Real = globalThis.FileReader;
    class Unreadable extends Real {
      override readAsDataURL(blob: Blob) {
        if ((blob as File).name === "two.png") {
          Object.defineProperty(this, "error", {
            value: new DOMException(
              "The file could not be read",
              "NotReadableError",
            ),
          });
          setTimeout(
            () => this.onerror?.(new ProgressEvent("error") as never),
            0,
          );
          return;
        }
        super.readAsDataURL(blob);
      }
    }
    vi.stubGlobal("FileReader", Unreadable);
    await composeWithImages("Look at these");
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(
      await screen.findByText(/Could not read the attached file two\.png/, {
        selector: ".msg-system-preview",
      }),
    ).toBeInTheDocument();
    await expectPromptBack("Look at these");
    expect(backend.count("/v1/responses", "POST")).toBe(0);
  });

  test("a refusal by status gives the prompt back too", async () => {
    backend.override = (r) =>
      r.path === "/v1/responses"
        ? json({ error: { message: "request body too large" } }, 413)
        : undefined;
    await composeWithImages("Try again with images");
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await expectPromptBack("Try again with images");
    expect(
      await screen.findByText(/413/, { selector: ".msg-system-preview" }),
    ).toBeInTheDocument();
  });
});

describe("paste-chip recovery", () => {
  test("accepting one send preserves a new paste of the same range", async () => {
    window.sessionStorage.setItem("foxxycode.embed", "intellij");
    const admitted = deferred<Response>();
    backend.override = (r) => {
      if (r.path === "/foxxycode/ide/paste-classify")
        return json({
          kind: "file",
          pathRel: "a.go",
          startLine: 1,
          endLine: 1,
        });
      if (r.path === "/v1/responses" && !backend.posts.length) {
        backend.posts.push({
          sid: A,
          stream: new ControlledStream(r.init.signal),
        });
        return admitted.promise;
      }
      return undefined;
    };
    await mount();
    for (const literal of ["first pasted fragment", "second pasted fragment"]) {
      fireEvent.paste(composer(), {
        clipboardData: { getData: () => literal },
      });
      await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1 "));
      if (literal === "first pasted fragment") {
        fireEvent.click(screen.getByRole("button", { name: "Send" }));
        await waitFor(() => expect(backend.posts).toHaveLength(1));
      }
    }
    await act(async () => {
      admitted.resolve(backend.posts[0]!.stream.response);
      backend.posts[0]!.stream.end();
    });
    fireEvent.click(await screen.findByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.posts).toHaveLength(2));
    const requests = backend.requests.filter((r) => r.path === "/v1/responses");
    expect(
      JSON.parse(String(requests[1]!.init.body)).attachments[0].source.literal,
    ).toBe("second pasted fragment");
  });

  test("a refused first post returns the literal to the newly opened chat", async () => {
    window.sessionStorage.setItem("foxxycode.embed", "intellij");
    history.replaceState(null, "", "/#/");
    let refused = false;
    backend.override = (r) => {
      if (r.path === "/foxxycode/ide/paste-classify")
        return json({
          kind: "file",
          pathRel: "a.go",
          startLine: 1,
          endLine: 1,
        });
      if (r.path === "/v1/responses" && !refused) {
        refused = true;
        return json({ error: { message: "too large" } }, 413);
      }
      return undefined;
    };
    render(
      <ConfirmProvider>
        <App />
      </ConfirmProvider>,
    );
    await screen.findByRole("textbox", { name: "Message" });
    fireEvent.paste(composer(), {
      clipboardData: { getData: () => "unsaved first paste" },
    });
    await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1 "));
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1"));
    fireEvent.click(await screen.findByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.posts).toHaveLength(1));
    const requests = backend.requests.filter((r) => r.path === "/v1/responses");
    expect(
      JSON.parse(String(requests[1]!.init.body)).attachments?.[0].source
        .literal,
    ).toBe("unsaved first paste");
  });

  test("Stop during the pre-send wait preserves the copied literal for retry", async () => {
    const gate = deferred<void>();
    const beforeSend = vi.fn(() => gate.promise);
    (
      window as unknown as { foxxycodeBeforeSend?: typeof beforeSend }
    ).foxxycodeBeforeSend = beforeSend;
    window.sessionStorage.setItem("foxxycode.embed", "intellij");
    backend.override = (r) =>
      r.path === "/foxxycode/ide/paste-classify"
        ? json({ kind: "file", pathRel: "a.go", startLine: 1, endLine: 1 })
        : undefined;
    await mount();
    fireEvent.paste(composer(), {
      clipboardData: { getData: () => "copied literal body" },
    });
    await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1 "));

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(beforeSend).toHaveBeenCalled());
    fireEvent.click(stop());
    gate.resolve();
    await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1"));

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(backend.posts).toHaveLength(1));
    const request = backend.requests.find((r) => r.path === "/v1/responses")!;
    const body = JSON.parse(String(request.init.body));
    expect(body.attachments[0].source.literal).toBe("copied literal body");
    expect(body.metadata.ideSnapshotId).toBeTruthy();
    delete (window as unknown as { foxxycodeBeforeSend?: unknown })
      .foxxycodeBeforeSend;
    window.sessionStorage.removeItem("foxxycode.embed");
  });
});

test("a discarded paste stays out of a later typed mention in another chat", async () => {
  window.sessionStorage.setItem("foxxycode.embed", "intellij");
  backend.override = (r) =>
    r.path === "/foxxycode/ide/paste-classify"
      ? json({ kind: "file", pathRel: "a.go", startLine: 1, endLine: 1 })
      : undefined;
  await mount();
  fireEvent.paste(composer(), {
    clipboardData: { getData: () => "DISCARDED ORIGINAL" },
  });
  await waitFor(() => expect(composer()).toHaveValue("@a.go:1-1 "));
  await send("unrelated prompt");
  backend.activity.set(A, false);
  await act(async () => {
    backend.posts[0]!.stream.end();
  });
  await navigate(B);
  fireEvent.change(composer(), { target: { value: "show current @a.go:1-1" } });
  await screen.findByRole("button", { name: "Send" });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() => expect(backend.posts).toHaveLength(2));
  const bodies = backend.requests
    .filter((r) => r.path === "/v1/responses")
    .map((r) => JSON.parse(String(r.init.body)));
  expect(bodies[0].attachments).toBeUndefined();
  expect(bodies[1].attachments).toBeUndefined();
});
