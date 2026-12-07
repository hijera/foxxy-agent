//go:build miniapps

package api

import (
	"context"
	"errors"
	"time"

	"github.com/hijera/foxxycode-agent/internal/cmdprofile"
)

// ToolRequest is the sanitized runtime boundary for deterministic tools.
// Arguments are already resolved against the current run references.
type ToolRequest struct {
	AppID     string
	RunID     string
	StepID    string
	Tool      string
	Arguments any
	Workspace string
	// CommandProfile is the document-embedded profile backing a cmd_* step,
	// attached by the runner from app.Requirements.Commands. Nil for ordinary
	// builtins and for cmd_* tools resolved from the live registry.
	CommandProfile *cmdprofile.ProfileSpec
}

// ModelRequest is a tool-free model invocation.
type ModelRequest struct {
	AppID        string
	RunID        string
	StepID       string
	Binding      ModelBinding
	Prompt       string
	OutputSchema map[string]any
}

// ModelMessage is a text turn in a tool-free model conversation.
type ModelMessage struct {
	Role    string
	Content string
}

// ModelCompletion sends a conversation to one resolved model. A nil response
// represents a provider that returned no result.
type ModelCompletion func(context.Context, []ModelMessage) (*string, error)

type ModelBackend interface {
	RuntimeCapabilityChecker
	OpenModel(ModelBinding) (ModelCompletion, error)
}

// AgentRequest is a bounded ReAct invocation. Tools is an explicit allowlist;
// an empty list is intentionally not widened by the runtime.
type AgentRequest struct {
	AppID        string
	RunID        string
	StepID       string
	Binding      ModelBinding
	Prompt       string
	Tools        []string
	MaxTurns     int
	OutputSchema map[string]any
	Workspace    string
}

type ToolExecutor interface {
	ExecuteTool(context.Context, ToolRequest) (any, error)
}

type ModelExecutor interface {
	ExecuteModel(context.Context, ModelRequest) (any, error)
}

type AgentExecutor interface {
	ExecuteAgent(context.Context, AgentRequest) (any, error)
}

// RuntimeCapabilityChecker lets concrete adapters reject unavailable
// dependencies before the runner creates a workspace or executes any step.
type RuntimeCapabilityChecker interface {
	ValidateMiniAppCapabilities(MiniApp) error
}

// RunEvent is the operator-safe incremental event contract. Data must never
// contain raw secret input values; Runner sanitizes it before emission.
type RunEvent struct {
	Type      string         `json:"type"`
	RunID     string         `json:"run_id"`
	AppID     string         `json:"app_id"`
	StepID    string         `json:"step_id,omitempty"`
	Status    RunStatus      `json:"status,omitempty"`
	Attempt   int            `json:"attempt,omitempty"`
	Message   string         `json:"message,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
}

type EventSink interface {
	Emit(context.Context, RunEvent) error
}

type EventSinkFunc func(context.Context, RunEvent) error

func (f EventSinkFunc) Emit(ctx context.Context, event RunEvent) error {
	if f == nil {
		return nil
	}
	return f(ctx, event)
}

// Executors groups the capabilities a Mini Assistant may invoke. A missing
// capability fails closed when a corresponding step is encountered.
type Executors struct {
	Tool   ToolExecutor
	Model  ModelExecutor
	Agent  AgentExecutor
	Events EventSink
}

type OperatorDecisions struct {
	Confirmations map[string]bool `json:"confirmations,omitempty"`
}

var ErrWaitingForConfirmation = errors.New("operator confirmation is required")
