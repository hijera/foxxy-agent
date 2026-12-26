import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useT } from "../i18n/I18nProvider";
import { Combobox } from "../settings/Combobox";
import { CodexAuthField } from "../settings/CodexAuthField";
import {
  NEURALDEEP_API_BASE_OPTIONS,
  NEURALDEEP_DEFAULT_API_BASE,
  neuralDeepHubFor,
} from "../settings/neuralDeepEndpoints";
import { NeuralDeepAuthField } from "../settings/NeuralDeepAuthField";
import { ProxyUrlField } from "../settings/ProxyUrlField";
import type { FetchedModel } from "../settings/useProviderModels";
import { useProbeModels } from "./useProbeModels";

export type ProviderPresetId =
  | "openai"
  | "anthropic"
  | "ollama"
  | "compatible"
  | "neuraldeep"
  | "codex";

type ProviderPreset = {
  id: ProviderPresetId;
  labelKey?: string;
  descriptionKey?: string;
  label: string;
  description: string;
  providerName: string;
  providerType: "openai" | "anthropic" | "neuraldeep" | "codex";
  apiBase?: string;
  /** Whether the provider's models accept image/file inputs (models[].multimodal). */
  multimodal: boolean;
  defaultModel: string;
  /**
   * Context window written as models[].max_context_tokens when the preset
   * knows one. Unset leaves the field empty, so the provider's own model
   * listing fills it. NeuralDeep's free tier caps a request at 46112 input
   * tokens regardless of the model's native window, so its preset pins that
   * number: the context ring and the compaction trigger then measure against
   * the tier's ceiling, not the catalog's.
   */
  maxContextTokens?: number;
  envKey?: string;
  website?: string;
};

// A non-empty tuple, not a plain array: every lookup here falls back to PRESETS[0],
// and under noUncheckedIndexedAccess a plain array would make that fallback
// `ProviderPreset | undefined` and force a null check on a list that is a source
// constant and can never be empty.
const PRESETS: [ProviderPreset, ...ProviderPreset[]] = [
  {
    id: "openai",
    label: "OpenAI",
    descriptionKey: "onboarding.provider.openai.description",
    description: "GPT-4o and compatible models",
    providerName: "openai",
    providerType: "openai",
    multimodal: true,
    defaultModel: "openai/gpt-4o",
    envKey: "${OPENAI_API_KEY}",
  },
  {
    id: "anthropic",
    label: "Anthropic",
    descriptionKey: "onboarding.provider.anthropic.description",
    description: "Claude models",
    providerName: "anthropic",
    providerType: "anthropic",
    multimodal: false,
    defaultModel: "anthropic/claude-sonnet-4-20250514",
    envKey: "${ANTHROPIC_API_KEY}",
  },
  {
    id: "ollama",
    label: "Ollama",
    descriptionKey: "onboarding.provider.ollama.description",
    description: "Local models via OpenAI-compatible API",
    providerName: "local",
    providerType: "openai",
    multimodal: true,
    apiBase: "http://127.0.0.1:11434/v1",
    defaultModel: "local/llama3.2",
  },
  {
    id: "compatible",
    labelKey: "onboarding.provider.compatible.label",
    descriptionKey: "onboarding.provider.compatible.description",
    label: "OpenAI-compatible",
    description: "DeepSeek, Groq, Together, custom api_base",
    providerName: "custom",
    providerType: "openai",
    multimodal: true,
    defaultModel: "custom/gpt-4o",
  },
  {
    id: "neuraldeep",
    labelKey: "onboarding.provider.neuraldeep.label",
    descriptionKey: "onboarding.provider.neuraldeep.description",
    label: "NeuralDeep",
    description: "AI hub — neuraldeep.ru or neuraldeep.tech",
    providerName: "neuraldeep",
    providerType: "neuraldeep",
    multimodal: true,
    apiBase: NEURALDEEP_DEFAULT_API_BASE,
    // The Qwen 3.6 35B A3B id every tier serves (the free tier's only chat
    // model), so the saved ref resolves for a fresh sign-in and a paid key
    // alike. The name must stay lowercase: it is the provider row's own
    // conventional name, and the model prefix has to match it exactly or the
    // saved models[].model names no provider.
    defaultModel: "neuraldeep/qwen3.6-35b-a3b",
    maxContextTokens: 46112,
    envKey: "${NEURALDEEP_API_KEY}",
    website: "https://hub.neuraldeep.ru",
  },
  {
    id: "codex",
    label: "Codex",
    descriptionKey: "onboarding.provider.codex.description",
    description: "Use your ChatGPT subscription through OAuth",
    providerName: "codex",
    providerType: "codex",
    multimodal: false,
    defaultModel: "codex/gpt-5.6-sol",
  },
];

type ManualModel = {
  value: string;
  // Undefined until a catalog can distinguish an upstream ID such as
  // "custom/chat" from the qualified reference for "chat".
  upstreamId: string | undefined;
  // A failed refresh must not replace a known text-only model with the preset default.
  listed: FetchedModel | undefined;
};

function upstreamId(value: string, prefix: string, catalog: FetchedModel[]) {
  const raw = value.trim();
  if (raw.startsWith(prefix) && !catalog.some((m) => m.id === raw)) {
    return raw.slice(prefix.length);
  }
  return raw;
}

function manualChoice(
  value: string,
  prefix: string,
  catalog: FetchedModel[],
  resolved?: string,
): ManualModel {
  const id =
    resolved ??
    (catalog.length ? upstreamId(value, prefix, catalog) : undefined);
  return { value, upstreamId: id, listed: catalog.find((m) => m.id === id) };
}

function validApiBase(value: string) {
  // URL alone also accepts incomplete input such as "https:example.com".
  if (!/^https?:\/\/[^/\s]/i.test(value)) return false;
  try {
    return !!new URL(value).hostname;
  } catch {
    return false;
  }
}

function resolveModel(
  preset: ProviderPreset,
  manual: ManualModel | null,
  catalog: FetchedModel[],
  allowPresetDefault: boolean,
) {
  const prefix = preset.providerName + "/";
  if (manual !== null) {
    const id = manual.upstreamId ?? upstreamId(manual.value, prefix, catalog);
    return {
      value: manual.value,
      ref: id ? prefix + id : "",
      listed: catalog.length ? catalog.find((m) => m.id === id) : manual.listed,
    };
  }

  // A single result may be an embedding model. Only suggest a known chat
  // model. Before discovery, built-in providers also work with their presets.
  const listed = catalog.find((m) => prefix + m.id === preset.defaultModel);
  const initial = allowPresetDefault && preset.id !== "compatible";
  const showDefault = preset.id === "neuraldeep" || preset.id === "codex";
  return {
    value: listed || (initial && showDefault) ? preset.defaultModel : "",
    ref: listed || initial ? preset.defaultModel : "",
    listed,
  };
}

function buildConfigBody(
  preset: ProviderPreset,
  apiKey: string,
  apiBase: string,
  proxy: string,
  model: string,
  baseDoc: Record<string, unknown>,
  listed: FetchedModel | undefined,
  hubLogin = false,
): Record<string, unknown> {
  const provider: Record<string, unknown> = {
    name: preset.providerName,
    type: preset.providerType,
  };
  // A hub login is the credential: writing the env reference (let alone a
  // typed key) would shadow the stored login, so the row stays keyless and
  // requests resolve the key from the login file. Codex never carries a key.
  const keyless = preset.providerType === "codex" || hubLogin;
  if (!keyless) {
    provider.api_key = apiKey.trim() || preset.envKey || "";
  }
  // NeuralDeep keeps the chosen official deployment; Codex uses its fixed backend.
  const base = apiBase.trim() || preset.apiBase || "";
  if (preset.providerType !== "codex" && base) {
    provider.api_base = base;
  }
  // The proxy applies independently of the selected provider endpoint.
  const proxyURL = proxy.trim();
  if (proxyURL) {
    provider.proxy = proxyURL;
  }
  // A hub serves vision and text-only models side by side, so the per-provider
  // preset constant is only a fallback: whenever the picked id is in the probed
  // catalog, that entry's advisory vision flag decides. It stays advisory - the
  // value is editable afterwards in Settings.
  return {
    ...baseDoc,
    providers: [provider],
    models: [
      {
        model,
        max_tokens: 8192,
        temperature: 0.2,
        ...(preset.maxContextTokens
          ? { max_context_tokens: preset.maxContextTokens }
          : {}),
        multimodal: listed ? listed.vision === true : preset.multimodal,
      },
    ],
    agent: {
      ...(typeof baseDoc.agent === "object" && baseDoc.agent
        ? (baseDoc.agent as Record<string, unknown>)
        : {}),
      model,
      max_turns: 35,
    },
  };
}

type PickerProps = {
  open: boolean;
  onSaved: () => void | Promise<void>;
  onSkip: () => void | Promise<void>;
};

// Closing unmounts the form along with its credentials and outstanding probes.
export function ProviderPickerDialog(props: PickerProps) {
  return props.open ? <ProviderPickerForm {...props} /> : null;
}

function ProviderPickerForm(props: PickerProps) {
  const { t } = useT();
  const [selected, setSelected] = useState<ProviderPresetId>("openai");
  const [apiKey, setApiKey] = useState("");
  const [apiBase, setApiBase] = useState("");
  const [neuralDeepApiBase, setNeuralDeepApiBase] = useState<string>(
    NEURALDEEP_DEFAULT_API_BASE,
  );
  const [proxy, setProxy] = useState("");
  // Only edits belong in state. A suggestion follows the current catalog
  // and disappears with it when the connection changes.
  const [allowPresetDefault, setAllowPresetDefault] = useState(true);
  const [manualModel, setManualModel] = useState<ManualModel | null>(null);
  const [showKey, setShowKey] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [connectionTest, setConnectionTest] = useState(false);
  const autoProbe = useRef<number | undefined>(undefined);
  const [baseDoc, setBaseDoc] = useState<Record<string, unknown>>({});
  // True while the NeuralDeep hub login is the credential the saved row will
  // authenticate with: the device-flow widget set it, and no key was typed.
  const [hubLogin, setHubLogin] = useState(false);
  const [mismatchedHub, setMismatchedHub] = useState(false);
  const {
    loading: modelsLoading,
    models: fetchedModels,
    error: modelsError,
    fetched: modelsFetched,
    probe: probeModels,
    reset: resetModels,
  } = useProbeModels();

  const preset = useMemo(
    () => PRESETS.find((p) => p.id === selected) ?? PRESETS[0],
    [selected],
  );

  const showApiBase = selected === "compatible" || selected === "ollama";
  const effectiveApiBase =
    selected === "neuraldeep"
      ? neuralDeepApiBase
      : showApiBase
        ? apiBase.trim() || preset.apiBase || ""
        : "";
  const invalidBase =
    showApiBase && !!effectiveApiBase && !validApiBase(effectiveApiBase);
  const refreshOnly = selected === "compatible" && !effectiveApiBase;
  const hubUrl =
    selected === "neuraldeep"
      ? neuralDeepHubFor(neuralDeepApiBase)
      : preset.website;

  /** A neuraldeep probe without a typed key reads the provider's stored hub
   * login server-side, so the catalog is listed for a device-flow sign-in the
   * same way Codex lists its models through the OAuth file. */
  const probeUsesStoredLogin =
    preset.providerType === "neuraldeep" && !apiKey.trim() && hubLogin;
  const wrongHub = selected === "neuraldeep" && mismatchedHub && !apiKey.trim();
  const probeInput = useMemo(
    () => ({
      type: preset.providerType,
      ...(preset.providerType === "codex" || !apiKey.trim()
        ? { provider_name: preset.providerName }
        : {}),
      api_base: effectiveApiBase,
      api_key:
        preset.providerType === "codex" || probeUsesStoredLogin
          ? ""
          : apiKey.trim(),
      proxy: proxy.trim(),
    }),
    [
      apiKey,
      preset.providerName,
      preset.providerType,
      effectiveApiBase,
      probeUsesStoredLogin,
      proxy,
    ],
  );

  const presetLabel = useCallback(
    (p: ProviderPreset) => (p.labelKey ? t(p.labelKey) : p.label),
    [t],
  );

  const presetDescription = useCallback(
    (p: ProviderPreset) =>
      p.descriptionKey ? t(p.descriptionKey) : p.description,
    [t],
  );

  useEffect(() => {
    void fetch("/foxxycode/config")
      .then((r) => (r.ok ? r.json() : {}))
      .then((doc) => setBaseDoc((doc as Record<string, unknown>) || {}))
      .catch(() => setBaseDoc({}));
  }, []);

  const resetConnection = useCallback(() => {
    resetModels();
    setConnectionTest(false);
  }, [resetModels]);

  const clearCapabilities = useCallback(() => {
    setManualModel((current) =>
      current?.listed ? { ...current, listed: undefined } : current,
    );
  }, []);

  const codexCredentialsChanged = useCallback(() => {
    clearCapabilities();
    resetConnection();
  }, [clearCapabilities, resetConnection]);

  const selectPreset = (next: ProviderPreset) => {
    if (next.id === selected) return;
    // Switch the endpoint and its credentials together, before any probe.
    resetConnection();
    setSelected(next.id);
    setApiBase(next.apiBase ?? "");
    setApiKey(next.id === "ollama" ? "~" : "");
    setShowKey(false);
    setHubLogin(false);
    setMismatchedHub(false);
    setManualModel(null);
    setAllowPresetDefault(true);
    setError(null);
  };

  // Forget only the suggestion when a connection changes. Once a probe
  // completed, the debounce window must never restore an unverified default.
  useEffect(() => {
    if (!modelsFetched) return;
    setAllowPresetDefault(false);
    if (!fetchedModels.length) return;
    // A user may have typed the value before the first result arrived.
    // Once resolved, later catalogs may update metadata but not rewrite the ID.
    setManualModel(
      (current) =>
        current &&
        manualChoice(
          current.value,
          preset.providerName + "/",
          fetchedModels,
          current.upstreamId,
        ),
    );
  }, [modelsFetched, fetchedModels, preset.providerName]);

  // Keep the last known image support while a proxy edit reloads the same
  // catalog. A new endpoint or account must supply its own capabilities.
  useEffect(clearCapabilities, [
    clearCapabilities,
    effectiveApiBase,
    apiKey,
    probeUsesStoredLogin,
  ]);

  // Auto-fetch the provider's model list once credentials are in place, so the
  // model can be picked from a select instead of typed by hand. Debounced to
  // avoid probing on every keystroke; the manual refresh button re-probes.
  useEffect(() => {
    // Invalidate outstanding requests immediately, even during the debounce
    // window or when clearing a key prevents another automatic probe.
    resetConnection();
    setError(null);
  }, [probeInput, selected, resetConnection]);

  useEffect(() => {
    if (
      signingOut ||
      invalidBase ||
      refreshOnly ||
      preset.providerType === "codex"
    ) {
      return;
    }
    if (!probeInput.api_key && !probeUsesStoredLogin) {
      return;
    }
    autoProbe.current = window.setTimeout(() => {
      void probeModels(probeInput);
    }, 600);
    return () => window.clearTimeout(autoProbe.current);
  }, [
    signingOut,
    invalidBase,
    refreshOnly,
    probeInput,
    probeUsesStoredLogin,
    preset.providerType,
    probeModels,
    selected,
  ]);

  // The hub login is the credential only while no key is typed: a typed key
  // shadows the stored login (the settings widget says so too), so the saved
  // row must then carry the key, not stay keyless.
  const hubCredential = hubLogin && !apiKey.trim();

  const {
    value: modelId,
    ref: modelRef,
    listed: pickedModel,
  } = resolveModel(
    preset,
    manualModel,
    fetchedModels,
    allowPresetDefault && !modelsFetched,
  );
  const needsModel = !modelRef;
  const waitingForModel =
    modelsLoading && (connectionTest || !manualModel?.value.trim());

  const configBody = useMemo(
    () =>
      buildConfigBody(
        preset,
        apiKey,
        effectiveApiBase,
        proxy,
        modelRef,
        baseDoc,
        pickedModel,
        hubCredential,
      ),
    [
      preset,
      apiKey,
      effectiveApiBase,
      proxy,
      modelRef,
      baseDoc,
      pickedModel,
      hubCredential,
    ],
  );

  // The local /v1/models lists configured models even when the provider
  // is unreachable. Both buttons must query the unsaved provider directly.
  const fetchCatalog = async (test: boolean) => {
    if (busy || signingOut || wrongHub || invalidBase || (test && refreshOnly))
      return;
    window.clearTimeout(autoProbe.current);
    setConnectionTest(test);
    setError(null);
    if (!manualModel?.value.trim()) setManualModel(null);
    await probeModels(probeInput);
  };

  const tested = connectionTest && modelsFetched && !modelsLoading;
  const routeBlocked = modelsError === "credential_route_mismatch";
  const failureMessage = () => {
    if (routeBlocked) return t("onboarding.credentialRouteMismatch");
    if (
      !probeInput.api_key &&
      !probeUsesStoredLogin &&
      preset.providerType !== "codex"
    ) {
      return t("onboarding.checkWithoutKey");
    }
    return t("onboarding.connectionFailed");
  };
  const testError = !tested
    ? null
    : modelsError
      ? failureMessage()
      : !fetchedModels.length
        ? t("onboarding.emptyCatalog")
        : null;

  const save = useCallback(async () => {
    setConnectionTest(false);
    setBusy(true);
    setError(null);
    try {
      const body = JSON.stringify(configBody);
      const v = await fetch("/foxxycode/config/validate", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body,
      });
      const vj = (await v.json()) as { ok?: boolean; error?: string };
      if (!vj.ok) {
        setError(vj.error || t("onboarding.validationFailed"));
        return;
      }
      const p = await fetch("/foxxycode/config", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body,
      });
      const pj = (await p.json()) as { ok?: boolean; error?: string };
      if (!p.ok || !pj.ok) {
        setError(pj.error || t("onboarding.saveFailed", { status: p.status }));
        return;
      }
      await props.onSaved();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : t("onboarding.saveFailedGeneric"),
      );
    } finally {
      setBusy(false);
    }
  }, [configBody, props, t]);

  const skip = async () => {
    setBusy(true);
    try {
      await props.onSkip();
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="provider-picker-host" data-testid="provider-picker-dialog">
      <button
        type="button"
        className="backdrop is-open"
        aria-label={t("onboarding.close")}
        onClick={() => void skip()}
        disabled={busy}
      />
      <div
        className="provider-picker-panel"
        role="dialog"
        aria-modal="true"
        aria-labelledby="provider-picker-title"
      >
        <div className="provider-picker-head">
          <h2 id="provider-picker-title">{t("onboarding.title")}</h2>
          <p className="provider-picker-lead">{t("onboarding.lead")}</p>
        </div>

        <div className="provider-picker-grid">
          {PRESETS.map((p) => (
            <button
              key={p.id}
              type="button"
              className={[
                "provider-picker-card",
                selected === p.id ? "provider-picker-card--active" : "",
              ]
                .filter(Boolean)
                .join(" ")}
              disabled={busy}
              data-testid={`provider-card-${p.id}`}
              onClick={() => selectPreset(p)}
            >
              <span className="provider-picker-card-title">
                {presetLabel(p)}
              </span>
              <span className="provider-picker-card-desc">
                {presetDescription(p)}
              </span>
            </button>
          ))}
        </div>

        <div className="provider-picker-form">
          {selected === "neuraldeep" ? (
            <label className="provider-picker-field">
              <span>{t("onboarding.neuralDeepDomain")}</span>
              <select
                className="provider-picker-input"
                disabled={busy}
                value={neuralDeepApiBase}
                onChange={(ev) => {
                  setNeuralDeepApiBase(ev.target.value);
                  setHubLogin(false);
                  setMismatchedHub(false);
                  setError(null);
                }}
                aria-label={t("onboarding.neuralDeepDomain")}
                data-testid="provider-neuraldeep-domain"
              >
                {NEURALDEEP_API_BASE_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {t(option.labelKey)}
                  </option>
                ))}
              </select>
            </label>
          ) : null}
          {selected === "codex" ? (
            <CodexAuthField
              providerName={preset.providerName}
              proxy={proxy.trim()}
              onCredentialsChange={codexCredentialsChanged}
              disabled={busy}
              onSigningOutChange={setSigningOut}
            />
          ) : (
            <label className="provider-picker-field">
              <span>{t("onboarding.apiKey")}</span>
              <div className="provider-picker-key-row">
                <input
                  className="provider-picker-input"
                  type={showKey ? "text" : "password"}
                  value={apiKey}
                  onChange={(ev) => setApiKey(ev.target.value)}
                  placeholder={preset.envKey || "sk-..."}
                  autoComplete="off"
                  data-testid="provider-api-key"
                />
                <button
                  type="button"
                  className="provider-picker-ghost-btn"
                  onClick={() => setShowKey((v) => !v)}
                >
                  {showKey ? t("onboarding.hideKey") : t("onboarding.showKey")}
                </button>
              </div>
            </label>
          )}

          {selected === "neuraldeep" ? (
            <NeuralDeepAuthField
              providerName={preset.providerName}
              proxy={proxy.trim()}
              hasExplicitKey={apiKey.trim() !== ""}
              apiBase={neuralDeepApiBase}
              descriptionKey="onboarding.neuralDeepAuth.description"
              fieldLabelKey="onboarding.neuralDeepAuth.fieldLabel"
              onConnectedChange={(connected, mismatch) => {
                setHubLogin(connected);
                setMismatchedHub(mismatch);
              }}
              disabled={busy}
              onSigningOutChange={setSigningOut}
            />
          ) : null}

          {showApiBase ? (
            <label className="provider-picker-field">
              <span>{t("onboarding.apiBase")}</span>
              <input
                className="provider-picker-input"
                value={apiBase}
                onChange={(ev) => setApiBase(ev.target.value)}
                placeholder="https://api.example.com/v1"
                aria-invalid={invalidBase}
                data-testid="provider-api-base"
              />
              {invalidBase ? (
                <span className="provider-picker-hint" role="alert">
                  {t("onboarding.invalidApiBase")}
                </span>
              ) : refreshOnly ? (
                <span
                  className="provider-picker-hint"
                  data-testid="provider-default-endpoint"
                >
                  {t("onboarding.defaultOpenAIEndpoint")}
                </span>
              ) : null}
            </label>
          ) : null}

          <label className="provider-picker-field">
            <span>{t("onboarding.proxy")}</span>
            <ProxyUrlField
              value={proxy}
              onChange={setProxy}
              ariaLabel={t("onboarding.proxy")}
              placeholder="socks5h://127.0.0.1:1080"
              inputClassName="provider-picker-input"
              rowClassName="provider-picker-key-row"
              buttonClassName="provider-picker-ghost-btn"
              dataTestId="provider-proxy"
            />
            <span className="provider-picker-hint">
              {t("onboarding.proxyHint")}
            </span>
          </label>

          {hubUrl ? (
            <a
              className="provider-picker-hub-link"
              href={hubUrl}
              target="_blank"
              rel="noopener noreferrer"
              data-testid="provider-hub-link"
            >
              {t("onboarding.openHub", { domain: new URL(hubUrl).host })} ↗
            </a>
          ) : null}

          <label className="provider-picker-field">
            <span>{t("onboarding.defaultModel")}</span>
            <div className="provider-picker-key-row">
              <Combobox
                value={modelId}
                selectedValue={pickedModel?.id ?? ""}
                disabled={busy}
                onChange={(value) => {
                  setError(null);
                  setManualModel(
                    manualChoice(
                      value,
                      preset.providerName + "/",
                      fetchedModels,
                    ),
                  );
                }}
                options={fetchedModels.map((m) => {
                  const label = m.name || m.id;
                  return {
                    value: m.id,
                    label: m.vision
                      ? t("settings.modelVisionOption", { model: label })
                      : label,
                  };
                })}
                placeholder={needsModel ? "" : preset.defaultModel}
                ariaLabel={t("onboarding.defaultModel")}
                testid="provider-model-id"
                openUp
              />
              <button
                type="button"
                className="provider-picker-ghost-btn"
                onClick={() => void fetchCatalog(false)}
                disabled={
                  busy || invalidBase || wrongHub || signingOut || modelsLoading
                }
                data-testid="provider-fetch-models"
              >
                {modelsLoading
                  ? t("onboarding.fetchingModels")
                  : refreshOnly || fetchedModels.length > 0
                    ? t("onboarding.refreshModels")
                    : t("onboarding.fetchModels")}
              </button>
            </div>
            {!connectionTest && modelsFetched && modelsError ? (
              <span
                className="provider-picker-hint"
                data-testid="provider-models-error"
              >
                {t(
                  routeBlocked
                    ? "onboarding.credentialRouteMismatch"
                    : "onboarding.modelsFetchFailed",
                )}
              </span>
            ) : null}
            {needsModel ? (
              <span
                className="provider-picker-hint"
                data-testid="provider-choose-model"
              >
                {fetchedModels.length
                  ? t("onboarding.chooseChatModel")
                  : t("onboarding.enterChatModel")}
              </span>
            ) : null}
            {pickedModel ? (
              <span
                className="provider-picker-hint"
                data-testid="provider-multimodal-note"
              >
                {pickedModel.vision
                  ? t("onboarding.modelMultimodalOn")
                  : t("onboarding.modelMultimodalOff")}
              </span>
            ) : null}
          </label>

          {error || testError ? (
            <div
              className="provider-picker-error"
              role="alert"
              data-testid="provider-error"
            >
              {error || testError}
            </div>
          ) : null}
          {tested && !testError ? (
            <div className="provider-picker-ok" data-testid="provider-test-ok">
              {t("onboarding.testOk")}
            </div>
          ) : null}
        </div>

        <div className="provider-picker-actions">
          <button
            type="button"
            className="provider-picker-secondary"
            onClick={() => void skip()}
            disabled={busy}
            data-testid="provider-skip"
          >
            {t("onboarding.skip")}
          </button>
          <button
            type="button"
            className="provider-picker-secondary"
            onClick={() => void fetchCatalog(true)}
            disabled={
              busy ||
              signingOut ||
              invalidBase ||
              wrongHub ||
              refreshOnly ||
              (connectionTest && modelsLoading)
            }
            data-testid="provider-test"
          >
            {t("onboarding.test")}
          </button>
          <button
            type="button"
            className="provider-picker-primary"
            onClick={() => void save()}
            disabled={
              busy || signingOut || invalidBase || needsModel || waitingForModel
            }
            data-testid="provider-save"
          >
            {t("onboarding.save")}
          </button>
        </div>
      </div>
    </div>
  );
}
