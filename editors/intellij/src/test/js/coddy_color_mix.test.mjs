import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import { activate, restrictCoddyWorkspaceProjects, transformCoddyColorMix } from "../../main/resources/coddy-ui-compat/main.js";

test("two restored Coddy panels use their own project despite a shared last folder", async () => {
  const script = readFileSync(new URL("../../main/resources/coddy-workspace.js", import.meta.url), "utf8");
  let cookies = "";
  class Document {
    get cookie() { return cookies; }
    set cookie(value) { cookies = value; }
  }
  function panel(path) {
    const document = new Document();
    const window = { fetch: async () => Response.json({ path }) };
    const env = { document, Document, window, Response, URLSearchParams, location: { search: "?embed=intellij" } };
    runInNewContext(script, env)(path);
    return () => JSON.parse(decodeURIComponent(document.cookie.split("coddy_workspace_dir=")[1].split(";")[0]));
  }
  const a = panel("D:/Delta");
  const b = panel("D:/Echo + ветка");
  assert.equal(b().local, "D:/Echo + ветка");
  const dirs = { local: "C:/Users/previous", "remote:example": "/remote" };
  cookies = "lang=en; coddy_workspace_dir=" + encodeURIComponent(JSON.stringify(dirs));
  assert.deepEqual(a(), { ...dirs, local: "D:/Delta" });
  assert.deepEqual(b(), { ...dirs, local: "D:/Echo + ветка" });
  assert.equal(new Document().cookie, cookies);
});

test("Coddy home uses the IDE folder on each visit, preserving shared cookies and session contexts", async () => {
  const script = readFileSync(new URL("../../main/resources/coddy-workspace.js", import.meta.url), "utf8");
  const dirs = { local: "C:\\Users\\example", "remote:example": "/remote" };
  let cookies = "lang=en; coddy_workspace_dir=" + encodeURIComponent(JSON.stringify(dirs));
  class Document {
    get cookie() { return cookies; }
    set cookie(value) { cookies = value; }
  }
  const document = new Document();
  const context = { path: "D:\\Demo", repo_root: "D:\\Main", is_worktree: true };
  const requests = [];
  const window = { fetch: async (url) => {
    requests.push(url);
    return context.path ? Response.json(context) : new Response(null, { status: 400 });
  } };
  const env = { window, document, Document, Response, URLSearchParams, location: { search: "" } };
  const shared = cookies;
  const originalFetch = window.fetch;
  runInNewContext(script, env)(context.path);
  assert.equal(document.cookie, shared);
  assert.equal(window.fetch, originalFetch);
  env.location.search = "?embed=intellij";
  runInNewContext(script, env)(context.path);
  runInNewContext(script, env)(context.path);
  assert.equal(cookies, shared);
  assert.equal(document.cookie, "lang=en; coddy_workspace_dir=" + encodeURIComponent(JSON.stringify({ ...dirs, local: context.path })));
  const url = "/coddy/workspace/context";
  const lookup = url + "?path=" + encodeURIComponent(context.path);
  assert.equal((await (await window.fetch(url)).json()).repo_root, context.path);
  assert.equal(requests[0], lookup);
  assert.equal((await (await window.fetch(lookup)).json()).repo_root, context.path);
  assert.deepEqual(await (await window.fetch(url, { headers: { "X-Coddy-Session-ID": "s" } })).json(), context);
  assert.deepEqual(await (await window.fetch(url + "?path=explicit")).json(), context);
  assert.deepEqual(await (await window.fetch("https://remote" + url)).json(), context);
  assert.equal((await (await window.fetch(url)).json()).repo_root, context.path);
  context.is_worktree = false;
  assert.deepEqual(await (await window.fetch(url)).json(), context);
  context.path = "";
  assert.equal((await window.fetch(lookup)).status, 404);
  assert.equal((await window.fetch(url + "?path=explicit")).status, 400);
  document.cookie = "lang=ru";
  assert.equal(cookies, "lang=ru");
});

test("keeps a stylesheet without color-mix unchanged", () => {
  const css = ":root{--text:#fff}.card{color:var(--text)}";
  assert.equal(transformCoddyColorMix(css), css);
});

test("inlines a literal mix that is identical across themes", () => {
  const css = ".card{color:color-mix(in srgb,#000000 50%,#ffffff)}";
  assert.equal(transformCoddyColorMix(css), ".card{color:#808080}");
});

test("emits per-theme values for variable colors", () => {
  const css = `:root,[data-theme=dark]{--text:#ffffff;--blend:transparent}[data-theme=light]{--text:#18181b;--blend:#ffffff}.card{color:color-mix(in srgb,var(--text) 50%,var(--blend))}`;
  const out = transformCoddyColorMix(css);
  assert.doesNotMatch(out, /color-mix\(/);
  const variable = out.match(/var\((--foxxycode-cmix-[a-z0-9]+)\)/)?.[1];
  assert.ok(variable);
  assert.match(out, new RegExp(`\\[data-theme="dark"\\]\\{${variable}:rgba\\(255, 255, 255, 0\\.5\\)\\}`));
  assert.match(out, new RegExp(`\\[data-theme="light"\\]\\{${variable}:#8c8c8d\\}`));
});

test("normalizes alpha when percentages sum below one hundred", () => {
  const css = ".card{color:color-mix(in srgb,#ffffff 30%,#000000 30%)}";
  assert.equal(transformCoddyColorMix(css), ".card{color:rgba(128, 128, 128, 0.6)}");
});

test("resolves a variable whose value is another mix", () => {
  const css = `:root,[data-theme=dark]{--text:#fff;--mixed:color-mix(in srgb,var(--text) 50%,transparent)}.card{color:var(--mixed)}`;
  const out = transformCoddyColorMix(css);
  assert.match(out, /rgba\(255, 255, 255, 0\.5\)/);
  assert.doesNotMatch(out, /color-mix\(/);
});

test("leaves an unknown future syntax in place", () => {
  const css = ".card{color:color-mix(in oklch,red,blue)}";
  assert.equal(transformCoddyColorMix(css), css);
});

test("keeps only the current project and disables folder picking", () => {
  const removed = [];
  const row = (name) => ({
    dataset: { testid: `workspace-recent-row-${name}` },
    title: `/work/${name}`,
    getAttribute(name) { return this[name] ?? null; },
    remove() { removed.push(name); },
  });
  const current = row("current-project");
  const other = row("other-project");
  const openFolder = { remove: () => removed.push("open-folder") };
  const modal = { remove: () => removed.push("modal") };
  const chip = {
    style: {},
    title: "/work/current-project",
    disabled: undefined,
    setAttribute(name, value) { this[name] = value; },
    getAttribute(name) { return this[name] ?? null; },
    addEventListener() {},
    querySelector: () => ({ textContent: "current-project" }),
  };
  const root = {
    querySelector(selector) {
      if (selector === '[data-testid="composer-workspace-chip"]') return chip;
      if (selector === '[data-testid="workspace-open-folder"]') return openFolder;
      if (selector === ".workspace-modal") return modal;
      throw new Error(selector);
    },
    querySelectorAll: () => [current, other],
  };
  restrictCoddyWorkspaceProjects(root);
  assert.equal(chip.disabled, true);
  assert.equal(chip["aria-disabled"], "true");
  assert.equal(chip.tabindex, "-1");
  assert.deepEqual(removed, ["other-project", "open-folder", "modal"]);
});

test("only the embedded page observes and restricts workspace selection", async () => {
  const dataset = {};
  let observations = 0;
  globalThis.document = {
    documentElement: { dataset },
    location: { search: "?theme=dark" },
    querySelector: () => null,
  };
  globalThis.MutationObserver = class {
    observe() { observations++; }
  };
  try {
    activate();
    assert.equal(observations, 0);
    assert.equal(dataset.foxxycodeIntellij, undefined);
    document.location.search += "&embed=intellij";
    activate();
    await Promise.resolve();
    assert.equal(observations, 1);
    assert.equal(dataset.foxxycodeIntellij, "true");
  } finally {
    delete globalThis.MutationObserver;
    delete globalThis.document;
  }
});
