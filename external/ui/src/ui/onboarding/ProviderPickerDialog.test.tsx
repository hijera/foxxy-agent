import {
  render,
  act,
  screen,
  fireEvent,
  waitFor,
  cleanup,
} from "@testing-library/react";
import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { I18nProvider } from "../i18n/I18nProvider";
import { initLocale } from "../i18n/i18n";
import { ProviderPickerDialog } from "./ProviderPickerDialog";
import { shouldShowOnboarding } from "./onboardingStatus";

function renderPicker(props: { onSaved?: () => void; onSkip?: () => void }) {
  return render(
    <I18nProvider>
      <ProviderPickerDialog
        open
        onSaved={props.onSaved ?? (() => {})}
        onSkip={props.onSkip ?? (() => {})}
      />
    </I18nProvider>,
  );
}

describe("shouldShowOnboarding", () => {
  it("returns true when first_run", () => {
    expect(
      shouldShowOnboarding({
        first_run: true,
        has_config: false,
        has_providers: false,
        has_models: false,
        has_agent_model: false,
        has_agent_credentials: false,
        missing_api_keys: [],
      }),
    ).toBe(true);
  });

  it("returns false when fully configured", () => {
    expect(
      shouldShowOnboarding({
        first_run: false,
        has_config: true,
        has_providers: true,
        has_models: true,
        has_agent_model: true,
        has_agent_credentials: true,
        missing_api_keys: [],
      }),
    ).toBe(false);
  });

  it("ignores a keyless provider the agent does not use", () => {
    // A second provider row saved without a key (openai next to a keyed
    // neuraldeep) is reported in missing_api_keys but must not reopen the picker.
    expect(
      shouldShowOnboarding({
        first_run: false,
        has_config: true,
        has_providers: true,
        has_models: true,
        has_agent_model: true,
        has_agent_credentials: true,
        missing_api_keys: ["openai"],
      }),
    ).toBe(false);
  });

  it.each([true, false])(
    "keeps the picker closed with a configured model even if first_run is %s",
    (firstRun) => {
      expect(
        shouldShowOnboarding({
          first_run: firstRun,
          has_config: !firstRun,
          has_providers: true,
          has_models: true,
          has_agent_model: !firstRun,
          has_agent_credentials: false,
          has_configured_model: true,
          missing_api_keys: ["openai"],
        }),
      ).toBe(false);
    },
  );

  it("opens when the only model is missing credentials", () => {
    expect(
      shouldShowOnboarding({
        first_run: false,
        has_config: true,
        has_providers: true,
        has_models: true,
        has_agent_model: true,
        has_agent_credentials: false,
        has_configured_model: false,
        missing_api_keys: ["neuraldeep"],
      }),
    ).toBe(true);
  });

  it("returns false when the status could not be fetched", () => {
    expect(shouldShowOnboarding(null)).toBe(false);
  });
});

describe("ProviderPickerDialog", () => {
  const fetchMock = vi.fn();
  // Flipped by the neuraldeep device-poll handler, read by the status GET:
  // the widget re-reads the stored status once a login completes, and that
  // re-read is what tells the picker the hub login is now the credential.
  let ndConnected = false;
  // Tests that race a switch against that re-read arm a hold on it: the poll
  // handler opens the gate, the status GET blocks on it until the test
  // releases, which is exactly the window a domain or preset change lands in.
  let ndArmStatusHold = false;
  let ndHoldStatusRead = false;
  let ndReleaseStatus: (() => void) | null = null;
  // Replaces the whole status body, for the hub-mismatch case (a login minted
  // by the other deployment reports connected with a different hub).
  let ndStatusOverride: Record<string, unknown> | null = null;

  beforeEach(() => {
    initLocale("en");
    fetchMock.mockClear();
    ndConnected = false;
    ndArmStatusHold = false;
    ndHoldStatusRead = false;
    ndReleaseStatus = null;
    ndStatusOverride = null;
    fetchMock.mockImplementation(async (url: string, init?: RequestInit) => {
      if (url === "/foxxycode/config" && (!init || init.method === undefined)) {
        return new Response(JSON.stringify({ agent: { max_turns: 30 } }), {
          status: 200,
        });
      }
      if (url === "/foxxycode/config/validate") {
        return new Response(JSON.stringify({ ok: true }), { status: 200 });
      }
      if (url === "/foxxycode/config" && init?.method === "PUT") {
        return new Response(JSON.stringify({ ok: true }), { status: 200 });
      }
      if (url === "/foxxycode/providers/models-probe") {
        const body = JSON.parse(String(init?.body || "{}"));
        if (body.type === "codex") {
          return new Response(
            JSON.stringify({
              ok: true,
              models: [{ id: "gpt-5.6-sol", name: "GPT-5.6 Sol" }],
            }),
            { status: 200 },
          );
        }
        return new Response(
          JSON.stringify({
            ok: true,
            models: [
              { id: "neuraldeep-chat" },
              { id: "qwen-3", vision: true },
              { id: "qwen3.6-35b-a3b" },
            ],
          }),
          { status: 200 },
        );
      }
      if (
        url === "/foxxycode/providers/codex/codex-auth" &&
        (!init || init.method === "GET" || init.method === undefined)
      ) {
        return new Response(JSON.stringify({ connected: false }), {
          status: 200,
        });
      }
      if (
        url === "/foxxycode/providers/codex/codex-auth/device" &&
        init?.method === "POST"
      ) {
        return new Response(
          JSON.stringify({
            login_id: "login-onboarding",
            verification_url: "https://auth.example.test/codex/device",
            user_code: "CHAT-CODE",
            status: "pending",
          }),
          { status: 200 },
        );
      }
      if (
        url === "/foxxycode/providers/codex/codex-auth/device/login-onboarding"
      ) {
        return new Response(
          JSON.stringify({ status: "completed", connected: true }),
          { status: 200 },
        );
      }
      if (
        url.startsWith("/foxxycode/providers/neuraldeep/neuraldeep-auth?") &&
        (!init || init.method === "GET" || init.method === undefined)
      ) {
        if (ndHoldStatusRead) {
          // Only the first read after a completed login is held: the poll
          // handler armed this, so the mount-time read has already passed.
          ndHoldStatusRead = false;
          await new Promise<void>((resolve) => {
            ndReleaseStatus = resolve;
          });
        }
        return new Response(
          JSON.stringify(
            ndStatusOverride ?? {
              connected: ndConnected,
              masked: ndConnected ? "sk-7Hv…_ClA" : undefined,
              source: ndConnected ? "oauth" : "none",
            },
          ),
          { status: 200 },
        );
      }
      if (
        url === "/foxxycode/providers/neuraldeep/neuraldeep-auth/device" &&
        init?.method === "POST"
      ) {
        return new Response(
          JSON.stringify({
            login_id: "login-nd-onboarding",
            verification_url: JSON.parse(
              String(init.body || "{}"),
            ).api_base?.includes(".tech")
              ? "https://hub.neuraldeep.tech/device"
              : "https://hub.neuraldeep.ru/device",
            user_code: "ND-CODE",
            status: "pending",
          }),
          { status: 200 },
        );
      }
      if (
        url ===
        "/foxxycode/providers/neuraldeep/neuraldeep-auth/device/login-nd-onboarding"
      ) {
        ndConnected = true;
        // Arm the hold so the status re-read this completion triggers is the
        // one the test lets through after a switch.
        if (ndArmStatusHold) {
          ndArmStatusHold = false;
          ndHoldStatusRead = true;
        }
        return new Response(
          JSON.stringify({ status: "completed", connected: true }),
          { status: 200 },
        );
      }
      return new Response("not found", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("renders when open and saves provider config", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    expect(screen.getByTestId("provider-picker-dialog")).toBeTruthy();
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-test-key" },
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    expect(putCall).toBeTruthy();
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].api_key).toBe("sk-test-key");
    expect(body.agent.model).toContain("openai/");
  });

  it("skip closes without save", async () => {
    const onSkip = vi.fn();
    renderPicker({ onSkip });
    await act(async () => {
      fireEvent.click(screen.getByTestId("provider-skip"));
    });
    expect(onSkip).toHaveBeenCalled();
  });

  const control = (field: string) => screen.getByTestId("provider-" + field);
  const input = (field: string) => control(field) as HTMLInputElement;
  const change = (field: string, value: string) =>
    fireEvent.change(input(field), { target: { value } });
  const deferNextRequest = () => {
    let finish!: (response: Response) => void;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
    );
    return finish;
  };
  const testCatalog = async (...ids: string[]) => {
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: true, models: ids.map((id) => ({ id })) }),
    );
    await act(async () => {
      fireEvent.click(control("test"));
    });
    expect(screen.getByTestId("provider-test-ok")).toBeTruthy();
  };
  const saveConfig = async () => {
    await act(async () => {
      fireEvent.click(control("save"));
    });
    const call = fetchMock.mock.calls.find(
      ([, init]) => init?.method === "PUT",
    );
    expect(call).toBeDefined();
    return JSON.parse(String(call![1].body));
  };

  const openCompatible = (base = "https://provider.test/v1") => {
    fireEvent.click(control("card-compatible"));
    change("api-base", base);
  };
  const catalogRequests = () =>
    fetchMock.mock.calls.filter(
      ([url]) => url === "/foxxycode/providers/models-probe",
    );

  it("locks connection fields and cancels pending discovery while saving", async () => {
    renderPicker({});
    openCompatible();
    change("api-key", "test");
    change("model-id", "chat");
    const release = deferNextRequest();
    fireEvent.click(control("save"));
    for (const field of ["api-base", "api-key", "proxy", "proxy-edit"])
      expect(input(field).disabled).toBe(true);
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    await act(async () => release(Response.json({})));
    expect(input("api-key").disabled).toBe(false);
  });

  it("keeps the selected model capabilities when a key is padded", async () => {
    renderPicker({});
    openCompatible("");
    change("api-key", "fake");
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: true, models: [{ id: "text-chat", vision: false }] }),
    );
    await act(async () => {
      fireEvent.click(control("fetch-models"));
    });
    fireEvent.focus(input("model-id"));
    fireEvent.mouseDown(screen.getByRole("option", { name: "text-chat" }));
    change("api-key", " fake ");
    expect(control("multimodal-note")).toBeTruthy();
    const body = await saveConfig();
    expect(body.providers[0].api_key).toBe("fake");
    expect(body.models[0].multimodal).toBe(false);
  });

  it("keeps other providers and models when setup runs again", async () => {
    const others = [
      {
        name: "existing",
        type: "openai",
        api_base: "https://existing.test/v1",
      },
      { name: "local", type: "openai" },
    ];
    const models = [
      { model: "existing/chat", temperature: 0.5 },
      { model: "local/a", stream: false },
    ];
    fetchMock.mockResolvedValueOnce(
      Response.json({
        revision: "rev",
        providers: others,
        models,
        agent: { model: "existing/chat", max_turns: 17 },
      }),
    );
    renderPicker({});
    change("api-key", "typed");
    const body = await saveConfig();
    expect(body.providers).toEqual([
      ...others,
      { name: "openai", type: "openai", api_key: "typed" },
    ]);
    expect(body.models).toEqual([
      ...models,
      expect.objectContaining({ model: "openai/gpt-4o" }),
    ]);
    expect(body.agent).toMatchObject({ model: "openai/gpt-4o", max_turns: 17 });
    expect(body.revision).toBe("rev");
  });

  it("updates matching rows once and preserves advanced settings", async () => {
    fetchMock.mockResolvedValueOnce(
      Response.json({
        providers: [
          {
            name: "openai",
            type: "openai",
            api_key_command: "helper",
            api_base: "https://old.test",
            proxy: "http://old.test",
            timeout_ms: 12345,
          },
        ],
        models: [
          {
            model: "openai/gpt-4o",
            max_tokens: 333,
            temperature: 0,
            stream: false,
            multimodal: false,
          },
        ],
      }),
    );
    renderPicker({});
    change("api-key", "new");
    const body = await saveConfig();
    expect(body.providers).toEqual([
      { name: "openai", type: "openai", api_key: "new", timeout_ms: 12345 },
    ]);
    expect(body.models).toEqual([
      {
        model: "openai/gpt-4o",
        max_tokens: 333,
        temperature: 0,
        stream: false,
        multimodal: false,
      },
    ]);
  });

  it("does not overwrite settings when the config read fails", async () => {
    fetchMock.mockResolvedValueOnce(new Response("", { status: 503 }));
    renderPicker({});
    await act(async () => {
      fireEvent.click(control("save"));
    });
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    expect(control("error")).toBeTruthy();
  });

  it.each(["before", "after"])(
    "keeps a typed reference when saving %s discovery finishes",
    async (when) => {
      renderPicker({});
      openCompatible("");
      const done = deferNextRequest();
      fireEvent.click(control("fetch-models"));
      change("model-id", "custom/chat");
      const complete = () =>
        act(async () =>
          done(
            Response.json({
              ok: true,
              models: [{ id: "custom/chat", vision: false }],
            }),
          ),
        );
      if (when === "after") await complete();
      const result = await saveConfig();
      if (when === "before") await complete();
      expect(result.agent.model).toBe("custom/chat");
    },
  );

  it("waits for the selected hub status before saving a keyless provider", async () => {
    renderPicker({});
    const done = deferNextRequest();
    fireEvent.click(control("card-neuraldeep"));
    expect(input("save").disabled).toBe(true);
    await act(async () =>
      done(Response.json({ connected: true, source: "oauth" })),
    );
    expect(input("save").disabled).toBe(false);
  });

  it("rejects a slash-only API address before probing or saving", async () => {
    renderPicker({});
    openCompatible(" /// ");
    change("api-key", "sk-test");
    change("model-id", "chat");
    await act(async () => {
      await new Promise((r) => setTimeout(r, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    for (const bad of [
      "///",
      "https:///",
      "ftp://invalid.test",
      "api.example.com",
    ]) {
      change("api-base", bad);
      expect(control("api-base").getAttribute("aria-invalid")).toBe("true");
      for (const field of ["test", "fetch-models", "save"])
        expect(control(field).hasAttribute("disabled")).toBe(true);
    }
    change("api-base", "http://localhost:9001/v1");
    await testCatalog("chat");
  });

  it("names the provider when checking a key from the environment", async () => {
    renderPicker({});
    await testCatalog("gpt-4o");
    openCompatible();
    await testCatalog("chat");
    expect(
      catalogRequests().map(
        ([, init]) => JSON.parse(String(init.body)).provider_name,
      ),
    ).toEqual(["openai", "custom"]);
  });

  it("explains how to test a new endpoint without a typed key", async () => {
    renderPicker({});
    openCompatible();
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: false, error: "unauthorized" }),
    );
    fireEvent.click(control("test"));
    expect((await screen.findByTestId("provider-error")).textContent).toContain(
      "Environment",
    );
  });

  it("highlights the actual recommended upstream model", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("gpt-4o", "custom/gpt-4o");
    fireEvent.focus(input("model-id"));
    expect(screen.getByRole("option", { selected: true }).textContent).toBe(
      "gpt-4o",
    );
    expect((await saveConfig()).agent.model).toBe("custom/gpt-4o");
  });

  it("highlights a qualified choice when the refreshed catalog also lists its full name", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("chat");
    change("model-id", "custom/chat");
    await testCatalog("chat", "custom/chat");
    fireEvent.focus(input("model-id"));
    expect(screen.getByRole("option", { selected: true }).textContent).toBe(
      "chat",
    );
    fireEvent.mouseDown(screen.getByRole("option", { name: "custom/chat" }));
    expect((await saveConfig()).agent.model).toBe("custom/custom/chat");
  });

  it("keeps image support for the selected model across a proxy edit", async () => {
    renderPicker({});
    openCompatible();
    change("api-key", "sk-test");
    await testCatalog("chat", "other");
    fireEvent.focus(input("model-id"));
    fireEvent.mouseDown(screen.getByRole("option", { name: "chat" }));
    change("proxy", "http://localhost:9000");
    const saved = await saveConfig();
    expect(saved.models[0]).toMatchObject({
      model: "custom/chat",
      multimodal: false,
    });
  });

  it("clears the revealed key and proxy on reopening", async () => {
    const picker = (open: boolean) => (
      <I18nProvider>
        <ProviderPickerDialog
          open={open}
          onSaved={() => {}}
          onSkip={() => {}}
        />
      </I18nProvider>
    );
    const { rerender } = render(picker(true));
    change("api-key", "sk-test");
    change("proxy", "http://localhost:9000");
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    await act(async () => {
      fireEvent.click(control("skip"));
    });
    rerender(picker(false));
    rerender(picker(true));
    expect(input("api-key").value).toBe("");
    expect(input("api-key").type).toBe("password");
    expect(input("proxy").value).toBe("");
  });

  it("finishes NeuralDeep sign in after a slow status read", async () => {
    ndArmStatusHold = true;
    vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({});
    fireEvent.click(control("card-neuraldeep"));
    fireEvent.click(screen.getByTestId("neuraldeep-auth-sign-in"));
    await waitFor(() => expect(ndReleaseStatus).not.toBeNull());
    await act(async () => {
      ndReleaseStatus?.();
    });
    expect(screen.getByTestId("neuraldeep-auth-field").textContent).toContain(
      "sk-7Hv",
    );
    expect((await saveConfig()).providers[0].api_key).toBeUndefined();
  });

  it("cancels the scheduled catalog request during NeuralDeep sign out", async () => {
    ndConnected = true;
    renderPicker({});
    await act(async () => {
      fireEvent.click(control("card-neuraldeep"));
    });
    const finish = deferNextRequest();
    fireEvent.click(screen.getByRole("button", { name: "Sign Out" }));
    await act(async () => {
      await new Promise((r) => setTimeout(r, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    await act(async () => {
      finish(Response.json({ connected: false }));
    });
  });

  it("forgets manual model capabilities when a Codex account signs out", async () => {
    const signOut = await connectedCodex();
    change("model-id", "gpt-5.6-sol");
    await testCatalog("gpt-5.6-sol");
    expect(control("multimodal-note")).toBeTruthy();
    fetchMock.mockResolvedValueOnce(Response.json({ connected: false }));
    await act(async () => {
      fireEvent.click(signOut);
    });
    expect(screen.queryByTestId("provider-multimodal-note")).toBeNull();
  });

  it("clears a stale validation error when the proxy is corrected", async () => {
    renderPicker({});
    change("api-key", "sk-test");
    fetchMock.mockResolvedValueOnce(Response.json({}));
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: false, error: "bad proxy" }),
    );
    await act(async () => {
      fireEvent.click(control("save"));
    });
    expect(control("error").textContent).toBe("bad proxy");
    change("proxy", "http://localhost:9000");
    expect(screen.queryByTestId("provider-error")).toBeNull();
  });

  it("blocks saving and probing during NeuralDeep sign out", async () => {
    ndConnected = true;
    renderPicker({});
    await act(async () => {
      fireEvent.click(control("card-neuraldeep"));
    });
    await testCatalog("qwen3.6-35b-a3b");
    const finish = deferNextRequest();
    fireEvent.click(screen.getByRole("button", { name: "Sign Out" }));
    for (const field of ["save", "test", "fetch-models"])
      expect(control(field).hasAttribute("disabled")).toBe(true);
    await act(async () => {
      finish(Response.json({ connected: false }));
    });
    expect(control("test").hasAttribute("disabled")).toBe(false);
    expect(screen.queryByTestId("provider-test-ok")).toBeNull();
  });

  it("loads a saved compatible provider with a blank key only on Refresh", async () => {
    renderPicker({});
    openCompatible("");
    await act(async () => {
      await new Promise((r) => setTimeout(r, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    expect(control("test").hasAttribute("disabled")).toBe(true);
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: true, models: [{ id: "gpt-4o" }] }),
    );
    await act(async () => {
      fireEvent.click(control("fetch-models"));
    });
    expect(catalogRequests()).toHaveLength(1);
    expect(JSON.parse(String(catalogRequests()[0]![1].body))).toMatchObject({
      type: "openai",
      provider_name: "custom",
      api_key: "",
      api_base: "",
    });
    expect((await saveConfig()).agent.model).toBe("custom/gpt-4o");
  });

  it("blocks catalog requests for a login from another NeuralDeep hub", async () => {
    ndStatusOverride = {
      connected: true,
      masked: "demo",
      source: "oauth",
      hub: "https://hub.neuraldeep.ru",
      endpoint_hub: "https://hub.neuraldeep.tech",
    };
    renderPicker({});
    fireEvent.click(control("card-neuraldeep"));
    change("neuraldeep-domain", "https://api.neuraldeep.tech/v1");
    await screen.findByTestId("neuraldeep-auth-hub-mismatch");
    for (const field of ["test", "fetch-models"]) {
      expect(control(field).hasAttribute("disabled")).toBe(true);
      fireEvent.click(control(field));
    }
    expect(catalogRequests()).toHaveLength(0);
    change("api-key", "typed");
    await testCatalog("example");
    expect(JSON.parse(String(catalogRequests()[0]![1].body)).api_key).toBe(
      "typed",
    );
  });

  it("explains an environment key blocked by a changed NeuralDeep route", async () => {
    ndConnected = true;
    renderPicker({});
    await act(async () => {
      fireEvent.click(control("card-neuraldeep"));
    });
    change("proxy", "http://localhost:9000");
    fetchMock.mockResolvedValueOnce(
      Response.json({
        ok: false,
        error: "environment key unavailable",
        error_code: "credential_route_mismatch",
        models: [],
      }),
    );
    fireEvent.click(control("test"));
    expect((await screen.findByTestId("provider-error")).textContent).toContain(
      "environment key",
    );
  });

  it("clears the validation error when the model ID changes", async () => {
    renderPicker({});
    change("model-id", "invalid");
    fetchMock.mockResolvedValueOnce(Response.json({}));
    fetchMock.mockResolvedValueOnce(
      Response.json({ ok: false, error: "bad model" }),
    );
    await act(async () => {
      fireEvent.click(control("save"));
    });
    expect(control("error").textContent).toBe("bad model");
    change("model-id", "gpt-4o");
    expect(screen.queryByTestId("provider-error")).toBeNull();
  });

  it.each(["codex", "neuraldeep"])(
    "blocks %s sign out throughout validation and save",
    async (kind) => {
      let signOut: HTMLElement;
      if (kind === "codex") signOut = await connectedCodex();
      else {
        ndConnected = true;
        renderPicker({});
        await act(async () => {
          fireEvent.click(control("card-neuraldeep"));
        });
        await testCatalog("qwen3.6-35b-a3b");
        signOut = screen.getByRole("button", { name: "Sign Out" });
      }
      fetchMock.mockResolvedValueOnce(Response.json({}));
      const validate = deferNextRequest();
      const put = deferNextRequest();
      fireEvent.click(control("save"));
      expect(signOut.hasAttribute("disabled")).toBe(true);
      fireEvent.click(signOut);
      await act(async () => {
        validate(Response.json({ ok: true }));
      });
      expect(signOut.hasAttribute("disabled")).toBe(true);
      fireEvent.click(signOut);
      await act(async () => {
        put(Response.json({ ok: true }));
      });
      expect(signOut.hasAttribute("disabled")).toBe(false);
      expect(
        fetchMock.mock.calls
          .filter(([, init]) => ["DELETE", "PUT"].includes(init?.method ?? ""))
          .map(([, init]) => init.method),
      ).toEqual(["PUT"]);
    },
  );

  it("loads the default OpenAI endpoint only on Refresh for a blank compatible URL", async () => {
    renderPicker({});
    openCompatible("   ");
    change("api-key", "test-key");
    change("proxy", "http://localhost:9000");
    await act(async () => {
      await new Promise((r) => setTimeout(r, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    expect(control("test").hasAttribute("disabled")).toBe(true);
    fireEvent.click(control("test"));
    expect(catalogRequests()).toHaveLength(0);
    expect(control("fetch-models").textContent).toBe("Refresh");
    expect(control("default-endpoint").textContent).toContain("api.openai.com");
    await act(async () => {
      fireEvent.click(control("fetch-models"));
    });
    expect(catalogRequests()).toHaveLength(1);
    expect(JSON.parse(String(catalogRequests()[0]![1].body))).toMatchObject({
      type: "openai",
      api_base: "",
      api_key: "test-key",
      proxy: "http://localhost:9000",
    });
    change("model-id", "gpt-4o");
    const doc = await saveConfig();
    expect(doc.providers[0].api_base).toBeUndefined();
    expect(doc.agent.model).toBe("custom/gpt-4o");
  });

  it("cancels the scheduled probe when the compatible URL is cleared", async () => {
    renderPicker({});
    openCompatible();
    change("api-key", "test-key");
    change("api-base", "");
    await act(async () => {
      await new Promise((r) => setTimeout(r, 700));
    });
    expect(catalogRequests()).toHaveLength(0);
    change("api-base", "https://other.test/v1");
    await waitFor(() => expect(catalogRequests()).toHaveLength(1), {
      timeout: 2000,
    });
    expect(JSON.parse(String(catalogRequests()[0]![1].body)).api_base).toBe(
      "https://other.test/v1",
    );
  });

  it("keeps a typed reference after a conflicting catalog and a failed refresh", async () => {
    renderPicker({});
    openCompatible();
    change("model-id", "custom/chat");
    await testCatalog("custom/chat", "other");
    expect(screen.queryByTestId("provider-multimodal-note")).toBeNull();
    fetchMock.mockResolvedValueOnce(Response.json({ ok: false }));
    fireEvent.click(control("test"));
    await screen.findByTestId("provider-error");
    expect((await saveConfig()).agent.model).toBe("custom/chat");
  });

  it("keeps a qualified reference across incompatible catalogs", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("chat", "other");
    change("model-id", "custom/chat");
    change("api-base", "https://two.test/v1");
    await testCatalog("custom/chat", "other");
    expect(screen.queryByTestId("provider-multimodal-note")).toBeNull();
    expect((await saveConfig()).agent.model).toBe("custom/chat");
  });

  it("starts a different provider with its own recommended model", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("chat", "other");
    fireEvent.click(control("card-openai"));
    expect((await saveConfig()).agent.model).toBe("openai/gpt-4o");
  });

  it("still requires a choice while a proxy edit resets the catalog", async () => {
    renderPicker({});
    change("api-key", "test-key");
    await testCatalog("embedding", "chat");
    expect(control("save").hasAttribute("disabled")).toBe(true);
    change("proxy", "http://localhost:9000");
    expect(control("save").hasAttribute("disabled")).toBe(true);
    fireEvent.click(control("save"));
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    await testCatalog("gpt-4o");
    expect((await saveConfig()).agent.model).toBe("openai/gpt-4o");
  });

  it.each(["codex", "neuraldeep"])(
    "uses the current proxy for %s device sign in",
    async (type) => {
      vi.spyOn(window, "open").mockImplementation(() => null);
      renderPicker({});
      await act(async () => {
        fireEvent.click(control("card-" + type));
      });
      change("proxy", "  http://localhost:9000  ");
      await act(async () => {
        fireEvent.click(screen.getByTestId(type + "-auth-sign-in"));
      });
      const req = fetchMock.mock.calls.find(
        ([url, init]) =>
          String(url).endsWith("/device") && init?.method === "POST",
      );
      expect(JSON.parse(String(req?.[1].body))).toMatchObject({
        proxy: "http://localhost:9000",
      });
    },
  );

  it("requires a choice even for a single unrecognized model", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("text-embedding-3-small");
    expect(input("model-id").value).toBe("");
    expect(control("save").hasAttribute("disabled")).toBe(true);
    fireEvent.click(control("save"));
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    change("model-id", "chat");
    expect((await saveConfig()).agent.model).toBe("custom/chat");
  });

  it.each([false, true])(
    "keeps the model required after a refresh with ok=%s and no models",
    async (ok) => {
      renderPicker({});
      openCompatible();
      expect(control("save").hasAttribute("disabled")).toBe(true);
      await testCatalog("embedding", "chat");
      fetchMock.mockResolvedValueOnce(Response.json({ ok, models: [] }));
      fireEvent.click(control("test"));
      await screen.findByTestId("provider-error");
      expect(control("save").hasAttribute("disabled")).toBe(true);
      change("proxy", "http://localhost:9000");
      expect(control("save").hasAttribute("disabled")).toBe(true);
      change("model-id", "vendor/chat");
      expect((await saveConfig()).agent.model).toBe("custom/vendor/chat");
    },
  );

  it("saves a manual model while a catalog request is pending", async () => {
    renderPicker({});
    openCompatible();
    change("api-key", "sk-test");
    const finish = deferNextRequest();
    fireEvent.click(control("fetch-models"));
    change("model-id", "vendor/chat");
    expect(control("fetch-models").hasAttribute("disabled")).toBe(true);
    expect((await saveConfig()).agent.model).toBe("custom/vendor/chat");
    await act(async () => {
      finish(Response.json({ ok: false }));
    });
  });

  it("replaces an automatic choice when the API changes", async () => {
    renderPicker({});
    openCompatible("https://one.test/v1");
    await testCatalog("gpt-4o");
    expect(input("model-id").value).toBe("custom/gpt-4o");
    change("api-base", "https://two.test/v1");
    expect(input("model-id").value).toBe("");
    await testCatalog("bob");
    expect(control("save").hasAttribute("disabled")).toBe(true);
    change("model-id", "bob");
    const doc = await saveConfig();
    expect(doc.providers[0].api_base).toBe("https://two.test/v1");
    expect(doc.agent.model).toBe("custom/bob");
  });

  it("prefers the preset chat model over the first catalog entry", async () => {
    renderPicker({});
    await testCatalog("alice-embedding", "gpt-4o");
    expect((await saveConfig()).agent.model).toBe("openai/gpt-4o");
  });

  it("asks for a model when the catalog has no clear default", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("alice-embedding", "vendor/chat");
    expect(input("model-id").value).toBe("");
    expect(control("save").hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId("provider-choose-model")).toBeTruthy();
    fireEvent.focus(input("model-id"));
    fireEvent.mouseDown(screen.getByRole("option", { name: "vendor/chat" }));
    expect(control("save").hasAttribute("disabled")).toBe(false);
    expect(input("model-id").value).toBe("vendor/chat");
    change("proxy", "http://localhost:9000");
    await testCatalog("another");
    const doc = await saveConfig();
    expect(doc.agent.model).toBe("custom/vendor/chat");
    expect(doc.models[0].model).toBe(doc.agent.model);
  });

  it("keeps a model typed while the connection test is running", async () => {
    renderPicker({});
    const finish = deferNextRequest();
    fireEvent.click(control("test"));
    change("model-id", "vendor/custom");
    await act(async () => {
      finish(Response.json({ ok: true, models: [{ id: "other" }] }));
    });
    expect(input("model-id").value).toBe("vendor/custom");
    expect((await saveConfig()).agent.model).toBe("openai/vendor/custom");
  });

  it("isolates credentials and API addresses across provider cards", async () => {
    renderPicker({});
    openCompatible("https://previous.test/v1");
    change("api-key", "previous-key");
    fireEvent.click(control("card-openai"));
    expect(input("api-key").value).toBe("");
    change("api-key", "new-key");
    await testCatalog("gpt-4o");
    const probe = fetchMock.mock.calls.find(
      ([url]) => url === "/foxxycode/providers/models-probe",
    );
    expect(JSON.parse(String(probe?.[1].body))).toMatchObject({
      api_base: "",
      api_key: "new-key",
    });
    const doc = await saveConfig();
    expect(doc.providers[0].api_base).toBeUndefined();
    expect(doc.providers[0].api_key).toBe("new-key");
  });

  const connectedCodex = async () => {
    renderPicker({});
    fetchMock.mockResolvedValueOnce(
      Response.json({ connected: true, source: "foxxycode" }),
    );
    fireEvent.click(control("card-codex"));
    const signOut = await screen.findByRole("button", { name: "Sign out" });
    await testCatalog("gpt-5.6-sol");
    return signOut;
  };

  it("keeps a successful check when Codex sign out fails", async () => {
    const signOut = await connectedCodex();
    fetchMock.mockResolvedValueOnce(
      Response.json({ error: "failed" }, { status: 500 }),
    );
    await act(async () => {
      fireEvent.click(signOut);
    });
    expect(control("test-ok")).toBeTruthy();
    expect(control("multimodal-note")).toBeTruthy();
    expect(control("test").hasAttribute("disabled")).toBe(false);
    expect((await saveConfig()).agent.model).toBe("codex/gpt-5.6-sol");
  });

  it("ignores a late Codex sign out after switching providers", async () => {
    const signOut = await connectedCodex();
    const finish = deferNextRequest();
    fireEvent.click(signOut);
    fireEvent.click(control("card-openai"));
    await testCatalog("gpt-4o");
    await act(async () => {
      finish(Response.json({ connected: false }));
    });
    expect(control("test-ok")).toBeTruthy();
    expect((await saveConfig()).agent.model).toBe("openai/gpt-4o");
  });

  it("clears the connection result on Codex sign out", async () => {
    const signOut = await connectedCodex();
    const finish = deferNextRequest();
    fireEvent.click(signOut);
    for (const field of ["test", "fetch-models", "save"])
      expect(control(field).hasAttribute("disabled")).toBe(true);
    await act(async () => {
      finish(Response.json({ connected: false }));
    });
    await screen.findByTestId("codex-auth-sign-in");
    expect(screen.queryByTestId("provider-test-ok")).toBeNull();
    expect(screen.queryByTestId("provider-multimodal-note")).toBeNull();
  });

  it.each(["typed", "selected"])(
    "distinguishes a %s ID matching the provider name",
    async (source) => {
      renderPicker({});
      openCompatible();
      await testCatalog("custom/chat", "chat");
      if (source === "typed") change("model-id", "custom/chat");
      else {
        fireEvent.focus(input("model-id"));
        fireEvent.mouseDown(
          screen.getByRole("option", { name: "custom/chat" }),
        );
      }
      const doc = await saveConfig();
      expect(doc.agent.model).toBe(
        source === "typed" ? "custom/chat" : "custom/custom/chat",
      );
      expect(doc.models[0]).toMatchObject({
        model: doc.agent.model,
        multimodal: false,
      });
    },
  );

  it("keeps the selected upstream ID if a refresh fails", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("custom/chat", "other");
    fireEvent.focus(input("model-id"));
    fireEvent.mouseDown(screen.getByRole("option", { name: "custom/chat" }));
    fetchMock.mockResolvedValueOnce(Response.json({ ok: false }));
    fireEvent.click(control("test"));
    await screen.findByTestId("provider-error");
    expect((await saveConfig()).agent.model).toBe("custom/custom/chat");
  });

  it("keeps the selected model capabilities if a refresh fails", async () => {
    renderPicker({});
    openCompatible();
    fetchMock.mockResolvedValueOnce(
      Response.json({
        ok: true,
        models: [{ id: "text-chat", vision: false }],
      }),
    );
    fireEvent.click(control("test"));
    await screen.findByTestId("provider-test-ok");
    fireEvent.focus(input("model-id"));
    fireEvent.mouseDown(screen.getByRole("option", { name: "text-chat" }));
    fetchMock.mockResolvedValueOnce(Response.json({ ok: false }));
    fireEvent.click(control("test"));
    await screen.findByTestId("provider-error");
    expect((await saveConfig()).models[0]).toMatchObject({
      model: "custom/text-chat",
      multimodal: false,
    });
  });

  it("accepts a qualified reference when no upstream ID matches it", async () => {
    renderPicker({});
    openCompatible();
    await testCatalog("chat", "other");
    change("model-id", "custom/chat");
    expect((await saveConfig()).models[0]).toMatchObject({
      model: "custom/chat",
      multimodal: false,
    });
  });

  it("names the preset provider so a blank key can resolve from the server environment", async () => {
    renderPicker({});
    await testCatalog("gpt-4o");
    const request = catalogRequests().at(-1);
    expect(JSON.parse(String(request?.[1]?.body))).toMatchObject({
      type: "openai",
      provider_name: "openai",
      api_key: "",
    });
  });

  it("checks the provider through the selected proxy without saving", async () => {
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-compatible"));
    fireEvent.change(screen.getByTestId("provider-api-base"), {
      target: { value: "https://provider.test/v1" },
    });
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-test" },
    });
    fireEvent.change(screen.getByTestId("provider-proxy"), {
      target: { value: "socks5h://localhost:1080" },
    });
    await testCatalog("gpt-4o");
    expect(fetchMock).toHaveBeenCalledWith(
      "/foxxycode/providers/models-probe",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          type: "openai",
          api_base: "https://provider.test/v1",
          api_key: "sk-test",
          proxy: "socks5h://localhost:1080",
        }),
      }),
    );
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    expect(fetchMock).not.toHaveBeenCalledWith("/v1/models");
    expect(
      (screen.getByTestId("provider-model-id") as HTMLInputElement).value,
    ).toBe("custom/gpt-4o");
    fireEvent.change(screen.getByTestId("provider-proxy"), {
      target: { value: "http://localhost:1234" },
    });
    expect(screen.queryByTestId("provider-test-ok")).toBeNull();
  });

  it.each([
    [
      "an unreachable proxy",
      { ok: false, models: [], error: "proxyconnect tcp: connection refused" },
      "Check the API URL",
    ],
    ["a malformed catalog", { ok: true, models: [{}] }, "Check the API URL"],
    ["an empty catalog", { ok: true, models: [] }, "returned no models"],
  ] as const)("reports %s without saving", async (_, result, message) => {
    renderPicker({});
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-test" },
    });
    fireEvent.change(screen.getByTestId("provider-proxy"), {
      target: { value: "http://localhost:1234" },
    });
    fetchMock.mockResolvedValueOnce(Response.json(result));
    fireEvent.click(screen.getByTestId("provider-test"));
    expect((await screen.findByTestId("provider-error")).textContent).toContain(
      message,
    );
    expect(screen.queryByTestId("provider-test-ok")).toBeNull();
    expect(control("save").hasAttribute("disabled")).toBe(true);
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    expect(screen.queryByTestId("provider-models-error")).toBeNull();
  });

  it("ignores a late connection test after the proxy changes", async () => {
    renderPicker({});
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-test" },
    });
    const finish = deferNextRequest();
    fireEvent.click(screen.getByTestId("provider-test"));
    fireEvent.change(screen.getByTestId("provider-proxy"), {
      target: { value: "http://localhost:1234" },
    });
    await act(async () => {
      finish(Response.json({ ok: true, models: [{ id: "old-model" }] }));
    });
    expect(screen.queryByTestId("provider-test-ok")).toBeNull();
    expect(
      (screen.getByTestId("provider-model-id") as HTMLInputElement).value,
    ).toBe("");
  });

  it("pre-selects the neuraldeep default model in the combobox", async () => {
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    const modelInput = (await waitFor(() =>
      screen.getByTestId("provider-model-id"),
    )) as HTMLInputElement;
    // The neuraldeep preset seeds its recommended default so it is visible, not
    // just placeholder text; other presets start empty. qwen3.6-35b-a3b is the
    // free tier's chat model, so a fresh sign-in can chat without touching the
    // field.
    expect(modelInput.value).toBe("neuraldeep/qwen3.6-35b-a3b");
  });

  it("renders translated strings for the ru locale", () => {
    initLocale("ru");
    renderPicker({});
    expect(screen.getByText("Выберите провайдера")).toBeTruthy();
    expect(screen.getByTestId("provider-save").textContent).toBe(
      "Сохранить и продолжить",
    );
    expect(screen.getByTestId("provider-skip").textContent).toBe(
      "Пропустить пока",
    );
    expect(screen.getByText("GPT-4o и совместимые модели")).toBeTruthy();
  });

  it("offers the NeuralDeep domain before credentials and uses it for models and save", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    const domain = screen.getByTestId(
      "provider-neuraldeep-domain",
    ) as HTMLSelectElement;
    expect(domain.value).toBe("https://api.neuraldeep.ru/v1");
    expect(Array.from(domain.options, (o) => o.value)).toEqual([
      "https://api.neuraldeep.ru/v1",
      "https://api.neuraldeep.tech/v1",
    ]);
    expect(
      domain.compareDocumentPosition(screen.getByTestId("provider-api-key")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    fireEvent.change(domain, {
      target: { value: "https://api.neuraldeep.tech/v1" },
    });
    expect(
      (screen.getByTestId("provider-hub-link") as HTMLAnchorElement).href,
    ).toBe("https://hub.neuraldeep.tech/");
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some(
          (c) => c[0] === "/foxxycode/providers/models-probe",
        ),
      ).toBe(true),
    );
    const probe = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/providers/models-probe",
    );
    expect(JSON.parse(String(probe![1]?.body)).api_base).toBe(
      "https://api.neuraldeep.tech/v1",
    );
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const put = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    expect(JSON.parse(String(put![1]?.body)).providers[0].api_base).toBe(
      "https://api.neuraldeep.tech/v1",
    );
  });

  it("uses the selected NeuralDeep domain for hub sign in", async () => {
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-neuraldeep-domain"), {
      target: { value: "https://api.neuraldeep.tech/v1" },
    });
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some((c) =>
          String(c[0]).includes(
            "api_base=https%3A%2F%2Fapi.neuraldeep.tech%2Fv1",
          ),
        ),
      ).toBe(true),
    );
    fireEvent.click(screen.getByTestId("neuraldeep-auth-sign-in"));
    await screen.findByText("ND-CODE");
    expect(openSpy).toHaveBeenCalledWith(
      "https://hub.neuraldeep.tech/device",
      "_blank",
      "noopener,noreferrer",
    );
    await waitFor(() =>
      expect(screen.getByTestId("neuraldeep-auth-field").textContent).toMatch(
        /sk-7Hv/,
      ),
    );
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some(
          (c) =>
            c[0] === "/foxxycode/providers/models-probe" &&
            JSON.parse(String(c[1]?.body)).provider_name === "neuraldeep" &&
            JSON.parse(String(c[1]?.body)).api_base ===
              "https://api.neuraldeep.tech/v1",
        ),
      ).toBe(true),
    );
  });

  it("fetches models into the combobox and saves the NeuralDeep endpoint", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    const modelInput = await waitFor(() =>
      screen.getByTestId("provider-model-id"),
    );
    const probeCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/providers/models-probe",
    );
    expect(probeCall).toBeTruthy();
    const probeBody = JSON.parse(String(probeCall![1]?.body));
    // Model discovery follows the same deployment as the saved provider.
    expect(probeBody).toEqual({
      type: "neuraldeep",
      api_base: "https://api.neuraldeep.ru/v1",
      api_key: "sk-nd",
      proxy: "",
    });
    // Open the combobox dropdown and pick the fetched model from the list. The
    // option label carries the catalog's vision badge, so match on the id.
    fireEvent.focus(modelInput);
    const option = await waitFor(() =>
      screen.getByRole("option", { name: /qwen-3/ }),
    );
    fireEvent.mouseDown(option);
    expect((modelInput as HTMLInputElement).value).toBe("qwen-3");
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].type).toBe("neuraldeep");
    expect(body.providers[0].api_base).toBe("https://api.neuraldeep.ru/v1");
    expect(body.models[0].model).toBe("neuraldeep/qwen-3");
    // The neuraldeep preset pins the free tier's request cap, so the context
    // ring and the compaction trigger measure against the tier's ceiling.
    expect(body.models[0].max_context_tokens).toBe(46112);
    // From the catalog entry for qwen-3, not from the neuraldeep preset.
    expect(body.models[0].multimodal).toBe(true);
    expect(body.agent.model).toBe("neuraldeep/qwen-3");
  });

  it("sends the proxy in the probe and saves it on the provider", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.change(screen.getByTestId("provider-proxy"), {
      target: { value: "socks5h://127.0.0.1:1080" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() => {
      const probeCall = fetchMock.mock.calls.find(
        (c) => c[0] === "/foxxycode/providers/models-probe",
      );
      expect(probeCall).toBeTruthy();
      const probeBody = JSON.parse(String(probeCall![1]?.body));
      expect(probeBody.proxy).toBe("socks5h://127.0.0.1:1080");
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].proxy).toBe("socks5h://127.0.0.1:1080");
  });

  // The reported case: a proxy password with an @ in it. Built in the proxy
  // editor, it is saved percent-encoded and shown with the password hidden.
  it("builds a proxy with a password in the editor and saves it encoded", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-proxy-edit"));
    fireEvent.change(screen.getByTestId("proxy-editor-host"), {
      target: { value: "vm-squid3.corp" },
    });
    fireEvent.change(screen.getByTestId("proxy-editor-port"), {
      target: { value: "3128" },
    });
    fireEvent.change(screen.getByTestId("proxy-editor-user"), {
      target: { value: "vlasov" },
    });
    fireEvent.change(screen.getByTestId("proxy-editor-password"), {
      target: { value: "p@ss" },
    });
    fireEvent.submit(screen.getByTestId("proxy-editor"));

    expect(
      (screen.getByTestId("provider-proxy") as HTMLInputElement).value,
    ).toBe("http://vlasov:••••••@vm-squid3.corp:3128");
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.find(
          (c) => c[0] === "/foxxycode/providers/models-probe",
        ),
      ).toBeTruthy(),
    );
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].proxy).toBe(
      "http://vlasov:p%40ss@vm-squid3.corp:3128",
    );
  });

  it("omits proxy from the saved provider when left empty", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-test-key" },
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].proxy).toBeUndefined();
  });

  // A hub serves vision and text-only models side by side, so the per-provider
  // preset constant is the wrong source for models[].multimodal: it saved
  // multimodal:true under gpt-oss-20b, which rejects images with HTTP 405.
  it("takes multimodal from the picked model's catalog entry, not the preset", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    const modelInput = screen.getByTestId("provider-model-id");
    await waitFor(() =>
      expect(screen.getByTestId("provider-fetch-models").textContent).toBe(
        "Refresh",
      ),
    );

    fireEvent.focus(modelInput);
    fireEvent.mouseDown(
      await screen.findByRole("option", { name: /neuraldeep-chat/ }),
    );
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());

    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.models[0].model).toBe("neuraldeep/neuraldeep-chat");
    // The neuraldeep preset says multimodal: true; this model does not.
    expect(body.models[0].multimodal).toBe(false);
  });

  it("badges catalog models that accept images and explains the saved flag", async () => {
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() =>
      expect(screen.getByTestId("provider-fetch-models").textContent).toBe(
        "Refresh",
      ),
    );

    const modelInput = screen.getByTestId("provider-model-id");
    fireEvent.focus(modelInput);
    const vision = await screen.findByRole("option", { name: /qwen-3/ });
    expect(vision.textContent).toMatch(/vision/i);
    expect(
      screen.getByRole("option", { name: /neuraldeep-chat/ }).textContent,
    ).not.toMatch(/vision/i);

    fireEvent.mouseDown(vision);
    expect(
      (await screen.findByTestId("provider-multimodal-note")).textContent,
    ).toMatch(/on/i);
  });

  it("falls back to the preset for a model id the catalog does not list", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() =>
      expect(screen.getByTestId("provider-fetch-models").textContent).toBe(
        "Refresh",
      ),
    );

    fireEvent.change(screen.getByTestId("provider-model-id"), {
      target: { value: "typed-by-hand" },
    });
    // Nothing is known about a hand-typed id, so no note claims otherwise.
    expect(screen.queryByTestId("provider-multimodal-note")).toBeNull();

    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.models[0].model).toBe("neuraldeep/typed-by-hand");
    // The neuraldeep preset default stands in when the catalog says nothing.
    expect(body.models[0].multimodal).toBe(true);
  });

  it("saves the anthropic preset as a non-multimodal model", async () => {
    const onSaved = vi.fn();
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-anthropic"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-ant" },
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].type).toBe("anthropic");
    expect(body.models[0].multimodal).toBe(false);
  });

  it("onboards Codex with ChatGPT OAuth and no API key in config", async () => {
    const onSaved = vi.fn();
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({ onSaved });

    // Switching from a preset that seeds api_base/api_key must not leak those
    // fields into the Codex provider.
    fireEvent.click(screen.getByTestId("provider-card-ollama"));
    await waitFor(() =>
      expect(
        (screen.getByTestId("provider-api-base") as HTMLInputElement).value,
      ).toContain("11434"),
    );
    fireEvent.click(screen.getByTestId("provider-card-codex"));

    expect(screen.queryByTestId("provider-api-key")).toBeNull();
    expect(screen.getByTestId("codex-auth-sign-in")).toBeTruthy();
    fireEvent.click(screen.getByTestId("codex-auth-sign-in"));
    expect(await screen.findByText("CHAT-CODE")).toBeTruthy();
    expect(openSpy).toHaveBeenCalledWith(
      "https://auth.example.test/codex/device",
      "_blank",
      "noopener,noreferrer",
    );

    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    const modelInput = await waitFor(() =>
      screen.getByTestId("provider-model-id"),
    );
    fireEvent.focus(modelInput);
    const option = await waitFor(() =>
      screen.getByRole("option", { name: "GPT-5.6 Sol" }),
    );
    fireEvent.mouseDown(option);

    const probeCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/providers/models-probe",
    );
    expect(probeCall).toBeTruthy();
    expect(JSON.parse(String(probeCall![1]?.body))).toEqual({
      type: "codex",
      provider_name: "codex",
      api_base: "",
      api_key: "",
      proxy: "",
    });

    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0]).toEqual({
      name: "codex",
      type: "codex",
    });
    expect(body.models[0].model).toBe("codex/gpt-5.6-sol");
    expect(body.models[0].multimodal).toBe(false);
    expect(body.agent.model).toBe("codex/gpt-5.6-sol");
  });

  it("falls back to manual model entry when the probe fails", async () => {
    fetchMock.mockImplementation(async (url: string) => {
      if (url === "/foxxycode/config") {
        return new Response(JSON.stringify({}), { status: 200 });
      }
      if (url === "/foxxycode/providers/models-probe") {
        return new Response(
          JSON.stringify({ ok: false, error: "HTTP 401", models: [] }),
          { status: 200 },
        );
      }
      return new Response("not found", { status: 404 });
    });
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-bad" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    await waitFor(() =>
      expect(screen.getByTestId("provider-models-error")).toBeTruthy(),
    );
    // The combobox input is always present; on probe failure it acts as a
    // free-text field for manual model entry.
    expect(screen.getByTestId("provider-model-id")).toBeTruthy();
  });

  it("offers the hub sign-in beside the API key for neuraldeep", async () => {
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    // The key field stays (a typed key is still fine); the device-flow widget
    // is the alternative that needs no key at all.
    expect(screen.getByTestId("provider-api-key")).toBeTruthy();
    expect(screen.getByTestId("neuraldeep-auth-sign-in")).toBeTruthy();
    // Other presets carry no neuraldeep widget.
    fireEvent.click(screen.getByTestId("provider-card-openai"));
    expect(screen.queryByTestId("neuraldeep-auth-sign-in")).toBeNull();
  });

  it("onboards neuraldeep through the hub sign-in with no key in config", async () => {
    const onSaved = vi.fn();
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));

    fireEvent.click(screen.getByTestId("neuraldeep-auth-sign-in"));
    expect(await screen.findByText("ND-CODE")).toBeTruthy();
    expect(openSpy).toHaveBeenCalledWith(
      "https://hub.neuraldeep.ru/device",
      "_blank",
      "noopener,noreferrer",
    );
    // The completed login flips the status the widget reports, so the picker
    // knows the stored credential replaces the key.
    await waitFor(() =>
      expect(screen.getByTestId("neuraldeep-auth-field").textContent).toMatch(
        /sk-7Hv/,
      ),
    );

    // The auto-probe reads the stored login server-side: provider_name in the
    // body, no key.
    await waitFor(() => {
      const probeCall = fetchMock.mock.calls
        .filter((c) => c[0] === "/foxxycode/providers/models-probe")
        .pop();
      expect(probeCall).toBeTruthy();
      expect(JSON.parse(String(probeCall![1]?.body))).toEqual({
        type: "neuraldeep",
        provider_name: "neuraldeep",
        api_base: "https://api.neuraldeep.ru/v1",
        api_key: "",
        proxy: "",
      });
    });

    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    // Keyless row: the stored hub login is the credential, and writing the
    // env reference would shadow it.
    expect(body.providers[0]).toEqual({
      name: "neuraldeep",
      type: "neuraldeep",
      api_base: "https://api.neuraldeep.ru/v1",
    });
    expect(body.models[0].model).toBe("neuraldeep/qwen3.6-35b-a3b");
    expect(body.models[0].max_context_tokens).toBe(46112);
    expect(body.agent.model).toBe("neuraldeep/qwen3.6-35b-a3b");
  });

  it("keeps a typed key over the hub login when saving neuraldeep", async () => {
    const onSaved = vi.fn();
    vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));

    fireEvent.click(screen.getByTestId("neuraldeep-auth-sign-in"));
    await waitFor(() =>
      expect(screen.getByTestId("neuraldeep-auth-field").textContent).toMatch(
        /sk-7Hv/,
      ),
    );

    // Typing a key after the login shadows it (the settings widget says so
    // too); the saved row then carries the key, not a keyless login.
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-typed" },
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    expect(body.providers[0].api_key).toBe("sk-typed");
  });

  it("discards a late model catalog after switching NeuralDeep domains", async () => {
    const baseFetch = fetchMock.getMockImplementation()!;
    let release: (response: Response) => void = () => {};
    fetchMock.mockImplementation((url: string, init?: RequestInit) => {
      if (url === "/foxxycode/providers/models-probe") {
        return new Promise<Response>((resolve) => {
          release = resolve;
        });
      }
      return baseFetch(url, init);
    });
    renderPicker({});
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-api-key"), {
      target: { value: "sk-nd" },
    });
    fireEvent.click(screen.getByTestId("provider-fetch-models"));
    fireEvent.change(screen.getByTestId("provider-neuraldeep-domain"), {
      target: { value: "https://api.neuraldeep.tech/v1" },
    });
    await act(async () => {
      release(
        new Response(
          JSON.stringify({
            ok: true,
            models: [{ id: "old-deployment-model" }],
          }),
        ),
      );
    });
    fireEvent.focus(screen.getByTestId("provider-model-id"));
    expect(
      screen.queryByRole("option", { name: "old-deployment-model" }),
    ).toBeNull();
    expect(screen.getByTestId("provider-fetch-models").textContent).toBe(
      "Fetch models",
    );
  });

  it("does not let a sign-in that completes after a preset switch save a keyless row", async () => {
    const onSaved = vi.fn();
    ndArmStatusHold = true;
    vi.spyOn(window, "open").mockImplementation(() => null);
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.click(screen.getByTestId("neuraldeep-auth-sign-in"));
    // The poll answers completed and the widget starts re-reading the stored
    // status; that read is held so the switch away lands inside it.
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some((c) =>
          String(c[0]).includes("/device/login-nd-onboarding"),
        ),
      ).toBe(true),
    );
    await act(async () => {});
    fireEvent.click(screen.getByTestId("provider-card-openai"));
    await act(async () => {
      ndReleaseStatus?.();
    });
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    // The login belongs to the NeuralDeep form the user already left: the
    // OpenAI row must carry its own env reference, not be saved keyless on
    // the strength of a status that settled after the switch.
    expect(body.providers[0].type).toBe("openai");
    expect(body.providers[0].api_key).toBe("${OPENAI_API_KEY}");
  });

  it("does not save a keyless row when the stored login belongs to the other hub", async () => {
    const onSaved = vi.fn();
    // The shape the server reports for a login minted by the .ru hub while
    // the form points at .tech: connected, but not a credential for it.
    ndStatusOverride = {
      connected: true,
      masked: "sk-7Hv…_ClA",
      source: "oauth",
      hub: "https://hub.neuraldeep.ru",
      endpoint_hub: "https://hub.neuraldeep.tech",
    };
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-neuraldeep-domain"), {
      target: { value: "https://api.neuraldeep.tech/v1" },
    });
    await waitFor(() =>
      expect(screen.getByTestId("neuraldeep-auth-hub-mismatch")).toBeTruthy(),
    );
    expect(input("save").disabled).toBe(true);
    fireEvent.click(control("save"));
    expect(
      fetchMock.mock.calls.some(([, init]) => init?.method === "PUT"),
    ).toBe(false);
    change("api-key", "typed");
    expect((await saveConfig()).providers[0]).toMatchObject({
      api_base: "https://api.neuraldeep.tech/v1",
      api_key: "typed",
    });
    expect(onSaved).toHaveBeenCalledOnce();
  });

  it("saves a keyless row when the stored login is from the selected hub", async () => {
    const onSaved = vi.fn();
    ndStatusOverride = {
      connected: true,
      masked: "sk-7Hv…_ClA",
      source: "oauth",
      hub: "https://hub.neuraldeep.tech",
      endpoint_hub: "https://hub.neuraldeep.tech",
    };
    renderPicker({ onSaved });
    fireEvent.click(screen.getByTestId("provider-card-neuraldeep"));
    fireEvent.change(screen.getByTestId("provider-neuraldeep-domain"), {
      target: { value: "https://api.neuraldeep.tech/v1" },
    });
    await waitFor(() =>
      expect(screen.getByTestId("neuraldeep-auth-field").textContent).toMatch(
        /sk-7Hv/,
      ),
    );
    expect(screen.queryByTestId("neuraldeep-auth-hub-mismatch")).toBeNull();
    fireEvent.click(screen.getByTestId("provider-save"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const putCall = fetchMock.mock.calls.find(
      (c) => c[0] === "/foxxycode/config" && c[1]?.method === "PUT",
    );
    const body = JSON.parse(String(putCall![1]?.body));
    // Same hub: the login is the credential and the row stays keyless.
    expect(body.providers[0]).toEqual({
      name: "neuraldeep",
      type: "neuraldeep",
      api_base: "https://api.neuraldeep.tech/v1",
    });
  });
});
