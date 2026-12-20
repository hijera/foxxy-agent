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
import {
  readClientDraftSessions,
  upsertClientDraftSession,
} from "./sessions/draftSessions";
import {
  FOXXYCODE_WORKSPACE_DIR_COOKIE,
  FOXXYCODE_WORKTREE_COOKIE,
  readLastWorkspaceDir,
  readWorktreePref,
  writeLastWorkspaceDir,
} from "./chat/workspaceCookies";

vi.mock("./nav/NavRail", () => ({
  NavRail: (props: { onNewChat: () => void }) => (
    <button type="button" data-testid="new-chat" onClick={props.onNewChat}>
      New chat
    </button>
  ),
}));

vi.mock("./chat/ChatScreen", () => ({
  ChatScreen: (props: {
    sessionId?: string;
    workspaceCtx?: {
      path?: string;
      branch?: string;
      is_git_repo?: boolean;
    } | null;
    worktreePref?: boolean;
    onWorktreeToggle?: () => void;
    onWorkspacePickFolder?: (path: string) => void;
    onNewChatInWorkspace?: (path: string) => void;
    onWorkspacePickBranch?: (
      branch: string,
      worktree: boolean,
      ref?: string,
    ) => void;
    onSend: (text: string, files?: File[]) => void;
    onDraftChange: (text: string) => void;
    onPasteChipCaptured: (key: string, literal: string) => void;
    attachedFiles: File[];
    onAttachedFilesChange: (files: File[]) => void;
    draft: string;
    workspaceError?: string;
    startNotice?: string;
    onWorkspaceRefreshBranches?: () => Promise<{ status: string } | null>;
  }) => (
    <>
      <output
        data-testid="workspace-state"
        data-branch={props.workspaceCtx?.branch || ""}
        data-git={String(props.workspaceCtx?.is_git_repo === true)}
        data-worktree={String(props.worktreePref === true)}
        data-remote={(
          (props.workspaceCtx as { remote_branches?: string[] } | null)
            ?.remote_branches || []
        ).join(",")}
      >
        {props.sessionId || "home"}:{props.workspaceCtx?.path || ""}
      </output>
      <button
        type="button"
        data-testid="toggle-worktree"
        onClick={() => props.onWorktreeToggle?.()}
      >
        worktree
      </button>
      <button
        type="button"
        data-testid="pick-folder"
        onClick={() => props.onWorkspacePickFolder?.("/projects/picked")}
      >
        pick
      </button>
      <button
        onClick={() => props.onWorkspacePickFolder?.(props.workspaceCtx!.path!)}
      >
        confirm current folder
      </button>
      {props.onNewChatInWorkspace && (
        <button
          type="button"
          onClick={() => props.onNewChatInWorkspace?.(PICKED)}
        >
          New chat in folder
        </button>
      )}
      <button
        type="button"
        data-testid="pick-remote-branch"
        onClick={() =>
          props.onWorkspacePickBranch?.(
            "feat/fresh",
            true,
            "refs/remotes/origin/feat/fresh",
          )
        }
      >
        pick branch
      </button>
      {props.workspaceError && <p role="alert">{props.workspaceError}</p>}
      {props.startNotice && <p role="alert">{props.startNotice}</p>}
      <output data-testid="workspace-draft">{props.draft}</output>
      <output data-testid="workspace-files">
        {props.attachedFiles.map((file) => file.name).join(",")}
      </output>
      <button onClick={() => props.onDraftChange("second")}>type second</button>
      <button
        onClick={() => {
          props.onDraftChange("second @file.go:2-3");
          props.onPasteChipCaptured("file.go:2-3", "unsaved changes");
        }}
      >
        paste lines
      </button>
      <button onClick={() => props.onDraftChange("first")}>type first</button>
      <button
        onClick={() =>
          props.onAttachedFilesChange([new File(["reports"], "b.txt")])
        }
      >
        attach b
      </button>
      <button
        onClick={() => {
          props.onAttachedFilesChange([]);
          props.onSend(props.draft, props.attachedFiles);
        }}
      >
        resend
      </button>
      <button
        onClick={() => props.onSend("first", [new File(["notes"], "a.txt")])}
      >
        send with file
      </button>
      <button
        type="button"
        data-testid="send-workspace-draft"
        onClick={() => props.onSend("keep this draft")}
      >
        send
      </button>
      <button
        type="button"
        data-testid="refresh-branches"
        onClick={() => {
          void props.onWorkspaceRefreshBranches?.().then((outcome) => {
            document.body.dataset.refresh = outcome?.status ?? "none";
          });
        }}
      >
        refresh
      </button>
    </>
  ),
}));

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

function heldStream() {
  return new Response(new ReadableStream<Uint8Array>({ start: () => {} }), {
    headers: { "Content-Type": "text/event-stream" },
  });
}

const ACTIVE_WORKSPACE = "/projects/active";
const DEFAULT_WORKSPACE = "/projects/default";
const MAIN_CHECKOUT = "/projects/main";
/** The branch the folder is on right now, as git would say; a test switches it. */
let headBranch = "main";
const LINKED_WORKTREE = "/projects/main/.foxxycode/worktrees/feat-x";

const fetchMock = vi.fn(
  async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input);
    if (path === "/foxxycode/events") return heldStream();
    if (path === "/v1/models") return json({ data: [] });
    if (path.startsWith("/foxxycode/sessions?")) return json({ sessions: [] });
    if (path.startsWith("/foxxycode/sessions/sess_wt/messages")) {
      return json({
        session_id: "sess_wt",
        messages: [{ role: "user", content: "hello" }],
      });
    }
    if (path.startsWith("/foxxycode/workspace/context?path=")) {
      const picked = decodeURIComponent(
        path.slice("/foxxycode/workspace/context?path=".length),
      );
      if (picked === "/projects/gone") {
        return json({ error: { message: "folder not found" } }, 400);
      }
      return json({
        path: picked,
        name: picked.split("/").at(-1),
        is_git_repo: true,
        is_worktree: picked === LINKED_WORKTREE,
        repo_root: MAIN_CHECKOUT,
        branch: picked === LINKED_WORKTREE ? "feat/x" : headBranch,
      });
    }
    if (path.startsWith("/foxxycode/sessions/sess_active/messages")) {
      return json({
        session_id: "sess_active",
        messages: [{ role: "user", content: "hello" }],
      });
    }
    if (path === "/foxxycode/workspace/context") {
      const sid = new Headers(init?.headers).get("X-FoxxyCode-Session-ID");
      if (sid === "sess_wt") {
        return json({
          path: LINKED_WORKTREE,
          name: "feat-x",
          is_git_repo: true,
          is_worktree: true,
          repo_root: MAIN_CHECKOUT,
          branch: "feat/x",
        });
      }
      const selected =
        sid === "sess_active" ? ACTIVE_WORKSPACE : DEFAULT_WORKSPACE;
      return json({
        path: selected,
        name: selected.split("/").at(-1),
        is_git_repo: true,
        is_worktree: false,
        branch: headBranch,
      });
    }
    if (path.startsWith("/foxxycode/workspace/fetch")) {
      const query = path.includes("?path=")
        ? decodeURIComponent(path.slice(path.indexOf("?path=") + 6))
        : "";
      const sid = new Headers(init?.headers).get("X-FoxxyCode-Session-ID");
      const where =
        query || (sid === "sess_active" ? ACTIVE_WORKSPACE : DEFAULT_WORKSPACE);
      return json({
        path: where,
        name: where.split("/").at(-1),
        is_git_repo: true,
        is_worktree: false,
        branch: headBranch,
        remote_branches: ["feat/fresh"],
        fetch: { status: "ok", remotes: ["origin"] },
      });
    }
    if (path === "/foxxycode/config") return json({});
    if (path.startsWith("/foxxycode/slash-commands"))
      return json({ items: [] });
    return json({}, 404);
  },
);

function clearCookies() {
  for (const name of [
    FOXXYCODE_WORKSPACE_DIR_COOKIE,
    FOXXYCODE_WORKTREE_COOKIE,
  ]) {
    document.cookie = `${name}=; Path=/; Max-Age=0`;
  }
}

beforeEach(() => {
  clearCookies();
  headBranch = "main";
  initLocale("en");
  localStorage.clear();
  history.replaceState(null, "", "/#/s/sess_active");
  fetchMock.mockClear();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  cleanup();
  clearCookies();
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});

const PICKED = "/projects/picked";

function mountApp() {
  return render(
    <ConfirmProvider>
      <App />
    </ConfirmProvider>,
  );
}

const state = () => screen.getByTestId("workspace-state");

function deferred() {
  let release!: () => void;
  const promise = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { promise, release };
}

async function openDesktopFolderPicker() {
  history.replaceState(null, "", "/?desktop=1#/s/sess_active");
  localStorage.setItem("foxxycode.tourSeen", "1");
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  fireEvent.click(screen.getByText("New chat in folder"));
}

test("a desktop folder choice opens a new chat without moving the previous session", async () => {
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).startsWith("/foxxycode/workspace/context?path=")) {
        await held;
        return json({ path: PICKED, is_git_repo: true, branch: "new-main" });
      }
      return fetchMock(input, init);
    },
  );
  await openDesktopFolderPicker();
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  expect(state()).toHaveAttribute("data-git", "false");
  expect(state()).toHaveAttribute("data-branch", "");
  await act(async () => release());
  await waitFor(() =>
    expect(state()).toHaveAttribute("data-branch", "new-main"),
  );
  expect(state()).toHaveAttribute("data-git", "true");
  expect(readLastWorkspaceDir()).toBe(PICKED);
  expect(
    fetchMock.mock.calls.some(([input]) =>
      String(input).includes("/sessions/sess_active/workspace"),
    ),
  ).toBe(false);
});

test("a missing desktop pick warns and forgets the unavailable path before sending", async () => {
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).startsWith("/foxxycode/workspace/context?path=")) {
        return json({ error: { message: "folder not found" } }, 400);
      }
      return fetchMock(input, init);
    },
  );
  await openDesktopFolderPicker();
  expect(await screen.findByRole("alert")).toHaveTextContent(PICKED);
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  expect(readLastWorkspaceDir()).toBe("");
  fireEvent.click(screen.getByTestId("send-workspace-draft"));
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(([url]) => String(url) === "/v1/responses"),
    ).toBe(true),
  );
  expect(
    fetchMock.mock.calls.some(([url]) => String(url).endsWith("/workspace")),
  ).toBe(false);
});

test("a missing folder during the first send cannot redirect the prompt to the default", async () => {
  const info = deferred();
  const preview = deferred();
  const request = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === "/foxxycode/info") await info.promise;
      if (url.startsWith("/foxxycode/workspace/context?path=")) {
        await preview.promise;
        return json({ error: { message: "folder not found" } }, 400);
      }
      if (url.endsWith("/workspace")) {
        return json({ error: { message: "folder not found" } }, 400);
      }
      return fetchMock(input, init);
    },
  );
  vi.stubGlobal("fetch", request);
  await openDesktopFolderPicker();
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  fireEvent.click(screen.getByTestId("send-workspace-draft"));
  await act(async () => preview.release());
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  await act(async () => info.release());
  expect(request.mock.calls.some(([url]) => url === "/v1/responses")).toBe(
    false,
  );
  expect(screen.getByTestId("workspace-draft")).toHaveTextContent(
    "keep this draft",
  );
  expect(screen.getByRole("alert")).toHaveTextContent(PICKED);
});

function navigateTo(hash: string) {
  act(() => {
    history.replaceState(null, "", hash);
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
}

async function openHome(path = ACTIVE_WORKSPACE) {
  history.replaceState(null, "", "/?desktop=1#/");
  localStorage.setItem("foxxycode.tourSeen", "1");
  if (path !== DEFAULT_WORKSPACE) writeLastWorkspaceDir(path);
  mountApp();
  await waitFor(() => expect(state().textContent).toBe(`home:${path}`));
}

test.each(["info", "workspace", "file read", "responses"])(
  "a first send interrupted during %s keeps its draft and files out of the next folder",
  async (stage) => {
    const gate = deferred();
    const started = deferred();
    if (stage === "file read") {
      vi.stubGlobal(
        "FileReader",
        class {
          onerror?: () => void;
          readAsDataURL() {
            started.release();
            void gate.promise.then(() => this.onerror?.());
          }
        },
      );
    }
    const request = vi.fn(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (stage === "info" && url === "/foxxycode/info") {
          started.release();
          await gate.promise;
        }
        if (url.endsWith("/workspace") && stage !== "workspace") {
          return json({
            path: ACTIVE_WORKSPACE,
            is_git_repo: true,
            branch: "main",
          });
        }
        if (url.endsWith("/workspace") || url === "/v1/responses") {
          started.release();
          await gate.promise;
          return json({ error: { message: "first folder refused" } }, 400);
        }
        return fetchMock(input, init);
      },
    );
    vi.stubGlobal("fetch", request);
    await openHome();
    fireEvent.click(screen.getByText("send with file"));
    await act(async () => started.promise);
    fireEvent.click(
      stage === "info"
        ? screen.getByTestId("pick-folder")
        : screen.getByText("New chat in folder"),
    );
    await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
    fireEvent.click(screen.getByText("type second"));
    await act(async () => gate.release());
    expect(screen.getByTestId("workspace-draft").textContent).toBe("second");
    expect(screen.getByTestId("workspace-files")).toBeEmptyDOMElement();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      request.mock.calls.filter(([url]) => url === "/v1/responses"),
    ).toHaveLength(stage === "responses" ? 1 : 0);
    const [saved] = readClientDraftSessions();
    expect(saved?.draftText).toBe("first");
    navigateTo(`#/draft/${saved!.localId}`);
    await waitFor(() =>
      expect(state().textContent).toBe(`home:${ACTIVE_WORKSPACE}`),
    );
    expect(screen.getByTestId("workspace-draft").textContent).toBe("first");
    expect(screen.getByTestId("workspace-files")).toHaveTextContent("a.txt");
    if (stage === "workspace") {
      expect(screen.getByRole("alert")).toHaveTextContent(
        "first folder refused",
      );
    }
    fireEvent.click(screen.getByTestId("new-chat"));
    expect(screen.getByTestId("workspace-files")).toBeEmptyDOMElement();
    expect(screen.queryByRole("alert")).toBeNull();
  },
);

test.each([true, false])(
  "a refused retry restores only its own file (other draft has a file: %s)",
  async (withOtherFile) => {
    const gate = deferred();
    const started = deferred();
    let attempts = 0;
    const sent: string[] = [];
    vi.stubGlobal(
      "fetch",
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.endsWith("/workspace")) {
          if (++attempts === 1) {
            started.release();
            await gate.promise;
            return json({ error: { message: "refused" } }, 400);
          }
          return json({
            path: ACTIVE_WORKSPACE,
            branch: "main",
            is_git_repo: true,
          });
        }
        if (url === "/v1/responses") {
          const body = JSON.parse(String(init?.body));
          sent.push(...body.inline_files.map((f: { name: string }) => f.name));
          return json({ error: { message: "retry refused" } }, 400);
        }
        return fetchMock(input, init);
      },
    );
    await openHome();
    fireEvent.click(screen.getByText("send with file"));
    await act(async () => started.promise);
    fireEvent.click(screen.getByText("New chat in folder"));
    await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
    if (withOtherFile) fireEvent.click(screen.getByText("attach b"));
    await act(async () => gate.release());
    const [saved] = readClientDraftSessions();
    navigateTo(`#/draft/${saved!.localId}`);
    expect(screen.getByTestId("workspace-files").textContent).toBe("a.txt");
    fireEvent.click(screen.getByText("resend"));
    await waitFor(() => expect(sent).toEqual(["a.txt"]));
    await waitFor(() =>
      expect(screen.getByTestId("workspace-draft").textContent).toBe("first"),
    );
    expect(screen.getByTestId("workspace-files").textContent).toBe("a.txt");
    navigateTo("#/");
    await waitFor(() =>
      expect(screen.getByTestId("workspace-files").textContent).toBe(
        withOtherFile ? "b.txt" : "",
      ),
    );
  },
);

test.each(["first", "earlier text"])(
  "a saved draft interrupted during the mode read reuses its row (saved as %s)",
  async (stored) => {
    const gate = deferred();
    vi.stubGlobal(
      "fetch",
      async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/foxxycode/info") await gate.promise;
        return fetchMock(input, init);
      },
    );
    const localId = "draft_original";
    upsertClientDraftSession({
      localId,
      draftText: stored,
      updatedAt: new Date().toISOString(),
    });
    history.replaceState(null, "", "/#/draft/" + localId);
    mountApp();
    await waitFor(() =>
      expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
    );
    fireEvent.click(screen.getByText("type first"));
    fireEvent.click(screen.getByText("send with file"));
    fireEvent.click(screen.getByTestId("pick-folder"));
    fireEvent.click(screen.getByText("type second"));
    fireEvent.click(screen.getByText("attach b"));
    await act(async () => gate.release());
    expect(readClientDraftSessions()).toEqual([
      expect.objectContaining({ localId, draftText: "first" }),
    ]);
    expect(state().textContent).toBe(`home:${PICKED}`);
    expect(screen.getByTestId("workspace-draft").textContent).toBe("second");
    expect(screen.getByTestId("workspace-files").textContent).toBe("b.txt");
    fireEvent.click(screen.getByTestId("new-chat"));
    expect(
      readClientDraftSessions()
        .map((row) => row.draftText)
        .sort(),
    ).toEqual(["first", "second"]);
    navigateTo("#/draft/" + localId);
    expect(screen.getByTestId("workspace-files").textContent).toBe("a.txt");
  },
);

test("a workspace refusal keeps follow-up text, pasted lines and files in the same chat", async () => {
  const gate = deferred();
  const started = deferred();
  const retries: unknown[] = [];
  let refused = false;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/workspace")) {
        if (refused) return json({ path: ACTIVE_WORKSPACE });
        started.release();
        await gate.promise;
        refused = true;
        return json({ error: { message: "refused" } }, 400);
      }
      if (url === "/v1/responses") {
        retries.push(JSON.parse(String(init?.body)));
        return heldStream();
      }
      return fetchMock(input, init);
    },
  );
  await openHome();
  fireEvent.click(screen.getByText("send with file"));
  await act(async () => started.promise);
  fireEvent.click(screen.getByText("paste lines"));
  fireEvent.click(screen.getByText("attach b"));
  await act(async () => gate.release());
  expect(screen.getByTestId("workspace-draft").textContent).toBe(
    "first\n\nsecond @file.go:2-3",
  );
  expect(screen.getByTestId("workspace-files").textContent).toBe("a.txt,b.txt");
  fireEvent.click(screen.getByText("resend"));
  await waitFor(() => expect(retries).toHaveLength(1));
  expect(retries[0]).toMatchObject({
    attachments: [
      {
        path: "file.go",
        source: { startLine: 2, endLine: 3, literal: "unsaved changes" },
      },
    ],
  });
});

test("a recovered default folder keeps its selected branch during preview and on retry", async () => {
  const gate = deferred();
  const preview = deferred();
  const posts: unknown[] = [];
  let holdPreview = false;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === "/foxxycode/info") await gate.promise;
      if (url === "/foxxycode/workspace/context" && holdPreview)
        await preview.promise;
      if (url.endsWith("/workspace")) {
        posts.push(JSON.parse(String(init?.body)));
        return json({
          path: DEFAULT_WORKSPACE,
          branch: "feat/fresh",
          is_git_repo: true,
        });
      }
      if (url === "/v1/responses") return heldStream();
      return fetchMock(input, init);
    },
  );
  await openHome(DEFAULT_WORKSPACE);
  fireEvent.click(screen.getByTestId("pick-remote-branch"));
  fireEvent.click(screen.getByText("send with file"));
  fireEvent.click(screen.getByTestId("pick-folder"));
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  await act(async () => gate.release());
  const [saved] = readClientDraftSessions();
  holdPreview = true;
  navigateTo(`#/draft/${saved!.localId}`);
  const loading = state().textContent;
  await act(async () => preview.release());
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  await act(async () =>
    fireEvent.click(screen.getByText("confirm current folder")),
  );
  const branch = state().getAttribute("data-branch");
  fireEvent.click(screen.getByText("resend"));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect({ loading, branch, posts }).toEqual({
    loading: `home:${DEFAULT_WORKSPACE}`,
    branch: "feat/fresh",
    posts: [
      { branch: "refs/remotes/origin/feat/fresh", worktree: true, vcs: "git" },
    ],
  });
});

test("revisiting the pending session after a new chat cannot return its files to that chat", async () => {
  const gate = deferred();
  const started = deferred();
  let sid = "";
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/workspace")) {
        sid = new Headers(init?.headers).get("X-FoxxyCode-Session-ID")!;
        started.release();
        await gate.promise;
        return json({ error: { message: "refused" } }, 400);
      }
      if (sid && url.startsWith(`/foxxycode/sessions/${sid}/messages`))
        return json({ session_id: sid, messages: [] });
      return fetchMock(input, init);
    },
  );
  await openHome();
  fireEvent.click(screen.getByText("send with file"));
  await act(async () => started.promise);
  fireEvent.click(screen.getByText("New chat in folder"));
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  fireEvent.click(screen.getByText("attach b"));
  navigateTo("#/s/" + sid);
  await waitFor(() => expect(state().textContent).toContain(sid));
  await act(async () => gate.release());
  expect(state().textContent).toBe(`home:${PICKED}`);
  expect(screen.getByTestId("workspace-files").textContent).toBe("b.txt");
  expect(screen.getByTestId("workspace-draft")).toBeEmptyDOMElement();
  expect(readClientDraftSessions().map((row) => row.draftText)).toEqual([
    "first",
  ]);
});

test.each([PICKED, DEFAULT_WORKSPACE])(
  "confirming %s during the mode read keeps the first send",
  async (path) => {
    const info = deferred();
    const paths: string[] = [];
    let sends = 0;
    vi.stubGlobal(
      "fetch",
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url === "/foxxycode/info") await info.promise;
        if (url.endsWith("/workspace")) {
          const { path } = JSON.parse(String(init?.body)) as { path: string };
          paths.push(path);
          return json({ path, is_git_repo: true, branch: "main" });
        }
        if (url === "/v1/responses") {
          sends++;
          return heldStream();
        }
        return fetchMock(input, init);
      },
    );
    if (path === PICKED) {
      await openDesktopFolderPicker();
    } else {
      history.replaceState(null, "", "/#/");
      mountApp();
    }
    await waitFor(() => expect(state().textContent).toBe(`home:${path}`));
    fireEvent.click(screen.getByTestId("send-workspace-draft"));
    fireEvent.click(screen.getByText("confirm current folder"));
    await act(async () => info.release());
    await waitFor(() => expect(sends).toBe(1));
    expect(paths).toEqual(path === PICKED ? [PICKED] : []);
  },
);

test("a late workspace response cannot replace or clear the next chat's pick", async () => {
  const first = deferred();
  const paths: string[] = [];
  let sends = 0;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/workspace")) {
        const { path } = JSON.parse(String(init?.body)) as { path: string };
        paths.push(path);
        if (path === ACTIVE_WORKSPACE) await first.promise;
        return json({ path, is_git_repo: true, branch: "main" });
      }
      if (url === "/v1/responses") {
        sends++;
        return heldStream();
      }
      return fetchMock(input, init);
    },
  );
  history.replaceState(null, "", "/?desktop=1#/");
  localStorage.setItem("foxxycode.tourSeen", "1");
  writeLastWorkspaceDir(ACTIVE_WORKSPACE);
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${ACTIVE_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("send-workspace-draft"));
  await waitFor(() => expect(paths).toEqual([ACTIVE_WORKSPACE]));
  headBranch = "reports";
  fireEvent.click(screen.getByText("New chat in folder"));
  await waitFor(() => {
    expect(state().textContent).toBe(`home:${PICKED}`);
    expect(state()).toHaveAttribute("data-branch", "reports");
  });
  await act(async () => first.release());
  await waitFor(() => expect(sends).toBe(1));
  expect(state().textContent).toBe(`home:${PICKED}`);
  expect(state()).toHaveAttribute("data-branch", "reports");
  fireEvent.click(screen.getByTestId("send-workspace-draft"));
  await waitFor(() => expect(sends).toBe(2));
  expect(paths).toEqual([ACTIVE_WORKSPACE, PICKED]);
});

// The start screen opens on the folder last picked in this browser, not on the
// folder of the chat just left: what a new chat keeps is the operator's pick.
test("a new chat starts in the folder last picked in this browser, not the chat's", async () => {
  writeLastWorkspaceDir(PICKED);
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("new-chat"));
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  // Never posted to the chat being left.
  expect(
    fetchMock.mock.calls.some(
      ([input, init]) =>
        String(input).includes("/workspace") &&
        (init as RequestInit | undefined)?.method === "POST",
    ),
  ).toBe(false);
});

fetchMock.mockClear();
test("with no folder picked in this browser a new chat starts in the server's default", async () => {
  history.replaceState(null, "", "/#/s/sess_wt");
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_wt:${LINKED_WORKTREE}`),
  );
  // The chat's linked worktree is its own: the next chat does not inherit it.
  fireEvent.click(screen.getByTestId("new-chat"));
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
});

// The start screen names the branch the folder is on now: one switched with
// git switch in a terminal since the last chat shows when a new chat starts,
// and again when the page gets the focus back.
test("the start screen shows the branch the folder is on now", async () => {
  mountApp();
  await waitFor(() => expect(state().getAttribute("data-branch")).toBe("main"));
  headBranch = "feat/switched";
  fireEvent.click(screen.getByTestId("new-chat"));
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  await waitFor(() =>
    expect(state().getAttribute("data-branch")).toBe("feat/switched"),
  );
  headBranch = "fix/later";
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
  });
  await waitFor(() =>
    expect(state().getAttribute("data-branch")).toBe("fix/later"),
  );
  expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`);
});

// The folder picked and the worktree checkbox are this browser's: they hold
// across chats and reloads, the checkbox for every folder.
test("the folder picked and the worktree checkbox are remembered in this browser", async () => {
  history.replaceState(null, "", "/");
  const first = mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("pick-folder"));
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  expect(readLastWorkspaceDir()).toBe(PICKED);
  fireEvent.click(screen.getByTestId("toggle-worktree"));
  expect(state().getAttribute("data-worktree")).toBe("true");
  expect(readWorktreePref()).toBe(true);
  // Into a chat and back.
  await act(async () => {
    history.replaceState(null, "", "/#/s/sess_active");
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("new-chat"));
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  expect(state().getAttribute("data-worktree")).toBe("true");
  // A reload of the page keeps both.
  first.unmount();
  history.replaceState(null, "", "/");
  mountApp();
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  expect(state().getAttribute("data-worktree")).toBe("true");
});

// A folder picked once and gone since: the start screen falls back to the
// server's default and forgets it.
test("a remembered folder that is gone falls back to the server's default", async () => {
  writeLastWorkspaceDir("/projects/gone");
  history.replaceState(null, "", "/");
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  expect(readLastWorkspaceDir()).toBe("");
});

const fetchCalls = () =>
  fetchMock.mock.calls.filter(([input]) =>
    String(input).startsWith("/foxxycode/workspace/fetch"),
  );

// Before a session exists the branch list belongs to the folder the new chat
// picked: the refresh is asked for that folder, and a branch already picked
// there stays the choice over the folder's own.
test("a new chat refreshes the branches of the folder it picked", async () => {
  writeLastWorkspaceDir(PICKED);
  history.replaceState(null, "", "/");
  mountApp();
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));
  fireEvent.click(screen.getByTestId("pick-remote-branch"));
  await waitFor(() =>
    expect(state().getAttribute("data-branch")).toBe("feat/fresh"),
  );

  fireEvent.click(screen.getByTestId("refresh-branches"));
  await waitFor(() => expect(document.body.dataset.refresh).toBe("ok"));

  const calls = fetchCalls();
  expect(calls).toHaveLength(1);
  const [input, init] = calls[0]!;
  expect(String(input)).toBe(
    "/foxxycode/workspace/fetch?path=" + encodeURIComponent(PICKED),
  );
  expect((init as RequestInit).method).toBe("POST");
  expect(
    new Headers((init as RequestInit).headers).get("X-FoxxyCode-Session-ID"),
  ).toBeNull();
  expect(state().getAttribute("data-remote")).toBe("feat/fresh");
  expect(state().getAttribute("data-branch")).toBe("feat/fresh");
  expect(state().textContent).toBe(`home:${PICKED}`);
  delete document.body.dataset.refresh;
});

test("a session's branch list is refreshed for the session's folder", async () => {
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("refresh-branches"));
  await waitFor(() => expect(document.body.dataset.refresh).toBe("ok"));
  const [input, init] = fetchCalls()[0]!;
  expect(String(input)).toBe("/foxxycode/workspace/fetch");
  expect(
    new Headers((init as RequestInit).headers).get("X-FoxxyCode-Session-ID"),
  ).toBe("sess_active");
  expect(state().getAttribute("data-remote")).toBe("feat/fresh");
  delete document.body.dataset.refresh;
});

test("a refresh the server refuses is reported as failed", async () => {
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  fetchMock.mockImplementationOnce(async () =>
    json({ error: { message: "boom" } }, 500),
  );
  fireEvent.click(screen.getByTestId("refresh-branches"));
  await waitFor(() => expect(document.body.dataset.refresh).toBe("failed"));
  delete document.body.dataset.refresh;
});

// The start screen reads its folder again when the page gets the focus back.
// A read that lands while the fetch runs saw the refs from before it: the
// context the fetch answers with is the fresh one and is what the list shows,
// whether that read answers before the fetch or after it.
test("a context read during the refresh does not hide the fetched branches", async () => {
  writeLastWorkspaceDir(PICKED);
  history.replaceState(null, "", "/");
  mountApp();
  await waitFor(() => expect(state().textContent).toBe(`home:${PICKED}`));

  let releaseFetch: () => void = () => {};
  const held = new Promise<void>((resolve) => {
    releaseFetch = resolve;
  });
  let releaseRead: () => void = () => {};
  const readHeld = new Promise<void>((resolve) => {
    releaseRead = resolve;
  });
  const passthrough = fetchMock.getMockImplementation()!;
  let reads = 0;
  fetchMock.mockImplementation(async (input, init) => {
    const path = String(input);
    if (path.startsWith("/foxxycode/workspace/fetch")) {
      await held;
    }
    if (path.startsWith("/foxxycode/workspace/context?path=")) {
      reads += 1;
      // The second read answers only after the fetch did.
      if (reads === 2) {
        await readHeld;
      }
    }
    return passthrough(input, init);
  });

  fireEvent.click(screen.getByTestId("refresh-branches"));
  // A read that answers before the fetch.
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
  });
  await waitFor(() => expect(reads).toBe(1));
  // A read that is still out when the fetch answers.
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
  });
  await act(async () => {
    releaseFetch();
  });
  await waitFor(() => expect(document.body.dataset.refresh).toBe("ok"));
  expect(state().getAttribute("data-remote")).toBe("feat/fresh");
  await act(async () => {
    releaseRead();
  });
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(state().getAttribute("data-remote")).toBe("feat/fresh");
  fetchMock.mockImplementation(passthrough);
  delete document.body.dataset.refresh;
});

test("a vanished remote branch keeps the first prompt in the composer", async () => {
  history.replaceState(null, "", "/#/");
  let branchAttempts = 0;
  const request = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith("/workspace") && init?.method === "POST") {
        const body = JSON.parse(String(init.body)) as { path?: string };
        if (body.path) return json({ path: body.path, branch: "main" });
        branchAttempts += 1;
        if (branchAttempts === 1) {
          return json({ error: { message: "no remote branch" } }, 409);
        }
        return json({ path: PICKED, branch: "feat/fresh", is_worktree: true });
      }
      return fetchMock(input, init);
    },
  );
  vi.stubGlobal("fetch", request);
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`home:${DEFAULT_WORKSPACE}`),
  );
  fireEvent.click(screen.getByTestId("pick-folder"));
  await waitFor(() => expect(state().textContent).toBe("home:" + PICKED));
  fireEvent.click(screen.getByTestId("pick-remote-branch"));
  expect(state().getAttribute("data-branch")).toBe("feat/fresh");
  fireEvent.click(screen.getByTestId("send-workspace-draft"));

  await waitFor(() => {
    expect(screen.getByRole("alert").textContent).toContain("no remote branch");
    expect(state().getAttribute("data-branch")).toBe("feat/fresh");
    expect(screen.getByTestId("workspace-draft").textContent).toBe(
      "keep this draft",
    );
  });
  const switchCall = request.mock.calls.find(
    ([url, init]) =>
      String(url).endsWith("/workspace") &&
      String(init?.body).includes('"branch"'),
  );
  expect(JSON.parse(String(switchCall?.[1]?.body))).toMatchObject({
    branch: "refs/remotes/origin/feat/fresh",
    worktree: true,
  });
  expect(
    request.mock.calls.some(([url]) => String(url) === "/v1/responses"),
  ).toBe(false);
  expect(
    request.mock.calls.some(
      ([url, init]) =>
        String(url).match(/^\/foxxycode\/sessions\/sess_[^/]+$/) &&
        init?.method === "DELETE",
    ),
  ).toBe(true);

  fireEvent.click(screen.getByTestId("send-workspace-draft"));
  await waitFor(() =>
    expect(
      request.mock.calls.some(([url]) => String(url) === "/v1/responses"),
    ).toBe(true),
  );
  const retrySwitch = request.mock.calls.filter(
    ([url, init]) =>
      String(url).endsWith("/workspace") &&
      String(init?.body).includes('"branch"'),
  );
  expect(JSON.parse(String(retrySwitch.at(-1)?.[1]?.body))).toMatchObject({
    branch: "refs/remotes/origin/feat/fresh",
    worktree: true,
  });
});

// The branch list stays pickable while its fetch runs. A branch picked then is
// the newer choice: the context the fetch read may be from before the
// checkout, and must not put the old branch back on the plate when it lands.
test("a branch picked while the remotes are fetched stays the choice", async () => {
  mountApp();
  await waitFor(() =>
    expect(state().textContent).toBe(`sess_active:${ACTIVE_WORKSPACE}`),
  );
  let releaseFetch: () => void = () => {};
  const held = new Promise<void>((resolve) => {
    releaseFetch = resolve;
  });
  const passthrough = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation(async (input, init) => {
    const path = String(input);
    if (path.startsWith("/foxxycode/workspace/fetch")) {
      // Read before the checkout, answered after it.
      const answer = await passthrough(input, init);
      await held;
      return answer;
    }
    if (path === "/foxxycode/sessions/sess_active/workspace") {
      headBranch = "feat/fresh";
      return json({
        path: ACTIVE_WORKSPACE,
        name: "active",
        is_git_repo: true,
        is_worktree: false,
        branch: "feat/fresh",
      });
    }
    return passthrough(input, init);
  });

  fireEvent.click(screen.getByTestId("refresh-branches"));
  await waitFor(() => expect(fetchCalls()).toHaveLength(1));
  fireEvent.click(screen.getByTestId("pick-remote-branch"));
  await waitFor(() =>
    expect(state().getAttribute("data-branch")).toBe("feat/fresh"),
  );
  await act(async () => {
    releaseFetch();
  });
  await waitFor(() => expect(document.body.dataset.refresh).toBeTruthy());
  expect(state().getAttribute("data-branch")).toBe("feat/fresh");
  fetchMock.mockImplementation(passthrough);
  delete document.body.dataset.refresh;
});
