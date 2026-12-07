//go:build miniapps

package miniapps

import (
	"encoding/json"
	"github.com/hijera/foxxycode-agent/external/miniapps/api"
)

const (
	SchemaVersion               = api.SchemaVersion
	KindMiniApp                 = api.KindMiniApp
	StateDraft                  = api.StateDraft
	StateReleased               = api.StateReleased
	RunPending                  = api.RunPending
	RunRunning                  = api.RunRunning
	RunWaitingForInput          = api.RunWaitingForInput
	RunWaitingForConfirmation   = api.RunWaitingForConfirmation
	RunSucceeded                = api.RunSucceeded
	RunFailed                   = api.RunFailed
	RunCancelled                = api.RunCancelled
	RunInterrupted              = api.RunInterrupted
	DistillationQueued          = api.DistillationQueued
	DistillationAnalyzing       = api.DistillationAnalyzing
	DistillationWaitingScenario = api.DistillationWaitingScenario
	DistillationCompleted       = api.DistillationCompleted
	DistillationFailed          = api.DistillationFailed
	DistillationCancelled       = api.DistillationCancelled
)

type AppState = api.AppState
type MiniApp = api.MiniApp
type Metadata = api.Metadata
type Requirements = api.Requirements
type ModelBinding = api.ModelBinding
type ProviderIdentity = api.ProviderIdentity
type Permissions = api.Permissions
type Input = api.Input
type Validation = api.Validation
type InputUI = api.InputUI
type RetryPolicy = api.RetryPolicy
type Step = api.Step
type Condition = api.Condition
type Ref = api.Ref
type SuccessSpec = api.SuccessSpec
type SuccessCheck = api.SuccessCheck
type Output = api.Output
type DisplaySpec = api.DisplaySpec
type RuntimePolicy = api.RuntimePolicy
type SourceEvidence = api.SourceEvidence
type AuthoringEvidence = api.AuthoringEvidence
type CatalogEntry = api.CatalogEntry
type RunStatus = api.RunStatus
type StepResult = api.StepResult
type RunArtifact = api.RunArtifact
type Run = api.Run
type ValidationIssue = api.ValidationIssue
type ValidationReport = api.ValidationReport
type CapabilitySet = api.CapabilitySet
type DistillationStatus = api.DistillationStatus
type DistillationJob = api.DistillationJob
type TraceActionStatus = api.TraceActionStatus
type TraceMessage = api.TraceMessage
type TraceToolCall = api.TraceToolCall
type TraceArtifact = api.TraceArtifact
type TraceAction = api.TraceAction
type NormalizedTrace = api.NormalizedTrace
type TraceScenarioCandidate = api.TraceScenarioCandidate
type TraceConfirmedScenario = api.TraceConfirmedScenario
type RunFile = api.RunFile

func cloneJSON[T any](in T) (T, error) {
	var out T
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}
