//go:build miniapps

package api

type TraceActionStatus string

const (
	TraceActionSucceeded    TraceActionStatus = "succeeded"
	TraceActionFailed       TraceActionStatus = "failed"
	TraceActionDenied       TraceActionStatus = "denied"
	TraceActionMissing      TraceActionStatus = "missing_result"
	TraceActionCancelled    TraceActionStatus = "cancelled"
	TraceActionOrphanResult TraceActionStatus = "orphan_result"
)

type TraceMessage struct {
	Index      int             `json:"index"`
	Role       string          `json:"role"`
	Content    string          `json:"content,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  []TraceToolCall `json:"tool_calls,omitempty"`
	CreatedAt  string          `json:"created_at,omitempty"`
}

type TraceToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
}

type TraceArtifact struct {
	Path      string `json:"path,omitempty"`
	Kind      string `json:"kind,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
}

type TraceAction struct {
	Index              int               `json:"index"`
	SourceMessageIndex int               `json:"source_message_index,omitempty"`
	SourceTurn         int               `json:"source_turn,omitempty"`
	CallID             string            `json:"call_id,omitempty"`
	Name               string            `json:"name"`
	Kind               string            `json:"kind,omitempty"`
	Status             TraceActionStatus `json:"status"`
	Arguments          string            `json:"arguments,omitempty"`
	Result             string            `json:"result,omitempty"`
	Error              string            `json:"error,omitempty"`
	ResultFound        bool              `json:"result_found"`
	MissingResult      bool              `json:"missing_result,omitempty"`
	Denied             bool              `json:"denied,omitempty"`
	Failed             bool              `json:"failed,omitempty"`
	Orphan             bool              `json:"orphan,omitempty"`
	Permission         string            `json:"permission,omitempty"`
	StartedAt          string            `json:"started_at,omitempty"`
	FinishedAt         string            `json:"finished_at,omitempty"`
	DurationMS         int64             `json:"duration_ms,omitempty"`
	Artifacts          []TraceArtifact   `json:"artifacts,omitempty"`
}

type NormalizedTrace struct {
	SessionID               string         `json:"session_id,omitempty"`
	Messages                []TraceMessage `json:"messages,omitempty"`
	Actions                 []TraceAction  `json:"actions,omitempty"`
	ToolCallCount           int            `json:"tool_call_count"`
	SuccessfulToolCallCount int            `json:"successful_tool_call_count"`
	HasAssistantResult      bool           `json:"has_assistant_result"`
	LastAssistantResult     string         `json:"last_assistant_result,omitempty"`
}

type TraceScenarioCandidate struct {
	ID                     string   `json:"id"`
	Task                   string   `json:"task"`
	AcceptedOutcome        string   `json:"accepted_outcome"`
	ActionIndexes          []int    `json:"action_indexes,omitempty"`
	EvidenceMessageIndexes []int    `json:"evidence_message_indexes,omitempty"`
	Boundaries             []string `json:"boundaries,omitempty"`
	Confidence             float64  `json:"confidence"`
}

type TraceConfirmedScenario struct {
	CandidateID     string   `json:"candidate_id"`
	Task            string   `json:"task"`
	AcceptedOutcome string   `json:"accepted_outcome"`
	ActionIndexes   []int    `json:"action_indexes"`
	Boundaries      []string `json:"boundaries,omitempty"`
}

type RunFile struct {
	ID        string `json:"id"`
	OutputID  string `json:"output_id"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	Renderer  string `json:"renderer,omitempty"`
	Title     string `json:"title,omitempty"`
	Path      string `json:"path,omitempty"`
}
