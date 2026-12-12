import React from "react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { ConfirmProvider } from "./components/useConfirm";
import { initLocale } from "./i18n/i18n";

/**
 * The Scheduler's rail count is the scheduler's runs_active. A run is a turn
 * like any other, so the count follows the turn events of the events stream
 * whether or not the Scheduler is open: it used to be read only while the
 * Scheduler was open, and a run that ended with it closed left its count on
 * the rail until the page was reloaded.
 */

vi.mock("./chat/ChatScreen", () => ({
  ChatScreen: () => <div data-testid="chat-screen" />,
}));

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

class EventsStream {
  controller!: ReadableStreamDefaultController<Uint8Array>;
  response = new Response(
    new ReadableStream<Uint8Array>({
      start: (controller) => {
        this.controller = controller;
      },
    }),
    { headers: { "Content-Type": "text/event-stream" } },
  );
  frame(event: string, data: unknown) {
    this.controller.enqueue(
      new TextEncoder().encode(
        `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`,
      ),
    );
  }
}

let runsActive = 0;
let malformedJobs = 0;
let jobsStatus = 0;
let runJobStatus = 0;
let runJobResponses: Array<{
  status: number;
  message: string;
  hold?: Promise<void>;
}> = [];
let cancelJobResponses: Array<{
  status: number;
  message: string;
  hold?: Promise<void>;
}> = [];
let jobs: unknown[] = [];
let streams: EventsStream[] = [];
/** Answers of GET /foxxycode/scheduler/jobs a test holds back, in request order. */
let holdJobs: Array<Promise<void>> = [];
let holdJobAt = 0;
let jobReadSeq = 0;

const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
  const path = String(input);
  if (path === "/foxxycode/events") {
    const stream = new EventsStream();
    streams.push(stream);
    return stream.response;
  }
  if (path.endsWith("/foxxycode/scheduler/jobs/nightly/run")) {
    const next = runJobResponses.shift();
    if (next) {
      if (next.hold) await next.hold;
      return json({ error: { message: next.message } }, next.status);
    }
    return json({ error: { message: "already running" } }, runJobStatus || 200);
  }
  if (path.endsWith("/foxxycode/scheduler/jobs/other/cancel")) {
    const next = cancelJobResponses.shift();
    if (next) {
      if (next.hold) await next.hold;
      return json({ error: { message: next.message } }, next.status);
    }
  }
  if (path.startsWith("/foxxycode/scheduler/jobs")) {
    // The count is read when the request is answered by the server, not when
    // the test lets the answer through.
    const body = {
      scheduler: { enabled: true, runs_active: runsActive },
      jobs,
    };
    const malformed = malformedJobs > 0;
    if (malformed) malformedJobs--;
    jobReadSeq++;
    const held =
      holdJobAt > 0 && holdJobAt !== jobReadSeq ? undefined : holdJobs.shift();
    if (held) await held;
    if (jobsStatus !== 0) {
      return json({ error: { message: "scheduler unavailable" } }, jobsStatus);
    }
    if (malformed) {
      return new Response("not json", {
        headers: { "Content-Type": "application/json" },
      });
    }
    return json(body);
  }
  if (path === "/v1/models") return json({ data: [] });
  if (path.startsWith("/foxxycode/sessions?"))
    return json({ sessions: [], active_count: 0 });
  if (path.startsWith("/foxxycode/workspace/context")) {
    return json({ path: "/projects/demo", name: "demo", is_git_repo: false });
  }
  return json({}, 404);
});

const count = () => screen.queryByTestId("nav-scheduler-active-count");
const jobReads = () =>
  fetchMock.mock.calls.filter(([input]) =>
    String(input).startsWith("/foxxycode/scheduler/jobs"),
  ).length;

beforeEach(() => {
  initLocale("en");
  localStorage.clear();
  history.replaceState(null, "", "/");
  runsActive = 0;
  malformedJobs = 0;
  jobsStatus = 0;
  runJobStatus = 0;
  runJobResponses = [];
  cancelJobResponses = [];
  jobs = [];
  streams = [];
  holdJobs = [];
  holdJobAt = 0;
  jobReadSeq = 0;
  fetchMock.mockClear();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function mountApp() {
  return render(
    <ConfirmProvider>
      <App />
    </ConfirmProvider>,
  );
}

test("the Scheduler count shows a run without opening the Scheduler and leaves when it ends", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));

  runsActive = 0;
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() => expect(count()).toBeNull());
});

test("a late answer from an earlier read does not put an ended run back", async () => {
  mountApp();
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(([input]) =>
        String(input).startsWith("/foxxycode/scheduler/jobs"),
      ),
    ).toBe(true),
  );

  let releaseStart: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      releaseStart = resolve;
    }),
  );
  runsActive = 1;
  await act(async () => {
    streams[0]!.frame("turn_started", { sessionId: "sess_run" });
  });
  runsActive = 0;
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await act(async () => {
    releaseStart();
  });
  await new Promise((resolve) => setTimeout(resolve, 30));
  expect(count()).toBeNull();
});

test("the post-end reread clears a count captured before reservation release", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  let releaseImmediate: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      releaseImmediate = resolve;
    }),
  );
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  runsActive = 0;
  await act(async () => releaseImmediate());
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(count()).toHaveTextContent("1");
  await waitFor(() => expect(count()).toBeNull(), { timeout: 1000 });
});

test("an unrelated long run keeps post-turn polling at a bounded rate until the count settles", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  const before = jobReads();
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_other" });
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000);
  });
  expect(jobReads() - before).toBeGreaterThan(9);
  expect(jobReads() - before).toBeLessThanOrEqual(23);
});

test("a malformed settling answer is retried and does not strand the rail count", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  malformedJobs = 1;
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  runsActive = 0;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_100);
  });
  expect(malformedJobs).toBe(0);
  expect(count()).toBeNull();
});

test("a disabled scheduler stops settling and clears the rail count", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  jobsStatus = 503;
  const before = jobReads();
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(2_000);
  });
  expect(count()).toBeNull();
  expect(jobReads() - before).toBe(1);
  expect(screen.getByTestId("nav-scheduler")).toBeTruthy();
});

test("a disabled scheduler keeps its route and shows the disabled explanation", async () => {
  jobsStatus = 503;
  mountApp();
  await waitFor(() => expect(screen.getByTestId("nav-scheduler")).toBeTruthy());
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-list-error")).toHaveTextContent(
      "Scheduler is disabled",
    ),
  );
  expect(window.location.hash).toBe("#/scheduler");
  jobsStatus = 0;
  await act(async () => {
    streams[0]!.frame("config_reloaded", { at: new Date().toISOString() });
  });
  await waitFor(() =>
    expect(screen.queryByTestId("scheduler-list-error")).toBeNull(),
  );
});

test("persistent malformed answers stop after a bounded failure run", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  malformedJobs = 100;
  const before = jobReads();
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000);
  });
  expect(jobReads() - before).toBe(9);
  expect(count()).toBeNull();
});

test("a malformed foreground read shows an error instead of an empty Scheduler", async () => {
  mountApp();
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  await waitFor(() => expect(jobReads()).toBeGreaterThan(0));
  malformedJobs = 1;
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-list-error")).toHaveTextContent(
      "FoxxyCode is not reachable",
    ),
  );
  expect(screen.queryByTestId("scheduler-list-empty")).toBeNull();
});

test("a stale malformed foreground read does not leave Scheduler loading", async () => {
  mountApp();
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  await waitFor(() => expect(jobReads()).toBeGreaterThan(0));
  let releaseMalformed: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      releaseMalformed = resolve;
    }),
  );
  malformedJobs = 1;
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() => expect(holdJobs.length).toBe(0));
  expect(malformedJobs).toBe(0);
  await act(async () => {
    streams[0]!.frame("turn_started", { sessionId: "sess_run" });
  });
  await waitFor(() => expect(jobReads()).toBeGreaterThan(1));
  await act(async () => releaseMalformed());
  await waitFor(() =>
    expect(screen.queryByTestId("scheduler-list-loading")).toBeNull(),
  );
});

test("a successful silent read clears an earlier foreground error", async () => {
  mountApp();
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  malformedJobs = 1;
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-list-error")).toHaveTextContent(
      "FoxxyCode is not reachable",
    ),
  );
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() =>
    expect(screen.queryByTestId("scheduler-list-error")).toBeNull(),
  );
});

test("stream recovery refreshes a count stranded by endpoint failures", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  malformedJobs = 100;
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000);
  });
  expect(count()).toBeNull();
  malformedJobs = 0;
  runsActive = 2;
  await act(async () => {
    streams[0]!.frame("ready", {});
    await vi.runAllTimersAsync();
  });
  expect(count()).toHaveTextContent("2");
});

test("a superseded final settle read cannot clear a newer count", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  vi.useFakeTimers();
  malformedJobs = 8;
  holdJobAt = jobReads() + 9;
  let releaseFinal: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      releaseFinal = resolve;
    }),
  );
  const before = jobReads();
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000);
  });
  expect(jobReads() - before).toBe(9);
  expect(holdJobs.length).toBe(0);
  runsActive = 2;
  await act(async () => {
    streams[0]!.frame("ready", {});
    await Promise.resolve();
  });
  expect(count()).toHaveTextContent("2");
  await act(async () => {
    releaseFinal();
    await Promise.resolve();
  });
  expect(count()).toHaveTextContent("2");
  jobsStatus = 500;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(100);
  });
  expect(count()).toHaveTextContent("2");
});

test("a failed replacement read does not strand the settle count", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  malformedJobs = 1;
  holdJobAt = jobReads() + 1;
  let releaseSettle: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      releaseSettle = resolve;
    }),
  );
  const before = jobReads();
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() => expect(holdJobs.length).toBe(0));
  jobsStatus = 500;
  await act(async () => {
    streams[0]!.frame("ready", {});
    await Promise.resolve();
  });
  jobsStatus = 0;
  runsActive = 0;
  await act(async () => {
    releaseSettle();
    await new Promise((resolve) => setTimeout(resolve, 1100));
  });
  expect(jobReads() - before).toBeGreaterThanOrEqual(3);
  expect(count()).toBeNull();
});

test("a late action failure cannot overwrite a newer successful action", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
  ];
  let releaseA: () => void = () => {};
  let releaseB: () => void = () => {};
  runJobResponses = [
    {
      status: 409,
      message: "obsolete failure",
      hold: new Promise<void>((resolve) => {
        releaseA = resolve;
      }),
    },
    {
      status: 200,
      message: "ok",
      hold: new Promise<void>((resolve) => {
        releaseB = resolve;
      }),
    },
  ];
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
    releaseB();
    await Promise.resolve();
    releaseA();
    await Promise.resolve();
  });
  expect(screen.queryByTestId("scheduler-action-error")).toBeNull();
});

test("closing the Scheduler clears a previous action error", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
  ];
  runJobStatus = 409;
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-action-error")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-drawer-close"));
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  expect(screen.queryByTestId("scheduler-action-error")).toBeNull();
});

test("a silent list refresh preserves a Run action error", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
  ];
  runJobStatus = 409;
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-action-error")).toHaveTextContent(
      "already running",
    ),
  );
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() => expect(jobReads()).toBeGreaterThan(1));
  expect(screen.getByTestId("scheduler-action-error")).toHaveTextContent(
    "already running",
  );
  jobsStatus = 503;
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-list-error")).toHaveTextContent(
      "Scheduler is disabled",
    ),
  );
  expect(screen.getByTestId("scheduler-action-error")).toHaveTextContent(
    "already running",
  );
});

test("an in-flight settling answer cannot restart polling after unmount", async () => {
  runsActive = 1;
  mountApp();
  await waitFor(() => expect(count()).toHaveTextContent("1"));
  await waitFor(() => expect(streams.length).toBeGreaterThan(0));
  let release: () => void = () => {};
  holdJobs.push(
    new Promise<void>((resolve) => {
      release = resolve;
    }),
  );
  await act(async () => {
    streams[0]!.frame("turn_ended", { sessionId: "sess_run" });
  });
  await waitFor(() => expect(holdJobs.length).toBe(0));
  const before = jobReads();
  cleanup();
  await act(async () => release());
  await new Promise((resolve) => setTimeout(resolve, 300));
  expect(jobReads()).toBe(before);
});


test("a newer Cancel invalidates a pending Run failure", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
    { job_id: "other", trust: "trusted", paused: false, running: true },
  ];
  let releaseRun: () => void = () => {};
  let releaseCancel: () => void = () => {};
  runJobResponses = [
    {
      status: 409,
      message: "stale run failure",
      hold: new Promise<void>((resolve) => {
        releaseRun = resolve;
      }),
    },
  ];
  cancelJobResponses = [
    {
      status: 200,
      message: "ok",
      hold: new Promise<void>((resolve) => {
        releaseCancel = resolve;
      }),
    },
  ];
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
    fireEvent.click(screen.getByTestId("scheduler-stop-other"));
    releaseCancel();
    await Promise.resolve();
    await Promise.resolve();
    releaseRun();
    await Promise.resolve();
    await Promise.resolve();
  });
  expect(screen.queryByTestId("scheduler-action-error")).toBeNull();
});

test("closing invalidates a pending action error", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
  ];
  let releaseRun: () => void = () => {};
  runJobResponses = [
    {
      status: 409,
      message: "late failure",
      hold: new Promise<void>((resolve) => {
        releaseRun = resolve;
      }),
    },
  ];
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
    fireEvent.click(screen.getByTestId("scheduler-drawer-close"));
    releaseRun();
    await Promise.resolve();
    await Promise.resolve();
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  expect(screen.queryByTestId("scheduler-action-error")).toBeNull();
});

test("every successful Run refreshes the jobs", async () => {
  jobs = [
    { job_id: "nightly", trust: "trusted", paused: false, running: false },
  ];
  let releaseRun: () => void = () => {};
  runJobResponses = [
    {
      status: 200,
      message: "ok",
      hold: new Promise<void>((resolve) => {
        releaseRun = resolve;
      }),
    },
    { status: 409, message: "newer failure" },
  ];
  mountApp();
  await act(async () => {
    window.location.hash = "#/scheduler";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-run-nightly")).toBeTruthy(),
  );
  await act(async () => {
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
    fireEvent.click(screen.getByTestId("scheduler-run-nightly"));
  });
  await waitFor(() =>
    expect(screen.getByTestId("scheduler-action-error")).toHaveTextContent(
      "newer failure",
    ),
  );
  const before = jobReads();
  await act(async () => {
    releaseRun();
    await Promise.resolve();
    await Promise.resolve();
  });
  await waitFor(() => expect(jobReads()).toBeGreaterThan(before));
});
