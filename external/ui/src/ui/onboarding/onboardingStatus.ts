// The server owns this preference so that it follows FOXXYCODE_HOME even
// when an editor chooses another port or blocks cookies on the next launch.
export async function dismissOnboarding(): Promise<boolean> {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), 10000);
  try {
    const res = await fetch("/foxxycode/onboarding/dismissed", {
      method: "PUT",
      keepalive: true,
      signal: controller.signal,
    });
    return res.status === 204;
  } catch {
    return false;
  } finally {
    window.clearTimeout(timeout);
  }
}

export type OnboardingStatus = {
  first_run: boolean;
  dismissed?: boolean;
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
  if (!status || status.dismissed) return false;
  if (status.has_configured_model !== undefined)
    return !status.has_configured_model;
  // Older servers only report credentials for the agent's default provider.
  if (status.first_run) return true;
  if (!status.has_providers) return true;
  if (!status.has_models) return true;
  if (!status.has_agent_model) return true;
  return status.has_agent_credentials === false;
}
