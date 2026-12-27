package sessionwire

import (
	"encoding/json"
	"time"
)

// ContextOverheadAttribute keys the remembered request overhead in session attributes.
const ContextOverheadAttribute = "context_overhead"

const (
	SessionStatusActive      SessionStatus = "active"
	SessionStatusCompleted   SessionStatus = "completed"
	SessionStatusSuspended   SessionStatus = "suspended"
	SessionStatusError       SessionStatus = "error"
	SessionStatusStopping    SessionStatus = "stopping"
	SessionStatusStopped     SessionStatus = "stopped"
	SessionStatusTerminating SessionStatus = "terminating"
	SessionStatusKilled      SessionStatus = "killed"
)

// SessionStatus is the persisted sessions.status vocabulary. It is deliberately
// distinct from controller runtime state and daemon subagent-link state.
type SessionStatus string

// SessionRecord represents a row in the sessions table.
type SessionRecord struct {
	ID             int64          `json:"id"`
	ProjectID      int64          `json:"project_id"`
	Model          string         `json:"model"`
	ReasoningLevel string         `json:"reasoning_level"`
	MasterEnabled  bool           `json:"master_enabled"`
	Attributes     map[string]any `json:"attributes"`
	AgentType      string         `json:"agent_type"`
	ParentID       int64          `json:"parent_id"`
	RootID         int64          `json:"root_id"`
	Iteration      int            `json:"iteration"`
	Status         SessionStatus  `json:"status"`
	TodoItems      string         `json:"todo_items"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	KilledAt       *time.Time     `json:"killed_at"`
	// ModelInputGeneration advances only when model-bound input enters history;
	// zero means no such input has been committed.
	ModelInputGeneration int64 `json:"model_input_generation"`

	// The model guards the last provider-measured prompt size and transcript
	// length against model switches. Zero values mean no measurement.
	ContextBaselineModel        string `json:"context_baseline_model"`
	ContextBaselinePromptTokens int    `json:"context_baseline_prompt_tokens"`
	ContextBaselineMessageCount int    `json:"context_baseline_message_count"`

	// CompletionCheckCandidateID points at the hidden final-candidate assistant
	// message awaiting its deliberate second stop. Nil means no check pending.
	CompletionCheckCandidateID *int64 `json:"completion_check_candidate_id"`
	// A finalizing child resolves the last confirmed candidate to the full
	// answer instead of the ack. Nil means no confirmed answer is outstanding.
	CompletionCheckConfirmedAnswerID *int64 `json:"completion_check_confirmed_answer_id"`
	// EmptyStopStreak is the durable trailing count of empty no-wake stop
	// responses feeding loop detection's 3/6 escalation.
	EmptyStopStreak int `json:"empty_stop_streak"`
}

// ContextBaseline keeps the model with the measurement because its window
// and tokenizer determine what the numbers mean.
type ContextBaseline struct {
	Model        string `json:"model"`
	PromptTokens int    `json:"prompt_tokens"`
	MessageCount int    `json:"message_count"`
}

// ContextOverhead is the last len/4 estimate of the request parts a transcript
// does not store: the system prompt and the tool definitions.
type ContextOverhead struct {
	SystemPrompt int       `json:"system_prompt"`
	Tools        int       `json:"tools"`
	MeasuredAt   time.Time `json:"measured_at"`
}

type CompletionCheckState struct {
	CandidateID *int64 `json:"candidate_id"`
	// CandidateText lets confirmation publish the candidate instead of the
	// nudge ack without a second read. Empty when no candidate is pending.
	CandidateText        string `json:"candidate_text"`
	NudgedThisGeneration bool   `json:"nudged_this_generation"`
	ModelInputGeneration int64  `json:"model_input_generation"`
	EmptyStopStreak      int    `json:"empty_stop_streak"`
}

type FileReadRecord struct {
	MtimeUnixNano int64  `json:"mtime_unix_nano"`
	Size          int64  `json:"size"`
	Hash          string `json:"hash"`
}

// ContextBaseline returns the persisted measurement, or nil when none was
// taken on any model.
func (r *SessionRecord) ContextBaseline() *ContextBaseline {
	if r.ContextBaselineModel == "" || r.ContextBaselinePromptTokens <= 0 {
		return nil
	}

	return &ContextBaseline{
		Model:        r.ContextBaselineModel,
		PromptTokens: r.ContextBaselinePromptTokens,
		MessageCount: r.ContextBaselineMessageCount,
	}
}

// ContextOverhead returns the remembered overhead, or nil when none was recorded.
func (r *SessionRecord) ContextOverhead() *ContextOverhead {
	raw, ok := r.Attributes[ContextOverheadAttribute]
	if !ok {
		return nil
	}

	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}

	var overhead ContextOverhead
	if json.Unmarshal(encoded, &overhead) != nil || overhead.MeasuredAt.IsZero() {
		return nil
	}

	return &overhead
}

// Valid reports whether the value belongs to the persisted status vocabulary.
func (s SessionStatus) Valid() bool {
	switch s {
	case SessionStatusActive,
		SessionStatusCompleted,
		SessionStatusSuspended,
		SessionStatusError,
		SessionStatusStopping,
		SessionStatusStopped,
		SessionStatusTerminating,
		SessionStatusKilled:
		return true
	default:
		return false
	}
}

// LoopOwned reports whether the agent loop may set the persisted status.
func (s SessionStatus) LoopOwned() bool {
	return s == SessionStatusActive ||
		s == SessionStatusCompleted ||
		s == SessionStatusSuspended ||
		s == SessionStatusError ||
		s == SessionStatusStopped
}
