//go:build miniapps

// Package miniappmodel resolves portable Mini Assistant model bindings against host configuration.
package miniappmodel

import (
	"errors"
	"fmt"
	"github.com/hijera/foxxycode-agent/internal/config"
	"strings"
)

func ModelConfigForBinding(base *config.Config, bindingID, selection, modelRef, providerType, baseURL string) (*config.Config, string, error) {
	if base == nil {
		return nil, "", errors.New("model configuration is unavailable")
	}
	modelRef = strings.TrimSpace(modelRef)
	if modelRef == "" && selection == "capability" {
		modelRef = strings.TrimSpace(base.Agent.Model)
	}
	if modelRef == "" {
		return nil, "", fmt.Errorf("model binding %q has no model", bindingID)
	}
	entry := base.FindModelEntry(modelRef)
	if entry == nil {
		return nil, "", fmt.Errorf("model binding %q references model %q that is not configured", bindingID, modelRef)
	}
	provider := base.FindProvider(entry.ProviderName())
	if provider == nil {
		return nil, "", fmt.Errorf("model binding %q references unavailable provider %q", bindingID, entry.ProviderName())
	}
	if want := strings.TrimSpace(providerType); want != "" && want != provider.Type {
		return nil, "", fmt.Errorf("model binding %q provider type does not match configured provider", bindingID)
	}
	if want := strings.TrimSpace(baseURL); want != "" && strings.TrimRight(want, "/") != strings.TrimRight(provider.APIBase, "/") {
		return nil, "", fmt.Errorf("model binding %q provider URL does not match configured provider", bindingID)
	}
	clone := *base
	clone.Providers = append([]config.ProviderConfig(nil), base.Providers...)
	clone.Models = append([]config.ModelEntry(nil), base.Models...)
	clone.Agent.Model = modelRef
	return &clone, modelRef, nil
}
