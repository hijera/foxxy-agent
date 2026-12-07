import React from "react";
import { afterEach, expect, test, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MiniAppsPage } from "./MiniAppsPage";
import { rememberMiniAppRun } from "./runMemory";

afterEach(() => {
  cleanup();
  window.sessionStorage.clear();
  vi.restoreAllMocks();
});

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

test("catalog is visible and can filter apps", async () => {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(
    json({
      apps: [
        {
          id: "hello",
          name: "Greeting",
          description: "Write a greeting",
          state: "released",
          version: "1.0.0",
        },
      ],
    }),
  );
  render(<MiniAppsPage onNavigate={() => {}} onClose={() => {}} />);
  expect(
    await screen.findByRole("heading", { name: "Mini Assistants" }),
  ).toBeInTheDocument();
  expect(screen.getByText("Greeting")).toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Search Mini Assistants"), {
    target: { value: "missing" },
  });
  expect(screen.queryByText("Greeting")).toBeNull();
  expect(screen.getByText("No Mini Assistants yet")).toBeInTheDocument();
});

test("selected app renders typed run form and sends values", async () => {
  const fetchMock = vi.spyOn(globalThis, "fetch");
  fetchMock.mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps")
      return json({
        apps: [
          {
            id: "hello",
            name: "Greeting",
            state: "released",
            version: "1.0.0",
          },
        ],
      });
    if (path.includes("/draft"))
      return json({
        id: "hello",
        state: "draft",
        revision: "r1",
        metadata: { name: "Greeting" },
        inputs: [
          { id: "message", type: "string", title: "Message", required: true },
          { id: "token", type: "secret", title: "Token" },
        ],
        workflow: [],
        success: {},
      });
    if (path.includes("/versions/"))
      return json({
        id: "hello",
        state: "released",
        version: "1.0.0",
        revision: "release-r1",
        metadata: { name: "Greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.includes("/authoring/source")) return json({});
    if (path.includes("/runs")) return json({ runs: [] });
    return json({});
  });
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(
    await screen.findByRole("heading", { name: "Greeting" }),
  ).toBeInTheDocument();
  expect(screen.getByText("Test generated workflow")).toBeInTheDocument();
  expect(screen.getByText("Run released version")).toBeInTheDocument();
  fireEvent.click(screen.getByText("Run released version"));
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/versions/1.0.0"),
      undefined,
    ),
  );
  fireEvent.click(screen.getByText("Close"));
  fireEvent.click(screen.getByText("Test generated workflow"));
  expect(
    await screen.findByRole("heading", { name: "Greeting" }),
  ).toBeInTheDocument();
  expect(screen.getByLabelText("Message")).toBeInTheDocument();
  expect(screen.getByLabelText("Token")).toHaveAttribute("type", "password");
  fireEvent.change(screen.getByLabelText("Message"), {
    target: { value: "Hello" },
  });
  fireEvent.click(screen.getByText("Test generated workflow"));
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/test-runs"),
      expect.objectContaining({ method: "POST" }),
    ),
  );
});

test("mini-agent proposes a draft change that can be applied locally", async () => {
  const fetchMock = vi.spyOn(globalThis, "fetch");
  fetchMock.mockImplementation(async (input, init) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps")
      return json({
        apps: [{ id: "hello", name: "Greeting", state: "draft" }],
      });
    if (path.includes("/assistant")) {
      const body = JSON.parse(String(init?.body)) as {
        draft: Record<string, unknown>;
      };
      const draft = body.draft as {
        inputs?: unknown[];
      };
      return json({
        reply: "Добавил обязательное поле проекта.",
        changes: ["Added project input"],
        draft: {
          ...body.draft,
          inputs: [
            ...(draft.inputs ?? []),
            { id: "project", type: "string", title: "Project", required: true },
          ],
        },
      });
    }
    if (path.includes("/draft"))
      return json({
        id: "hello",
        state: "draft",
        revision: "r1",
        metadata: { name: "Greeting", goal: "Write greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.includes("/authoring/source")) return json({});
    if (path.includes("/runs")) return json({ runs: [] });
    return json({});
  });

  await act(async () => {
    render(
      <MiniAppsPage
        selectedAppId="hello"
        onNavigate={() => {}}
        onClose={() => {}}
      />,
    );
  });
  expect(
    await screen.findByRole("heading", { name: "Mini Assistant builder" }),
  ).toBeInTheDocument();
  fireEvent.change(
    screen.getByLabelText("Message to the Mini Assistant builder"),
    {
      target: { value: "Добавь поле проекта" },
    },
  );
  fireEvent.click(screen.getByText("Ask agent"));
  expect(
    await screen.findByText("Добавил обязательное поле проекта."),
  ).toBeInTheDocument();
  fireEvent.click(screen.getByText("Apply changes"));
  expect(screen.getByDisplayValue("Project")).toBeInTheDocument();
  expect(screen.getByText("Changes applied to the draft")).toBeInTheDocument();
});

test("mini-agent errors are announced as errors", async () => {
  const fetchMock = vi.spyOn(globalThis, "fetch");
  fetchMock.mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps")
      return json({
        apps: [{ id: "hello", name: "Greeting", state: "draft" }],
      });
    if (path.includes("/assistant"))
      return json({ error: { message: "Assistant response is invalid" } }, 422);
    if (path.includes("/draft"))
      return json({
        id: "hello",
        state: "draft",
        revision: "r1",
        metadata: { name: "Greeting", goal: "Write greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.includes("/authoring/source")) return json({});
    if (path.includes("/runs")) return json({ runs: [] });
    return json({});
  });

  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(
    await screen.findByRole("heading", { name: "Mini Assistant builder" }),
  ).toBeInTheDocument();
  fireEvent.change(
    screen.getByLabelText("Message to the Mini Assistant builder"),
    {
      target: { value: "Add a file name" },
    },
  );
  fireEvent.click(screen.getByRole("button", { name: "Ask agent" }));
  await waitFor(
    () =>
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining("/assistant"),
        expect.objectContaining({ method: "POST" }),
      ),
    { timeout: 5000 },
  );
  expect(
    await screen.findByRole("alert", {}, { timeout: 5000 }),
  ).toHaveTextContent("Assistant response is invalid");
});

function mockVerificationFlow() {
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps")
      return json({
        apps: [
          {
            id: "hello",
            name: "Greeting",
            state: "released",
            version: "1.0.0",
          },
        ],
      });
    if (path.endsWith("/draft"))
      return json({
        id: "hello",
        state: "draft",
        revision: "r2",
        metadata: { name: "Greeting", goal: "Write greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.endsWith("/versions/1.0.0"))
      return json({
        id: "hello",
        state: "released",
        version: "1.0.0",
        revision: "r1",
        metadata: { name: "Greeting", goal: "Write greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.endsWith("/authoring/source")) return json({});
    if (path.endsWith("/miniapps/hello/runs")) return json({ runs: [] });
    if (path.endsWith("/validate")) return json({ valid: true, issues: [] });
    if (path.endsWith("/sanitize")) return json({ clean: true, findings: [] });
    if (path.endsWith("/test-runs"))
      return json({ id: "test-job", status: "queued" }, 202);
    if (path.endsWith("/versions/1.0.0/runs"))
      return json({ id: "release-job", status: "queued" }, 202);
    if (path.includes("/miniapp-runs/") && path.endsWith("/events"))
      return json({}, 500);
    if (path.endsWith("/miniapp-runs/test-job"))
      return json({ id: "test-job", revision: "r2", status: "succeeded" });
    if (path.endsWith("/miniapp-runs/release-job"))
      return json({ id: "release-job", status: "succeeded" });
    return json({});
  });
}

async function validateAndSanitizeCurrentDraft() {
  fireEvent.click(screen.getByTestId("miniapps-tab-permissions"));
  fireEvent.click(screen.getByRole("button", { name: "Validate draft" }));
  await waitFor(() =>
    expect(screen.getByText("Validation complete")).toBeInTheDocument(),
  );
  fireEvent.click(screen.getByRole("button", { name: "Check sanitization" }));
  await waitFor(() =>
    expect(screen.getByText("Sanitization check complete")).toBeInTheDocument(),
  );
}

test("a successful test stays release-ready after closing the runner", async () => {
  mockVerificationFlow();
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(
    await screen.findByRole("heading", { name: "Greeting" }),
  ).toBeInTheDocument();
  await validateAndSanitizeCurrentDraft();
  fireEvent.click(
    screen.getByRole("button", { name: "Test generated workflow" }),
  );
  fireEvent.click(await screen.findByTestId("miniapps-run-start"));
  expect(await screen.findByText("Succeeded")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  fireEvent.click(screen.getByRole("checkbox", { name: /I reviewed/ }));
  expect(screen.getByRole("button", { name: "Release version" })).toBeEnabled();
});

test("a released run does not verify the edited draft", async () => {
  mockVerificationFlow();
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(
    await screen.findByRole("heading", { name: "Greeting" }),
  ).toBeInTheDocument();
  await validateAndSanitizeCurrentDraft();
  fireEvent.click(screen.getByRole("button", { name: "Run released version" }));
  fireEvent.click(await screen.findByTestId("miniapps-run-start"));
  expect(await screen.findByText("Succeeded")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  fireEvent.click(screen.getByRole("checkbox", { name: /I reviewed/ }));
  expect(
    screen.getByRole("button", { name: "Release version" }),
  ).toBeDisabled();
});

test("a restored test of an older draft revision does not verify the current draft", async () => {
  rememberMiniAppRun("hello", "old-draft-run");
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps")
      return json({
        apps: [{ id: "hello", name: "Greeting", state: "draft" }],
      });
    if (path.endsWith("/draft"))
      return json({
        id: "hello",
        state: "draft",
        revision: "r2",
        metadata: { name: "Greeting", goal: "Write greeting" },
        inputs: [],
        workflow: [],
        success: {},
      });
    if (path.endsWith("/authoring/source")) return json({});
    if (path.endsWith("/miniapps/hello/runs")) return json({ runs: [] });
    if (path.endsWith("/miniapp-runs/old-draft-run"))
      return json({
        id: "old-draft-run",
        app_id: "hello",
        revision: "r1",
        status: "succeeded",
      });
    if (path.endsWith("/validate")) return json({ valid: true, issues: [] });
    if (path.endsWith("/sanitize")) return json({ clean: true, findings: [] });
    if (path.includes("/events")) return json({}, 500);
    return json({});
  });
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Succeeded")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  await validateAndSanitizeCurrentDraft();
  fireEvent.click(screen.getByRole("checkbox", { name: /I reviewed/ }));
  expect(
    screen.getByRole("button", { name: "Release version" }),
  ).toBeDisabled();
});

test("history opens and reruns the exact released version", async () => {
  const document = (version: string) => ({
    id: "versioned",
    version,
    state: "released",
    revision: `r-${version}`,
    metadata: { name: `Version ${version}` },
    inputs: [],
  });
  const fetchMock = vi
    .spyOn(globalThis, "fetch")
    .mockImplementation(async (input) => {
      const path = String(input);
      if (path === "/foxxycode/miniapps")
        return json({
          items: [
            {
              id: "versioned",
              name: "Versioned",
              state: "released",
              version: "2.0.0",
            },
          ],
        });
      if (path.endsWith("/draft")) return json(document("2.0.0"));
      if (path.includes("/versions/1.0.0")) return json(document("1.0.0"));
      if (path.includes("/versions/2.0.0")) return json(document("2.0.0"));
      if (path.endsWith("/runs"))
        return json({
          items: [
            {
              id: "run-one",
              app_id: "versioned",
              version: "1.0.0",
              status: "succeeded",
            },
          ],
        });
      if (path.includes("/miniapp-runs/"))
        return json({
          id: "run-one",
          app_id: "versioned",
          version: "1.0.0",
          status: "succeeded",
        });
      return json({});
    });
  render(
    <MiniAppsPage
      selectedAppId="versioned"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  fireEvent.click(await screen.findByText("Run released version"));
  await screen.findByTestId("miniapps-run-start");
  expect(
    screen.getByRole("heading", { name: "Version 2.0.0" }),
  ).toBeInTheDocument();
  fireEvent.click(
    screen.getByRole("button", { name: /Succeeded Version 1.0.0/ }),
  );
  expect(
    await screen.findByRole("heading", { name: "Version 1.0.0" }),
  ).toBeInTheDocument();
  fireEvent.click(screen.getByText("Run again"));
  fireEvent.click(screen.getByTestId("miniapps-run-start"));
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/versions/1.0.0/runs"),
      expect.objectContaining({ method: "POST" }),
    ),
  );
});

test("switching apps clears source evidence and runs even when their requests fail", async () => {
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps") return json({ items: [] });
    const id = path.includes("/first/") ? "first" : "second";
    if (path.endsWith("/draft"))
      return json({ id, state: "draft", metadata: { name: id }, inputs: [] });
    if (path.endsWith("/authoring/source"))
      return id === "first" ? json({ note: "first evidence" }) : json({}, 500);
    if (path.endsWith("/runs"))
      return id === "first"
        ? json({ items: [{ id: "run", app_id: id, status: "succeeded" }] })
        : json({}, 500);
    return json({});
  });
  const page = (selectedAppId: string) => (
    <MiniAppsPage
      selectedAppId={selectedAppId}
      onNavigate={() => {}}
      onClose={() => {}}
    />
  );
  const view = render(page("first"));
  await screen.findByText("Succeeded");
  fireEvent.click(screen.getByTestId("miniapps-tab-evidence"));
  expect(await screen.findByText(/first evidence/)).toBeInTheDocument();
  view.rerender(page("second"));
  await screen.findByRole("heading", { name: "second" });
  fireEvent.click(screen.getByTestId("miniapps-tab-evidence"));
  expect(screen.queryByText("Succeeded")).toBeNull();
  expect(screen.queryByText(/first evidence/)).toBeNull();
});

test("restoring a released run reports failure to load its exact version", async () => {
  rememberMiniAppRun("hello", "old-release-run");
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps") return json({ items: [] });
    if (path.endsWith("/draft"))
      return json({
        id: "hello",
        state: "draft",
        metadata: { name: "Current draft" },
        inputs: [],
      });
    if (path.endsWith("/miniapp-runs/old-release-run"))
      return json({
        id: "old-release-run",
        app_id: "hello",
        version: "1.0.0",
        status: "succeeded",
      });
    if (path.endsWith("/versions/1.0.0"))
      return json({ message: "Version unavailable" }, 404);
    return json({});
  });
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Version unavailable")).toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "Current draft" })).toBeVisible();
  expect(screen.queryByText("Run again")).toBeNull();
});

test("accepting a repair from the runner refreshes the editor draft", async () => {
  rememberMiniAppRun("hello", "test-run");
  const document = {
    id: "hello",
    state: "draft",
    revision: "r1",
    metadata: { name: "Original draft" },
    inputs: [],
  };
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = String(input);
    if (path === "/foxxycode/miniapps") return json({ items: [] });
    if (path.endsWith("/draft")) return json(document);
    if (path.endsWith("/miniapp-runs/test-run"))
      return json({
        id: "test-run",
        app_id: "hello",
        revision: "r1",
        status: "failed",
        proposals: [{ id: "patch", summary: "Rename the draft" }],
      });
    if (path.endsWith("/patches/patch/accept"))
      return json({
        ...document,
        revision: "r2",
        metadata: { name: "Repaired draft" },
      });
    if (path.endsWith("/events")) return json({}, 500);
    return json({});
  });
  render(
    <MiniAppsPage
      selectedAppId="hello"
      onNavigate={() => {}}
      onClose={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Accept repair" }));
  await screen.findByRole("heading", { name: "Repaired draft" });
  fireEvent.click(screen.getByTestId("miniapps-run-close"));
  expect(
    screen.getByRole("heading", { name: "Repaired draft" }),
  ).toBeInTheDocument();
});
