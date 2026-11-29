import React from "react";
import { afterEach, expect, test, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { DistillationWorkspace } from "./DistillationWorkspace";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const candidates = [
  {
    id: "scenario-1",
    task: "Write a greeting",
    accepted_outcome: "The greeting is written",
  },
];

test("cancelling scenario review leaves the waiting state", async () => {
  let cancelled = false;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path.includes("/events")) {
      return new Response("unavailable", { status: 500 });
    }
    if (path.endsWith("/cancel")) {
      cancelled = true;
    }
    if (path.endsWith("/miniapps/distill") || path.endsWith("/cancel")) {
      return new Response(
        JSON.stringify({
          id: "distill-job",
          status: cancelled ? "cancelled" : "waiting_for_scenario",
          phase: cancelled ? "cancelled" : "scenario_review",
          candidates,
        }),
        { status: cancelled ? 200 : 202 },
      );
    }
    return new Response(
      JSON.stringify({
        id: "distill-job",
        status: cancelled ? "cancelled" : "waiting_for_scenario",
        phase: cancelled ? "cancelled" : "scenario_review",
        candidates,
      }),
    );
  });

  render(
    <DistillationWorkspace
      sessionId="session-1"
      onComplete={() => {}}
      onCancel={() => {}}
    />,
  );
  await screen.findByRole("button", { name: "Generate workflow" });
  fireEvent.click(screen.getAllByRole("button", { name: "Cancel" })[0]!);

  await waitFor(() => expect(cancelled).toBe(true));
  // A cancelled distillation is terminal: the localized final state replaces
  // the progress view instead of keeping it alive.
  expect(await screen.findByText("Distillation cancelled.")).toBeInTheDocument();
  expect(screen.queryByRole("radio")).toBeNull();
});

test("a failed synthesis shows its error instead of reopening scenario review", async () => {
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path.includes("/events")) {
      return new Response("unavailable", { status: 500 });
    }
    return new Response(
      JSON.stringify({
        id: "distill-job",
        status: "failed",
        phase: "failed",
        error: "profile generation failed",
        candidates,
      }),
      { status: 202 },
    );
  });

  render(
    <DistillationWorkspace
      sessionId="session-1"
      onComplete={() => {}}
      onCancel={() => {}}
    />,
  );

  expect(await screen.findByRole("alert")).toHaveTextContent(
    "profile generation failed",
  );
  expect(screen.queryByRole("radio")).toBeNull();
});


test("a terminal distillation stops polling and offers a way out", async () => {
  let jobFetches = 0;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path.includes("/events")) {
      return new Response("unavailable", { status: 500 });
    }
    if (path.includes("/miniapp-distillations/")) {
      jobFetches += 1;
      return new Response(
        JSON.stringify({
          id: "distill-job",
          status: "failed",
          phase: "failed",
          error: "profile generation failed",
        }),
        { status: 200 },
      );
    }
    return new Response(
      JSON.stringify({
        id: "distill-job",
        status: "failed",
        phase: "failed",
        error: "profile generation failed",
      }),
      { status: 202 },
    );
  });

  const onCancel = vi.fn();
  render(
    <DistillationWorkspace
      sessionId="session-1"
      onComplete={() => {}}
      onCancel={onCancel}
    />,
  );
  await screen.findByRole("alert");
  const atTerminal = jobFetches;

  // The terminal state must end the poll loop: a tick at the 900 ms cadence
  // would add fetches if the interval survived the terminal status.
  await new Promise((resolve) => setTimeout(resolve, 1200));
  expect(jobFetches).toBe(atTerminal);

  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect(onCancel).toHaveBeenCalled();
});

test("starts the distillation once per session", async () => {
  let starts = 0;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path.includes("/events")) {
      return new Response("unavailable", { status: 500 });
    }
    if (path.endsWith("/miniapps/distill")) {
      starts += 1;
      return new Response(
        JSON.stringify({ id: "distill-job", status: "failed", phase: "failed" }),
        { status: 202 },
      );
    }
    return new Response(
      JSON.stringify({ id: "distill-job", status: "failed", phase: "failed" }),
      { status: 200 },
    );
  });

  const view = render(
    <DistillationWorkspace
      sessionId="session-1"
      onComplete={() => {}}
      onCancel={() => {}}
    />,
  );
  await screen.findByRole("alert");
  // StrictMode remounts effects in development; the POST is created once per
  // session, not once per effect run.
  view.rerender(
    <DistillationWorkspace
      sessionId="session-1"
      onComplete={() => {}}
      onCancel={() => {}}
    />,
  );
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(starts).toBe(1);
});
