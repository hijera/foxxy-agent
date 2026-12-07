//go:build miniapps

package foxxycode

import (
	"context"
	"errors"

	"github.com/hijera/foxxycode-agent/external/miniapps/api"
	"github.com/hijera/foxxycode-agent/internal/config"
	"github.com/hijera/foxxycode-agent/internal/llm"
)

// ProviderModelExecutor binds tool-free model requests to the live FoxxyCode configuration.
type ProviderModelExecutor struct {
	source  ConfigSource
	factory func(llm.ProviderInput) (llm.Provider, error)
}

func NewProviderModelExecutor(cfg *config.Config) *ProviderModelExecutor {
	return NewLiveProviderModelExecutor(func() *config.Config { return cfg })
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

func (e *ProviderModelExecutor) ValidateMiniAppCapabilities(app api.MiniApp) error {
	if e == nil {
		return errors.New("model configuration is unavailable")
	}
	cfg := resolveConfig(e.source)
	if cfg == nil {
		return errors.New("model configuration is unavailable")
	}
	for _, binding := range app.Requirements.ModelBindings {
		if _, _, err := modelConfigForBinding(cfg, binding); err != nil {
			return err
		}
	}
	return nil
}

func (e *ProviderModelExecutor) providerForBinding(binding api.ModelBinding) (llm.Provider, error) {
	if e == nil {
		return nil, errors.New("model configuration is unavailable")
	}
	cfg := resolveConfig(e.source)
	if cfg == nil {
		return nil, errors.New("model configuration is unavailable")
	}
	modelCfg, modelRef, err := modelConfigForBinding(cfg, binding)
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

// OpenModel resolves a binding once and opens a tool-free conversation.
func (e *ProviderModelExecutor) OpenModel(binding api.ModelBinding) (api.ModelCompletion, error) {
	provider, err := e.providerForBinding(binding)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, messages []api.ModelMessage) (*string, error) {
		prompt := make([]llm.Message, len(messages))
		for i, message := range messages {
			prompt[i] = llm.Message{Role: llm.Role(message.Role), Content: message.Content}
		}
		response, err := provider.Complete(ctx, prompt, nil)
		if err != nil || response == nil {
			return nil, err
		}
		return &response.Content, nil
	}, nil
}
