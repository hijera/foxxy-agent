//go:build miniapps

package miniapps

import "github.com/hijera/foxxycode-agent/external/miniapps/api"

type ToolRequest = api.ToolRequest
type ModelRequest = api.ModelRequest
type AgentRequest = api.AgentRequest
type ToolExecutor = api.ToolExecutor
type ModelExecutor = api.ModelExecutor
type AgentExecutor = api.AgentExecutor
type RuntimeCapabilityChecker = api.RuntimeCapabilityChecker
type RunEvent = api.RunEvent
type EventSink = api.EventSink
type EventSinkFunc = api.EventSinkFunc
type Executors = api.Executors
type OperatorDecisions = api.OperatorDecisions

var ErrWaitingForConfirmation = api.ErrWaitingForConfirmation
var errWaitingForConfirmation = ErrWaitingForConfirmation
