import { isDesktopShell } from "../desktopShell";
import { isEditorEmbed } from "../embedShell";
import { envStorageSuffix } from "../env/remoteEnv";

const DISMISSED = "foxxycode_onboarding_dismissed";

// Desktop and editor launchers can pick a new loopback port on each launch.
// Only their local server needs a cookie shared across ports. Keep ordinary
// web servers and remote environments independent.
function needsHostCookie(): boolean {
  return (
    envStorageSuffix() === "local" && (isDesktopShell() || isEditorEmbed())
  );
}

export function isOnboardingDismissed(): boolean {
  try {
    if (localStorage.getItem(`${DISMISSED}:${envStorageSuffix()}`) === "1")
      return true;
  } catch {
    // The host cookie may still be available.
  }
  try {
    return (
      needsHostCookie() &&
      document.cookie.split(";").some((c) => c.trim() === `${DISMISSED}=1`)
    );
  } catch {
    return false;
  }
}

export function dismissOnboarding(): void {
  // An editor iframe may silently reject cookies. Keep a per-origin copy too.
  try {
    localStorage.setItem(`${DISMISSED}:${envStorageSuffix()}`, "1");
  } catch {
    // The host cookie may still be available.
  }
  try {
    if (needsHostCookie()) {
      document.cookie = `${DISMISSED}=1; Path=/; Max-Age=31536000; SameSite=Lax`;
    }
  } catch {
    // Blocked storage must not prevent closing the picker.
  }
}

export type OnboardingStatus = {
  first_run: boolean;
  has_config: boolean;
  has_providers: boolean;
  has_models: boolean;
  /** Any model with a configured provider, including a keyless local endpoint. */
  has_configured_model?: boolean;
  has_agent_model: boolean;
  /** The provider behind agent.model has some credential source (key, command, env var, stored login). */
  has_agent_credentials: boolean;
  /** Providers with no credential source at all. Informational; the picker is not gated on it. */
  missing_api_keys: string[];
  suggested_defaults?: {
    provider_name?: string;
    provider_type?: string;
    model?: string;
    max_tokens?: number;
    temperature?: number;
  };
};

export async function fetchOnboardingStatus(): Promise<OnboardingStatus | null> {
  try {
    const res = await fetch("/foxxycode/onboarding/status");
    if (!res.ok) return null;
    return (await res.json()) as OnboardingStatus;
  } catch {
    return null;
  }
}

export function shouldShowOnboarding(status: OnboardingStatus | null): boolean {
  if (!status) return false;
  if (status.has_configured_model !== undefined)
    return !status.has_configured_model;
  // Older servers only report credentials for the agent's default provider.
  if (status.first_run) return true;
  if (!status.has_providers) return true;
  if (!status.has_models) return true;
  if (!status.has_agent_model) return true;
  return status.has_agent_credentials === false;
}
