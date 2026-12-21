//go:build http

package httpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

func (s *Server) registerOnboardingRoutes() {
	s.mux.HandleFunc("GET /foxxycode/onboarding/status", s.foxxycodeOnboardingStatusGet)
	s.mux.HandleFunc("PUT /foxxycode/onboarding/dismissed", s.foxxycodeOnboardingDismiss)
}

// Keep the marker in the agent home. Editor webviews can change origin on
// every launch, and different homes can share the same loopback address.
const onboardingMarker = "onboarding.dismissed"

func onboardingDismissed(home string) bool {
	if home == "" {
		return false
	}
	info, err := os.Lstat(filepath.Join(home, onboardingMarker))
	return err == nil && info.Mode().IsRegular()
}

func (s *Server) foxxycodeOnboardingDismiss(w http.ResponseWriter, _ *http.Request) {
	c := s.activeCfg()
	if c == nil || c.Paths.Home == "" {
		writeFoxxyCodeConfigErr(w, http.StatusInternalServerError, "profile unavailable")
		return
	}
	if err := saveOnboardingDismissal(c.Paths.Home); err != nil {
		s.log.Error("save onboarding dismissal", "error", err)
		writeFoxxyCodeConfigErr(w, http.StatusInternalServerError, "could not save onboarding dismissal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func saveOnboardingDismissal(home string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(home, onboardingMarker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) && onboardingDismissed(home) {
			return nil
		}
		return err
	}
	return f.Close()
}

type onboardingStatusDTO struct {
	FirstRun      bool `json:"first_run"`
	Dismissed     bool `json:"dismissed"`
	HasConfig     bool `json:"has_config"`
	HasProviders  bool `json:"has_providers"`
	HasModels     bool `json:"has_models"`
	HasAgentModel bool `json:"has_agent_model"`
	// Any configured model can be selected in chat, independently of agent.model.
	HasConfiguredModel  bool `json:"has_configured_model"`
	HasAgentCredentials bool `json:"has_agent_credentials"`
	// MissingAPIKeys lists every provider with no credential source at all.
	// Informational; the picker is not gated on it.
	MissingAPIKeys    []string               `json:"missing_api_keys"`
	SuggestedDefaults map[string]interface{} `json:"suggested_defaults,omitempty"`
}

func (s *Server) foxxycodeOnboardingStatusGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	c := s.activeCfg()
	if c == nil {
		writeFoxxyCodeConfigErr(w, http.StatusInternalServerError, "config unavailable")
		return
	}
	cfgPath := strings.TrimSpace(c.Paths.ConfigPath)
	_, statErr := os.Stat(cfgPath)
	hasConfig := statErr == nil
	firstRun := !hasConfig

	hasProviders := len(c.Providers) > 0
	hasModels := len(c.Models) > 0
	hasAgentModel := strings.TrimSpace(c.Agent.Model) != ""

	dto := onboardingStatusDTO{
		FirstRun:      firstRun,
		Dismissed:     onboardingDismissed(c.Paths.Home),
		HasConfig:     hasConfig,
		HasProviders:  hasProviders,
		HasModels:     hasModels,
		HasAgentModel: hasAgentModel,
		SuggestedDefaults: map[string]interface{}{
			"provider_name": "openai",
			"provider_type": "openai",
			"model":         "openai/gpt-4o",
			"max_tokens":    8192,
			"temperature":   0.2,
		},
	}
	dto.inspectProviders(c)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(dto); err != nil {
		s.log.Error("foxxycode onboarding status encode", "error", err)
	}
}

// Inspect credentials once per provider, even when several models share it.
// An explicit compatible endpoint can be keyless (e.g. Ollama). A stock
// OpenAI placeholder with no key or endpoint still needs setup.
func (s *onboardingStatusDTO) inspectProviders(c *config.Config) {
	agentProvider, _, _ := config.SplitModelRef(c.Agent.Model)
	agentProvider = strings.TrimSpace(agentProvider)
	configured := make(map[string]bool, len(c.Providers))
	for _, p := range c.Providers {
		hasCredentials := providerHasCredentials(c.Paths.Home, p, c.ProviderMayUseCLILogin(p.Name, p.Type))
		if !hasCredentials {
			s.MissingAPIKeys = append(s.MissingAPIKeys, p.Name)
		}
		if p.Name == agentProvider {
			s.HasAgentCredentials = hasCredentials
		}
		configured[p.Name] = hasCredentials || hasCustomModelEndpoint(p)
	}
	for _, m := range c.Models {
		name, _, err := config.SplitModelRef(m.Model)
		if err == nil && configured[strings.TrimSpace(name)] {
			s.HasConfiguredModel = true
			return
		}
	}
}

// A custom OpenAI or Anthropic server can be keyless. Only inspect the
// address here: startup must never dial it or run a credential command.
func hasCustomModelEndpoint(p config.ProviderConfig) bool {
	if (p.Type != "openai" && p.Type != "anthropic") || p.APIBase == "" {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(p.APIBase))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return false
		}
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	if host == "" {
		return false
	}
	for _, kind := range []string{"openai", "anthropic"} {
		standard, err := url.Parse(llm.ProviderEndpoint(kind, ""))
		if err == nil && strings.EqualFold(host, standard.Hostname()) {
			return false
		}
	}
	return true
}

// providerHasCredentials mirrors the resolution order of
// config.ProviderConfig.EffectiveAPIKey plus the managed OAuth logins, but
// without executing anything: a non-empty api_key (a literal, "~", or a
// "${VAR}" reference that failed to expand all count - the user did configure
// one), an api_key_command (never run here - the status is read on every UI
// start and must not spawn a shell), the conventional NAME_API_KEY variable, or
// a stored login for neuraldeep, codex or devin.
func providerHasCredentials(home string, p config.ProviderConfig, cliLogin bool) bool {
	if strings.TrimSpace(p.APIKey) != "" {
		return true
	}
	if strings.TrimSpace(p.APIKeyCommand) != "" {
		return true
	}
	if env := config.ProviderAPIKeyEnvVarName(p.Name); env != "" && strings.TrimSpace(os.Getenv(env)) != "" {
		return true
	}
	switch strings.TrimSpace(p.Type) {
	case "neuraldeep":
		st, err := llm.InspectNeuralDeepAuth(config.NeuralDeepAuthPath(home, p.Name))
		return err == nil && st.Connected && st.MatchesHub(p.APIBase)
	case "codex":
		st, err := llm.InspectCodexAuth(config.CodexAuthPath(home, p.Name), cliLogin)
		return err == nil && st.Connected
	case "devin":
		st, err := llm.InspectDevinAuth(config.DevinAuthPath(home, p.Name), cliLogin)
		return err == nil && st.Connected
	}
	return false
}
