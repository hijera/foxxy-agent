import { useEffect, useRef, useState } from "react";
import { FieldLabel } from "./FieldHint";
import { useT } from "../i18n/I18nProvider";
import { translate } from "../i18n/i18n";
import { providerAPIKeyEnvVarName } from "./providerApiKeyPlaceholder";

type AuthStatus = {
  connected: boolean;
  masked?: string;
  key_name?: string;
  /** Credential requests actually use: oauth | api_key | api_key_command | env | none. */
  source?: string;
  /** Hub that issued the stored login (recorded in the credential file). */
  hub?: string;
  /** Hub a sign-in for the endpoint queried with ?api_base= would use. */
  endpoint_hub?: string;
};

type DeviceLogin = {
  login_id?: string;
  verification_url?: string;
  user_code?: string;
  status?: string;
  connected?: boolean;
  error?: string;
  /** What the hub's own page calls this agent; see the notice beside the code. */
  hub_client?: string;
};

async function responseError(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { error?: unknown };
    if (typeof body.error === "string" && body.error.trim() !== "") {
      return body.error;
    }
  } catch {
    // Fall through to the HTTP status when the server did not return JSON.
  }
  return `HTTP ${response.status}`;
}

/**
 * NeuralDeepAuthField signs the provider in through the hub's device flow:
 * the browser and the FoxxyCode server may run on different machines, so the
 * server polls the hub while the user confirms the code on the portal. The
 * manual api_key field stays available above; when an explicit key shadows a
 * stored login the widget says so instead of pretending the login is active.
 */
export function NeuralDeepAuthField(props: {
  providerName: string;
  hasExplicitKey: boolean;
  /**
   * Endpoint currently picked in the form (canonical api_base). It may not be
   * saved yet, so it travels with every call: the device start carries it in
   * the body (the endpoint decides which hub mints the key) and the status
   * read asks for it, so a login issued by the other deployment is flagged.
   */
  apiBase: string;
  /**
   * i18n keys overriding the settings wording. The onboarding picker renders
   * the same widget but cannot point at the Logical models section, so it
   * carries its own copy.
   */
  descriptionKey?: string;
  fieldLabelKey?: string;
  /** Notified on every status read; the onboarding picker saves a keyless
   * provider row when the stored login is the credential. */
  onConnectedChange?: (connected: boolean, mismatchedHub: boolean) => void;
  onSigningOutChange?: (pending: boolean) => void;
  disabled?: boolean;
  /** Current unsaved provider proxy; undefined keeps the saved row route. */
  proxy?: string;
}) {
  const providerName = props.providerName.trim();
  const apiBase = props.apiBase.trim();
  const endpoint = `/foxxycode/providers/${encodeURIComponent(providerName)}/neuraldeep-auth`;
  const statusEndpoint = apiBase
    ? `${endpoint}?api_base=${encodeURIComponent(apiBase)}`
    : endpoint;
  const [status, setStatus] = useState<AuthStatus>({ connected: false });
  const [login, setLogin] = useState<DeviceLogin | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  // A stored login only authenticates the deployment that minted it: a key
  // issued by one hub is refused by the other, so a login whose recorded hub
  // is not the one the picked endpoint resolves to is not a credential for
  // this form. The parent's onConnectedChange is that decision (the onboarding
  // picker saves a keyless row exactly while it says the login is the
  // credential), so a mismatched login reports false here even though the
  // status read says "connected" - the widget still shows the mismatch note.
  const loginIsCredential = (next: AuthStatus): boolean => {
    if (!next.connected) {
      return false;
    }
    if (next.hub && next.endpoint_hub) {
      const hub = next.hub.replace(/\/+$/, "").toLowerCase();
      const endpointHub = next.endpoint_hub.replace(/\/+$/, "").toLowerCase();
      return hub === endpointHub;
    }
    return true;
  };
  // Every status the widget settles on reaches the parent: the onboarding
  // picker saves a keyless provider row exactly while this says the login is
  // the credential.
  const applyStatus = (next: AuthStatus) => {
    setStatus(next);
    const matches = loginIsCredential(next);
    props.onConnectedChange?.(
      matches,
      next.connected && !matches && next.source !== "env",
    );
  };
  // A pending login is tied to the provider it was started for, not to the
  // endpoint currently picked: switching the endpoint mid-flow keeps polling
  // (the key is minted by the hub the flow started with, and the status read
  // afterwards flags a mismatch), while a different provider name discards it.
  const lastProviderRef = useRef<string | null>(null);

  useEffect(() => {
    if (lastProviderRef.current !== providerName) {
      lastProviderRef.current = providerName;
      setLogin(null);
      setLoading(false);
      setError("");
    }
    if (!providerName) {
      // Through applyStatus, like every other settled status: a row with no
      // name has no login either, and the parent must hear that too or it
      // keeps treating a login as the credential after the name is cleared.
      applyStatus({ connected: false });
      return;
    }
    const controller = new AbortController();
    void (async () => {
      try {
        const response = await fetch(statusEndpoint, {
          method: "GET",
          signal: controller.signal,
        });
        if (!response.ok) {
          throw new Error(await responseError(response));
        }
        const next = (await response.json()) as AuthStatus;
        if (controller.signal.aborted) return;
        applyStatus(next);
        // A status read that succeeds retires whatever an earlier one said:
        // the message would otherwise outlive its cause until the provider
        // name changed.
        setError("");
      } catch (err) {
        if (!controller.signal.aborted) {
          setError(err instanceof Error ? err.message : String(err));
        }
      }
    })();
    return () => controller.abort();
  }, [statusEndpoint, providerName]);

  useEffect(() => {
    const loginID = login?.login_id;
    if (!loginID || login.status === "completed" || login.status === "failed") {
      return;
    }
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      try {
        const response = await fetch(
          `${endpoint}/device/${encodeURIComponent(loginID)}`,
          { method: "GET" },
        );
        if (!response.ok) {
          throw new Error(await responseError(response));
        }
        const next = (await response.json()) as DeviceLogin;
        if (cancelled) return;
        if (next.status === "completed") {
          // Publishing "completed" reruns this effect and cancels the poll.
          // Wait until the status read has finished before doing that.
          // Re-read the stored status: the poll response carries no masked
          // key, and "Signed in ()" with an empty mask reads as a bug. The
          // whole re-read resolves after the cancelled check above (another
          // await point per response), so the settled status is applied only
          // if the widget is still showing this flow - a sign-in that finishes
          // after the user picked another domain or preset must not flip the
          // parent's "the login is the credential" switch back on.
          let settled: AuthStatus = { connected: true, source: "oauth" };
          try {
            const statusResponse = await fetch(statusEndpoint, {
              method: "GET",
            });
            if (statusResponse.ok) {
              settled = (await statusResponse.json()) as AuthStatus;
            }
          } catch {
            // The optimistic status stands: the login completed even if the
            // masked-key read did not.
          }
          if (cancelled) {
            return;
          }
          setLogin((current) => ({ ...current, ...next }));
          applyStatus(settled);
          setLoading(false);
          return;
        }
        setLogin((current) => ({ ...current, ...next }));
        if (next.status === "failed") {
          setError(
            next.error ||
              translate("settings.neuralDeepAuth.error.signInFailed"),
          );
          setLoading(false);
          return;
        }
        timer = setTimeout(() => void poll(), 1000);
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : String(err));
          setLoading(false);
        }
      }
    };
    timer = setTimeout(() => void poll(), 500);
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
    };
  }, [endpoint, statusEndpoint, login?.login_id, login?.status]);

  const signIn = async () => {
    if (!providerName) return;
    setLoading(true);
    setError("");
    setLogin(null);
    try {
      // Always JSON: the server refuses any other content type, the ones a
      // cross-site page could send without a preflight.
      const response = await fetch(`${endpoint}/device`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...(apiBase ? { api_base: apiBase } : {}),
          ...(props.proxy === undefined ? {} : { proxy: props.proxy }),
        }),
      });
      if (!response.ok) {
        throw new Error(await responseError(response));
      }
      const next = (await response.json()) as DeviceLogin;
      if (!next.login_id || !next.verification_url || !next.user_code) {
        throw new Error(
          translate("settings.neuralDeepAuth.error.incompleteResponse"),
        );
      }
      setLogin(next);
      window.open(next.verification_url, "_blank", "noopener,noreferrer");
    } catch (err) {
      setLoading(false);
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const { onSigningOutChange } = props;
  const signOutRequest = useRef<AbortController | null>(null);
  useEffect(
    () => () => {
      if (signOutRequest.current) {
        signOutRequest.current.abort();
        signOutRequest.current = null;
        onSigningOutChange?.(false);
      }
    },
    [endpoint, onSigningOutChange],
  );

  const signOut = async () => {
    if (signOutRequest.current) return;
    const controller = new AbortController();
    signOutRequest.current = controller;
    onSigningOutChange?.(true);
    setLoading(true);
    setError("");
    try {
      const response = await fetch(
        props.proxy === undefined
          ? endpoint
          : `${endpoint}?proxy=${encodeURIComponent(props.proxy)}`,
        { method: "DELETE", signal: controller.signal },
      );
      if (!response.ok) {
        throw new Error(await responseError(response));
      }
      const next = (await response.json()) as AuthStatus;
      if (controller.signal.aborted) return;
      applyStatus(next);
      setLogin(null);
    } catch (err) {
      if (!controller.signal.aborted)
        setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (!controller.signal.aborted) {
        signOutRequest.current = null;
        setLoading(false);
        onSigningOutChange?.(false);
      }
    }
  };

  const { t } = useT();
  const shadowed =
    status.connected &&
    (props.hasExplicitKey ||
      (status.source && status.source !== "oauth" && status.source !== "none"));
  // The NAME_API_KEY variable of the server wins over the login too, and it
  // follows the row's name: a row called "openai" reads OPENAI_API_KEY. The
  // api_key field is empty then, so the note names the variable instead.
  const shadowEnv =
    !props.hasExplicitKey && status.source === "env"
      ? providerAPIKeyEnvVarName(providerName)
      : "";
  // A key minted by one deployment is not honored by the other; say so while
  // the login is the credential in use, instead of letting requests fail.
  const hubMismatch =
    status.connected &&
    !shadowed &&
    !!status.hub &&
    !!status.endpoint_hub &&
    status.hub.replace(/\/+$/, "").toLowerCase() !==
      status.endpoint_hub.replace(/\/+$/, "").toLowerCase();

  return (
    <div className="settings-row" data-testid="neuraldeep-auth-field">
      <FieldLabel
        label={t(props.fieldLabelKey ?? "settings.neuralDeepAuth.fieldLabel")}
        description={t(
          props.descriptionKey ?? "settings.neuralDeepAuth.description",
        )}
      />
      {status.connected ? (
        <p className="settings-muted codex-auth-status">
          {t("settings.neuralDeepAuth.connected", {
            masked: status.masked || "",
          })}
        </p>
      ) : null}
      {shadowed ? (
        <p
          className="settings-field-desc"
          data-testid="neuraldeep-auth-shadowed"
        >
          {shadowEnv
            ? t("settings.neuralDeepAuth.shadowedByEnv", { env: shadowEnv })
            : t("settings.neuralDeepAuth.shadowedByKey")}
        </p>
      ) : null}
      {hubMismatch ? (
        <p
          className="settings-field-desc"
          data-testid="neuraldeep-auth-hub-mismatch"
        >
          {t("settings.neuralDeepAuth.hubMismatch", {
            hub: status.hub || "",
            endpoint: apiBase,
          })}
        </p>
      ) : null}
      {login?.user_code && login.verification_url ? (
        <div className="codex-auth-device">
          <p className="settings-field-desc">
            {t("settings.neuralDeepAuth.enterCode")}
          </p>
          <code className="codex-auth-code">{login.user_code}</code>
          <a
            className="settings-btn"
            href={login.verification_url}
            target="_blank"
            rel="noreferrer"
          >
            {t("settings.neuralDeepAuth.openSignInPage")}
          </a>
          {/* The hub's page names the client by the identifier the agent
              presents, which is the hub's own and not this fork's. Saying so
              here is the difference between a recognised sign-in and one the
              user is right to abandon. */}
          {login.hub_client ? (
            <p className="settings-field-desc">
              {t("settings.neuralDeepAuth.hubClientNotice", {
                client: login.hub_client,
              })}
            </p>
          ) : null}
          {login.status !== "failed" && login.status !== "completed" ? (
            <span className="settings-muted">
              {t("settings.neuralDeepAuth.waiting")}
            </span>
          ) : null}
        </div>
      ) : null}
      <div className="codex-auth-actions">
        {status.connected ? (
          <button
            type="button"
            className="settings-btn settings-btn-danger"
            disabled={props.disabled || loading}
            onClick={() => void signOut()}
          >
            {loading
              ? t("settings.neuralDeepAuth.signingOut")
              : t("settings.neuralDeepAuth.signOut")}
          </button>
        ) : (
          <button
            type="button"
            className="settings-btn settings-btn-primary"
            data-testid="neuraldeep-auth-sign-in"
            disabled={props.disabled || !providerName || loading}
            onClick={() => void signIn()}
          >
            {loading
              ? t("settings.neuralDeepAuth.waitingForHub")
              : t("settings.neuralDeepAuth.signIn")}
          </button>
        )}
      </div>
      {!providerName ? (
        <p className="settings-field-desc">
          {t("settings.neuralDeepAuth.enterProviderName")}
        </p>
      ) : null}
      {error ? <p className="settings-error">{error}</p> : null}
    </div>
  );
}
