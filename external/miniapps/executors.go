//go:build miniapps

package miniapps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
	"github.com/hijera/foxxycode-agent/internal/miniappmodel"
)

// ConfigSource resolves the configuration a Mini Assistant step should run against.
// The HTTP transport passes the server's live accessor, so a provider, key,
// model, or MCP change saved in Settings reaches the next step instead of the
// next restart. A nil source, or one that returns nil, is treated as "no
// configuration" rather than panicking mid-run.
type ConfigSource func() *config.Config

func staticConfigSource(cfg *config.Config) ConfigSource {
	return func() *config.Config { return cfg }
}

func (source ConfigSource) resolve() *config.Config {
	if source == nil {
		return nil
	}
	return source()
}

// BuiltinToolExecutor adapts the registered FoxxyCode tools to deterministic
// Mini Assistant steps. Permission-bearing tools are rejected because a background
// Mini Assistant run has no interactive ACP approval. The restricted constructors
// enforce an explicit allowlist even when a caller accidentally passes a nil
// slice; the live variant carries no separate allowlist on purpose — the live
// registry, the interactive-permission refusal and the app's reviewed
// Permissions.Tools are its gates.
type ProviderModelExecutor struct {
	source  ConfigSource
	factory func(llm.ProviderInput) (llm.Provider, error)
}

func NewProviderModelExecutor(cfg *config.Config) *ProviderModelExecutor {
	return NewLiveProviderModelExecutor(staticConfigSource(cfg))
}

// NewLiveProviderModelExecutor resolves the configuration on every step, so a
// model or key edited in Settings applies to the next llm step.
func NewLiveProviderModelExecutor(source ConfigSource) *ProviderModelExecutor {
	return &ProviderModelExecutor{source: source, factory: llm.NewProvider}
}

func (e *ProviderModelExecutor) SetProviderFactory(factory func(llm.ProviderInput) (llm.Provider, error)) {
	if e != nil && factory != nil {
		e.factory = factory
	}
}

func (e *ProviderModelExecutor) ValidateMiniAppCapabilities(app MiniApp) error {
	if e == nil {
		return errors.New("model configuration is unavailable")
	}
	cfg := e.source.resolve()
	if cfg == nil {
		return errors.New("model configuration is unavailable")
	}
	for _, binding := range app.Requirements.ModelBindings {
		if _, _, err := miniappmodel.ModelConfigForBinding(cfg, binding.ID, binding.Selection, binding.Model, binding.Provider.Type, binding.Provider.BaseURL); err != nil {
			return err
		}
	}
	return nil
}

func (e *ProviderModelExecutor) providerForBinding(binding ModelBinding) (llm.Provider, error) {
	if e == nil {
		return nil, errors.New("model configuration is unavailable")
	}
	cfg := e.source.resolve()
	if cfg == nil {
		return nil, errors.New("model configuration is unavailable")
	}
	modelCfg, modelRef, err := miniappmodel.ModelConfigForBinding(cfg, binding.ID, binding.Selection, binding.Model, binding.Provider.Type, binding.Provider.BaseURL)
	if err != nil {
		return nil, err
	}
	resolved, err := modelCfg.ResolveLLM(modelRef)
	if err != nil {
		return nil, err
	}
	factory := e.factory
	if factory == nil {
		factory = llm.NewProvider
	}
	provider, err := factory(llm.ProviderInput{
		Type: resolved.ProviderType, Model: resolved.Model, APIKey: resolved.APIKey,
		BaseURL: resolved.BaseURL, ProxyURL: resolved.ProxyURL, AuthPath: resolved.AuthPath,
		MaxTokens: resolved.MaxTokens, Temperature: resolved.Temperature,
	})
	if err != nil {
		return nil, err
	}
	return provider, nil
}

func (e *ProviderModelExecutor) ExecuteModel(ctx context.Context, req ModelRequest) (any, error) {
	provider, err := e.providerForBinding(req.Binding)
	if err != nil {
		return nil, err
	}
	response, err := provider.Complete(ctx, []llm.Message{{Role: llm.RoleUser, Content: req.Prompt}}, nil)
	if err != nil {
		return nil, fmt.Errorf("model step: %w", err)
	}
	if response == nil {
		return nil, errors.New("model step returned no response")
	}
	content := strings.TrimSpace(response.Content)
	if req.OutputSchema == nil {
		return content, nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(content), &decoded); err != nil {
		return nil, fmt.Errorf("model output is not JSON: %w", err)
	}
	if err := validateJSONType(decoded, req.OutputSchema); err != nil {
		return nil, err
	}
	return decoded, nil
}
