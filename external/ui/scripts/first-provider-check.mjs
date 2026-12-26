// Run from external/ui after building with http,ui and installing Playwright:
//   npm i --no-save playwright && npx playwright install chromium
//   npm run check:first-provider
// Each case writes real settings, so always start a private, empty server.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { after, before, test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const { chromium } = createRequire(import.meta.url)("playwright");
const bin = resolve(
  process.env.FOXXYCODE_BIN ||
    fileURLToPath(new URL("../../../build/foxxycode", import.meta.url)),
);
const key = "test-provider-key";
const model = "first-run-model";
let browser;
before(async () => {
  browser = await chromium.launch({
    executablePath: process.env.FOXXYCODE_BROWSER_PATH || undefined,
  });
});
after(async () => browser?.close());

async function listen(server) {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  return server.address().port;
}

async function startAgent(t, retries = 2) {
  const home = await mkdtemp(join(tmpdir(), "foxxy-first-provider-"));
  const probe = createServer();
  const port = await listen(probe);
  await new Promise((resolve) => probe.close(resolve));
  const origin = "http://127.0.0.1:" + port;
  const env = { ...process.env, HOME: home, USERPROFILE: home };
  for (const k of Object.keys(env)) {
    if (/^(FOXXYCODE_|OPENAI_)|_API_KEY$/i.test(k)) delete env[k];
  }
  // Keep the entire check local, including any early probe of a preset.
  env.HTTP_PROXY = env.HTTPS_PROXY = "http://127.0.0.1:1";
  env.NO_PROXY = "127.0.0.1,localhost";
  const proc = spawn(
    bin,
    [
      "serve",
      "--home",
      home,
      "--cwd",
      home,
      "-H",
      "127.0.0.1",
      "-P",
      String(port),
    ],
    {
      cwd: home,
      env,
      windowsHide: true,
      stdio: ["ignore", "ignore", "pipe"],
    },
  );
  let log = "";
  proc.stderr.on("data", (data) => {
    log = (log + data).slice(-2000);
  });
  const closed = new Promise((resolve) => proc.once("close", resolve));
  t.after(async () => {
    proc.kill();
    await closed;
    await rm(home, { recursive: true, force: true, maxRetries: 3 });
  });
  await once(proc, "spawn");
  for (let i = 0; i < 100 && proc.exitCode === null; i++) {
    try {
      const res = await fetch(origin + "/foxxycode/onboarding/status");
      if (res.ok) {
        const status = await res.json();
        assert.equal(status.has_providers, false);
        assert.equal(status.has_models, false);
        return origin;
      }
    } catch (e) {
      if (!(e instanceof TypeError)) throw e;
    }
    await delay(100);
  }
  // Another process can take the port between closing the probe and bind.
  if (
    retries &&
    /address already in use|only one usage|EADDRINUSE/i.test(log)
  ) {
    return startAgent(t, retries - 1);
  }
  assert.fail("FoxxyCode did not start: " + log);
}

async function save(page, button) {
  const [response] = await Promise.all([
    page.waitForResponse(
      (r) =>
        r.request().method() === "PUT" && r.url().endsWith("/foxxycode/config"),
    ),
    page.getByTestId(button).click(),
  ]);
  assert.equal(response.status(), 200);
  assert.equal((await response.json()).ok, true);
}

// A proxy gets an absolute request target. Never forward a test request.
const proxyBase = "http://provider.invalid/v1";
const reply = "First provider replied";

async function startProvider(t, models, proxied) {
  let requests = 0;
  const chatModels = [];
  const target = proxied ? proxyBase : "/v1";
  const api = createServer(async (req, res) => {
    if (req.headers.authorization !== "Bearer " + key) {
      res.writeHead(401).end();
      return;
    }
    if (req.method === "GET" && req.url === target + "/models") {
      requests++;
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          object: "list",
          data: models.map((id) => ({ id, object: "model" })),
        }),
      );
      return;
    }
    if (req.method !== "POST" || req.url !== target + "/chat/completions") {
      res.writeHead(404).end();
      return;
    }
    let body = "";
    for await (const chunk of req) body += chunk;
    const input = JSON.parse(body);
    const meta = {
      id: "chatcmpl-test",
      model: input.model,
      created: Math.floor(Date.now() / 1000),
    };
    // Auxiliary calls (e.g. title generation) cannot satisfy the chat assertion.
    if (!input.stream) {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          ...meta,
          object: "chat.completion",
          choices: [
            {
              index: 0,
              message: { role: "assistant", content: "Test title" },
              finish_reason: "stop",
            },
          ],
        }),
      );
      return;
    }
    chatModels.push(input.model);
    res.writeHead(200, { "Content-Type": "text/event-stream" });
    for (const [delta, finish_reason] of [
      [{ role: "assistant", content: reply }, null],
      [{}, "stop"],
    ]) {
      const event = {
        ...meta,
        object: "chat.completion.chunk",
        choices: [{ index: 0, delta, finish_reason }],
      };
      res.write("data: " + JSON.stringify(event) + "\n\n");
    }
    res.end("data: [DONE]\n\n");
  });
  const endpoint = "http://127.0.0.1:" + (await listen(api));
  t.after(() => api.close());
  return {
    base: proxied ? proxyBase : endpoint + "/v1",
    proxy: proxied ? endpoint : "",
    requests: () => requests,
    chatModels,
  };
}

async function checkFirstProvider(t, { embed, path }) {
  const skip = path !== "setup";
  const page = await browser.newPage({
    locale: "en-US",
    viewport: embed
      ? { width: 930, height: 1200 }
      : { width: 1440, height: 920 },
  });
  t.after(() => page.close());
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", (err) => {
    errors.push(err.message);
    t.diagnostic(err.message);
  });

  const origin = await startAgent(t);

  // Require explicit chat selection in both single and mixed catalogs.
  const mixed = embed && !skip;
  const api = await startProvider(
    t,
    mixed ? ["alice-embedding", model] : [model],
    !skip,
  );
  const { base } = api;
  const id = (k) => page.getByTestId(k);
  const picker = id("provider-picker-dialog");
  const provider = skip ? path : "custom";
  const field = (label) => page.getByLabel(label, { exact: true });
  const toggle = id("provider-model-toggle-" + model);
  const openProviders = async () => {
    await id("nav-settings").click();
    await id("settings-tab-providers")
      .or(id("settings-tile-providers"))
      .click();
  };
  const url = origin + "/?lang=en" + (embed ? "&embed=" + embed : "");
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await picker.waitFor();
  if (skip) {
    await id("provider-skip").click();
    await picker.waitFor({ state: "hidden" });
    await openProviders();
    await id("settings-master-add").waitFor();
    assert.equal(await id("settings-master-item-0").count(), 0);
    if (path === "import") {
      await id("provider-import-toggle").click();
      const [chooser] = await Promise.all([
        page.waitForEvent("filechooser"),
        id("provider-import-file").click(),
      ]);
      await chooser.setFiles({
        name: "provider.json",
        mimeType: "application/json",
        buffer: Buffer.from(
          JSON.stringify({ name: provider, type: "openai", api_base: base }),
        ),
      });
      await field("Provider id").waitFor();
      assert.equal(await field("Provider id").inputValue(), provider);
      assert.equal(await field("API base URL").inputValue(), base);
    } else {
      await id("settings-master-add").click();
      await field("API base URL").fill(base);
    }
    await field("API key").fill(key);
    // Name a new row last so the initial fetch always has the key. An
    // imported row already has a name, so key edits need an explicit refresh.
    if (path === "import") await id("provider-models-refresh").click();
    else await field("Provider id").fill(provider);
    await toggle.click();
    assert.equal(await toggle.getAttribute("aria-pressed"), "true");
    await save(page, "settings-save");
  } else {
    await id("provider-card-compatible").click();
    await id("provider-api-key").fill(key);
    assert.equal(await id("provider-test").isDisabled(), true);
    assert.equal(await id("provider-fetch-models").innerText(), "Refresh");
    await id("provider-proxy").fill("http://127.0.0.1:1");
    await id("provider-api-base").fill(base);
    await id("provider-test").click();
    await id("provider-error").waitFor();
    assert.equal(api.requests(), 0);
    await id("provider-proxy").fill(api.proxy);
    const beforeTest = api.requests();
    const [probe] = await Promise.all([
      page.waitForResponse(origin + "/foxxycode/providers/models-probe"),
      id("provider-test").click(),
    ]);
    assert.equal((await probe.json()).ok, true);
    await id("provider-test-ok").waitFor();
    assert.ok(
      api.requests() > beforeTest,
      "connection test must reach the provider before saving",
    );
    await id("provider-choose-model").waitFor();
    assert.equal(await id("provider-save").isDisabled(), true);
    await id("provider-model-id").click();
    await page.getByRole("option", { name: model, exact: true }).click();
    await save(page, "provider-save");
    await picker.waitFor({ state: "hidden" });
  }
  const cfg = await (
    await page.request.get(origin + "/foxxycode/config")
  ).json();
  assert.deepEqual(
    cfg.providers.map((p) => [p.name, p.type, p.api_base]),
    [[provider, "openai", base]],
  );
  const ref = provider + "/" + model;
  assert.deepEqual(
    cfg.models.map((m) => m.model),
    [ref],
  );
  if (!skip) {
    assert.equal(cfg.agent.model, ref);
    assert.equal(cfg.providers[0].proxy, api.proxy);
  }
  // Reopen from the root so a routed draft cannot stand in for the saved row.
  await page.goto("about:blank");
  const beforeReopen = api.requests();
  const [status] = await Promise.all([
    page.waitForResponse(origin + "/foxxycode/onboarding/status"),
    page.goto(url, { waitUntil: "domcontentloaded" }),
  ]);
  const startup = await status.json();
  assert.equal(startup.has_configured_model, true);
  if (skip) assert.equal(startup.dismissed, true);
  assert.equal(await picker.isVisible(), false);
  const composer = page.locator("#composer");
  await composer.fill("Check the first provider");
  await composer.press("Enter");
  await page.getByText(reply, { exact: true }).first().waitFor();
  assert.deepEqual(api.chatModels, [model]);
  await openProviders();
  await id("settings-master-item-0").click();
  assert.equal(await field("Provider id").inputValue(), provider);
  assert.equal(await field("API base URL").inputValue(), base);
  assert.equal(await toggle.getAttribute("aria-pressed"), "true");
  assert.equal(await picker.isVisible(), false);

  assert.ok(
    api.requests() > beforeReopen,
    "the saved key must still load the catalog",
  );
  // Re-run the wizard after a manual setup. Both connections must still be
  // usable, and the original model must keep its settings.
  if (path === "manual") {
    await page.goto(url + "#/settings/appearance");
    await id("settings-restart-onboarding").click();
    await id("provider-card-compatible").click();
    await id("provider-api-base").fill(base);
    await id("provider-api-key").fill(key);
    await id("provider-model-id").fill("custom/" + model);
    await save(page, "provider-save");
    await picker.waitFor({ state: "hidden" });
    const updated = await (
      await page.request.get(origin + "/foxxycode/config")
    ).json();
    assert.deepEqual(
      updated.providers.map((p) => p.name),
      [provider, "custom"],
    );
    assert.deepEqual(
      updated.models.map((m) => m.model),
      [ref, "custom/" + model],
    );
    assert.deepEqual(updated.models[0], cfg.models[0]);
    assert.equal(updated.agent.model, "custom/" + model);
    for (const name of [provider, "custom"]) {
      const result = await (
        await page.request.get(
          origin + "/foxxycode/providers/" + name + "/models",
        )
      ).json();
      assert.equal(result.ok, true);
      assert.ok(result.models.some((m) => m.id === model));
    }
  }
  assert.deepEqual(errors, []);
}

for (const embed of ["", "intellij", "vscode"]) {
  const shell = embed ? embed + " embed" : "web";
  for (const path of ["setup", "manual", "import"]) {
    test(shell + " / first provider / " + path, (t) =>
      checkFirstProvider(t, { embed, path }),
    );
  }
}
