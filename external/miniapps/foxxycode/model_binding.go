//go:build miniapps

package foxxycode

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hijera/foxxycode-agent/external/miniapps/api"
	"github.com/hijera/foxxycode-agent/internal/config"
)

func modelConfigForBinding(base *config.Config, binding api.ModelBinding) (*config.Config, string, error) {
	if base == nil {
		return nil, "", errors.New("model configuration is unavailable")
	}
	modelRef := strings.TrimSpace(binding.Model)
	if modelRef == "" && binding.Selection == "capability" {
		modelRef = strings.TrimSpace(base.Agent.Model)
	}
	if modelRef == "" {
		return nil, "", fmt.Errorf("model binding %q has no model", binding.ID)
	}
	entry := base.FindModelEntry(modelRef)
	if entry == nil {
		return nil, "", fmt.Errorf("model binding %q references model %q that is not configured", binding.ID, modelRef)
	}
	provider := base.FindProvider(entry.ProviderName())
	if provider == nil {
		return nil, "", fmt.Errorf("model binding %q references unavailable provider %q", binding.ID, entry.ProviderName())
	}
	if want := strings.TrimSpace(binding.Provider.Type); want != "" && want != provider.Type {
		return nil, "", fmt.Errorf("model binding %q provider type does not match configured provider", binding.ID)
	}
	if want := strings.TrimSpace(binding.Provider.BaseURL); want != "" && strings.TrimRight(want, "/") != strings.TrimRight(provider.APIBase, "/") {
		return nil, "", fmt.Errorf("model binding %q provider URL does not match configured provider", binding.ID)
	}
	clone := *base
	clone.Providers = append([]config.ProviderConfig(nil), base.Providers...)
	clone.Models = append([]config.ModelEntry(nil), base.Models...)
	clone.Agent.Model = modelRef
	return &clone, modelRef, nil
}
