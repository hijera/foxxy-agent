//go:build miniapps

package miniapps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hijera/foxxycode-agent/external/miniapps/api"
)

// ModelRuntime implements model steps and authoring with an injected model backend.
type ModelRuntime struct {
	backend api.ModelBackend
}

func NewModelRuntime(backend api.ModelBackend) *ModelRuntime {
	return &ModelRuntime{backend: backend}
}

func (e *ModelRuntime) ValidateMiniAppCapabilities(app MiniApp) error {
	if e == nil || e.backend == nil {
		return errors.New("model configuration is unavailable")
	}
	return e.backend.ValidateMiniAppCapabilities(app)
}

func (e *ModelRuntime) openModel(binding ModelBinding) (api.ModelCompletion, error) {
	if e == nil || e.backend == nil {
		return nil, errors.New("model configuration is unavailable")
	}
	return e.backend.OpenModel(binding)
}

func (e *ModelRuntime) ExecuteModel(ctx context.Context, req ModelRequest) (any, error) {
	complete, err := e.openModel(req.Binding)
	if err != nil {
		return nil, err
	}
	response, err := complete(ctx, []api.ModelMessage{{Role: "user", Content: req.Prompt}})
	if err != nil {
		return nil, fmt.Errorf("model step: %w", err)
	}
	if response == nil {
		return nil, errors.New("model step returned no response")
	}
	content := strings.TrimSpace(*response)
	if req.OutputSchema == nil {
		return content, nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(content), &decoded); err != nil {
		return nil, fmt.Errorf("model output is not JSON: %w", err)
	}
	if err := api.ValidateJSONType(decoded, req.OutputSchema); err != nil {
		return nil, err
	}
	return decoded, nil
}
