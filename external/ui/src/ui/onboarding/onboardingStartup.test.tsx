import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../App";
import { ConfirmProvider } from "../components/useConfirm";

let dismissed = false;
let configured = false;
const saveDismissal = vi.fn(async () => {
  dismissed = true;
  return new Response(null, { status: 204 });
});

const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
  if (url === "/foxxycode/onboarding/status")
    return Response.json({
      first_run: true,
      dismissed,
      has_configured_model: configured,
    });
  if (url === "/foxxycode/onboarding/dismissed" && init?.method === "PUT") {
    return saveDismissal();
  }
  if (url === "/foxxycode/events")
    return new Response(new ReadableStream(), {
      headers: { "Content-Type": "text/event-stream" },
    });
  if (url === "/v1/models") return Response.json({ data: [] });
  if (url === "/foxxycode/config/validate" || init?.method === "PUT")
    return Response.json({ ok: true });
  if (url === "/foxxycode/config") return Response.json({});
  return Response.json({}, { status: 404 });
});

beforeEach(() => {
  dismissed = false;
  configured = false;
  saveDismissal.mockClear();
  fetchMock.mockClear();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
  localStorage.clear();
  document.cookie = "foxxycode_onboarding_dismissed=; Path=/; Max-Age=0";
});

async function launch() {
  await act(async () => {
    render(
      <ConfirmProvider>
        <App />
      </ConfirmProvider>,
    );
  });
}

it.each(["web", "desktop", "editor"])(
  "remembers Skip for now on the next %s launch with an incomplete config",
  async (shell) => {
    if (shell === "desktop") history.replaceState(null, "", "/?desktop=1");
    if (shell === "editor") history.replaceState(null, "", "/?embed=intellij");
    await launch();
    await act(async () => {
      fireEvent.click(screen.getByTestId("provider-skip"));
    });
    expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
    expect(
      fetchMock.mock.calls.some(
        ([url, init]) => url === "/foxxycode/config" && init?.method === "PUT",
      ),
    ).toBe(false);
    expect(dismissed).toBe(true);
    cleanup();

    // The desktop server picks a fresh port, so its previous origin's
    // localStorage is unavailable even with the same WebView2 profile.
    if (shell !== "web") localStorage.clear();
    await launch();
    expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
    await act(async () => {
      location.hash = "#/settings/appearance";
    });
    fireEvent.click(await screen.findByTestId("settings-restart-onboarding"));
    expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
  },
);

it("waits for the server and blocks repeated dismissals", async () => {
  let finish!: (response: Response) => void;
  saveDismissal.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  await launch();
  const skip = screen.getByTestId("provider-skip");
  fireEvent.click(skip);
  expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
  expect(skip.hasAttribute("disabled")).toBe(true);
  fireEvent.click(skip);
  fireEvent.click(
    screen.getByTestId("provider-picker-dialog").querySelector(".backdrop")!,
  );
  expect(saveDismissal).toHaveBeenCalledTimes(1);
  await act(async () => {
    finish(new Response(null, { status: 204 }));
  });
  expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
});

it.each(["skip", "save"])(
  "retries only the dismissal after a failed %s acknowledgement",
  async (action) => {
    saveDismissal.mockResolvedValueOnce(new Response(null, { status: 500 }));
    await launch();
    if (action === "save")
      fireEvent.click(screen.getByTestId("provider-card-ollama"));
    fireEvent.click(screen.getByTestId("provider-" + action));
    const dialog = await screen.findByTestId("app-confirm-dialog");
    expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: "Retry" }));
    });
    expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
    expect(saveDismissal).toHaveBeenCalledTimes(2);
    expect(dismissed).toBe(true);
    expect(
      fetchMock.mock.calls.filter(
        ([url, init]) => url === "/foxxycode/config" && init?.method === "PUT",
      ),
    ).toHaveLength(action === "save" ? 1 : 0);
  },
);

it("allows closing for this launch after a network error", async () => {
  saveDismissal.mockRejectedValueOnce(new TypeError("offline"));
  await launch();
  fireEvent.click(screen.getByTestId("provider-skip"));
  const dialog = await screen.findByTestId("app-confirm-dialog");
  await act(async () => {
    fireEvent.click(
      within(dialog).getByRole("button", { name: "Close for now" }),
    );
  });
  expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
  expect(dismissed).toBe(false);
  cleanup();
  await launch();
  expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
});

it("keeps a saved keyless provider closed on the next launch", async () => {
  await launch();
  fireEvent.click(screen.getByTestId("provider-card-ollama"));
  await act(async () => {
    fireEvent.click(screen.getByTestId("provider-save"));
  });
  expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
  expect(dismissed).toBe(true);
  cleanup();
  await launch();
  expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
});

it("keeps a configured alternative closed with clean browser storage", async () => {
  configured = true;
  await launch();
  expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
  expect(dismissed).toBe(false);
});

it("does not apply another home's dismissal in the same webview", async () => {
  history.replaceState(null, "", "/?embed=intellij");
  await launch();
  await act(async () => {
    fireEvent.click(screen.getByTestId("provider-skip"));
  });
  cleanup();

  // A new server can reuse the same address with a different FOXXYCODE_HOME.
  dismissed = false;
  document.cookie = "foxxycode_onboarding_dismissed=1; Path=/";
  localStorage.setItem("foxxycode_onboarding_dismissed:local", "1");
  await launch();
  expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
});

it("remembers a skip across ports in an editor iframe that blocks cookies", async () => {
  history.replaceState(null, "", "/?embed=vscode");
  const cookies = vi.spyOn(document, "cookie", "get").mockReturnValue("");
  try {
    await launch();
    await act(async () => {
      fireEvent.click(screen.getByTestId("provider-skip"));
    });
    cleanup();
    localStorage.clear();
    await launch();
    expect(screen.queryByTestId("provider-picker-dialog")).toBeNull();
  } finally {
    cookies.mockRestore();
  }
});
