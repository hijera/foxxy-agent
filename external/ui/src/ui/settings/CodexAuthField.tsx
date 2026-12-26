import { useEffect, useRef, useState } from "react";
import { FieldLabel } from "./FieldHint";
import { useT } from "../i18n/I18nProvider";

type AuthStatus = {
  connected: boolean;
  source?: string;
  account_id?: string;
  /**
   * The row the Codex CLI login on the server serves, when this row may not
   * use it: that login is one account and stands in for one codex row.
   */
  cli_login_row?: string;
};

type DeviceLogin = {
  login_id?: string;
  verification_url?: string;
  user_code?: string;
  status?: string;
  connected?: boolean;
  error?: string;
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

export function CodexAuthField(props: {
  providerName: string;
  proxy?: string;
  onCredentialsChange?: () => void;
  onSigningOutChange?: (pending: boolean) => void;
  disabled?: boolean;
}) {
  const { t } = useT();
  const providerName = props.providerName.trim();
  const endpoint = `/foxxycode/providers/${encodeURIComponent(providerName)}/codex-auth`;
  const [status, setStatus] = useState<AuthStatus>({ connected: false });
  const { onCredentialsChange, onSigningOutChange } = props;
  const signOutRequest = useRef<AbortController | null>(null);
  const [login, setLogin] = useState<DeviceLogin | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    setLogin(null);
    setLoading(false);
    setError("");
    if (!providerName) {
      setStatus({ connected: false });
      return;
    }
    const controller = new AbortController();
    void (async () => {
      try {
        const response = await fetch(endpoint, {
          method: "GET",
          signal: controller.signal,
        });
        if (!response.ok) {
          throw new Error(await responseError(response));
        }
        setStatus((await response.json()) as AuthStatus);
      } catch (err) {
        if (!controller.signal.aborted) {
          setError(err instanceof Error ? err.message : String(err));
        }
      }
    })();
    return () => controller.abort();
  }, [endpoint, providerName]);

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
        setLogin((current) => ({ ...current, ...next }));
        if (next.status === "completed") {
          setStatus({ connected: true, source: "foxxycode" });
          onCredentialsChange?.();
          setLoading(false);
          return;
        }
        if (next.status === "failed") {
          setError(next.error || t("settings.codexAuth.signInFailed"));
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
  }, [endpoint, login?.login_id, login?.status, onCredentialsChange, t]);

  const signIn = async () => {
    if (!providerName) return;
    setLoading(true);
    setError("");
    setLogin(null);
    try {
      // JSON even without a payload: the server refuses any other content
      // type, the ones a cross-site page could send without a preflight.
      const response = await fetch(`${endpoint}/device`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(
          props.proxy === undefined ? {} : { proxy: props.proxy },
        ),
      });
      if (!response.ok) {
        throw new Error(await responseError(response));
      }
      const next = (await response.json()) as DeviceLogin;
      if (!next.login_id || !next.verification_url || !next.user_code) {
        throw new Error(t("settings.codexAuth.incompleteResponse"));
      }
      setLogin(next);
      window.open(next.verification_url, "_blank", "noopener,noreferrer");
    } catch (err) {
      setLoading(false);
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  useEffect(
    () => () => {
      // A late response must not clear a different provider's catalog.
      if (signOutRequest.current) {
        signOutRequest.current.abort();
        signOutRequest.current = null;
        onSigningOutChange?.(false);
      }
    },
    [endpoint, onSigningOutChange],
  );

  const signOut = async () => {
    const controller = new AbortController();
    signOutRequest.current = controller;
    onSigningOutChange?.(true);
    setLoading(true);
    setError("");
    try {
      const response = await fetch(endpoint, {
        method: "DELETE",
        signal: controller.signal,
      });
      if (!response.ok) {
        throw new Error(await responseError(response));
      }
      const next = (await response.json()) as AuthStatus;
      if (controller.signal.aborted) return;
      setStatus(next);
      setLogin(null);
      onCredentialsChange?.();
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

  const connectedLabel =
    status.source === "codex_cli"
      ? t("settings.codexAuth.connectedCli")
      : t("settings.codexAuth.connectedChatGPT");

  return (
    <div className="settings-row" data-testid="codex-auth-field">
      <FieldLabel
        label={t("settings.codexAuth.accountLabel")}
        description={t("settings.codexAuth.description")}
      />
      {status.connected ? (
        <p className="settings-muted codex-auth-status">{connectedLabel}</p>
      ) : null}
      {!status.connected && status.cli_login_row ? (
        <p
          className="settings-field-desc"
          data-testid="codex-auth-cli-other-row"
        >
          {t("codexAuth.cliLoginOtherRow", { row: status.cli_login_row })}
        </p>
      ) : null}
      {login?.user_code && login.verification_url ? (
        <div className="codex-auth-device">
          <p className="settings-field-desc">
            {t("settings.codexAuth.enterCode")}
          </p>
          <code className="codex-auth-code">{login.user_code}</code>
          <a
            className="settings-btn"
            href={login.verification_url}
            target="_blank"
            rel="noreferrer"
          >
            {t("settings.codexAuth.openSignIn")}
          </a>
          {login.status !== "failed" && login.status !== "completed" ? (
            <span className="settings-muted">
              {t("settings.codexAuth.waitingConfirmation")}
            </span>
          ) : null}
        </div>
      ) : null}
      <div className="codex-auth-actions">
        {status.connected && status.source === "foxxycode" ? (
          <button
            type="button"
            className="settings-btn settings-btn-danger"
            disabled={props.disabled || loading}
            onClick={() => void signOut()}
          >
            {loading
              ? t("settings.codexAuth.signingOut")
              : t("settings.codexAuth.signOut")}
          </button>
        ) : (
          <button
            type="button"
            className="settings-btn settings-btn-primary"
            data-testid="codex-auth-sign-in"
            disabled={props.disabled || !providerName || loading}
            onClick={() => void signIn()}
          >
            {loading
              ? t("settings.codexAuth.waitingChatGPT")
              : t("settings.codexAuth.signIn")}
          </button>
        )}
      </div>
      {!providerName ? (
        <p className="settings-field-desc">
          {t("settings.codexAuth.providerNameRequired")}
        </p>
      ) : null}
      {error ? <p className="settings-error">{error}</p> : null}
    </div>
  );
}
