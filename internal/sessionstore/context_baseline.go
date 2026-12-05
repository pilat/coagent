package sessionstore

import (
	"encoding/json"
	"time"
)

// ContextBaseline is the last provider-measured context size, persisted across
// restarts. A measurement belongs to one model's window and tokenizer, so the
// model travels with the numbers.
type ContextBaseline struct {
	Model        string
	PromptTokens int
	MessageCount int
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

// ContextOverheadAttribute keys the remembered request overhead in session attributes.
const ContextOverheadAttribute = "context_overhead"

// ContextOverhead is the last len/4 estimate of the request parts a transcript
// does not store: the system prompt and the tool definitions.
type ContextOverhead struct {
	SystemPrompt int       `json:"system_prompt"`
	Tools        int       `json:"tools"`
	MeasuredAt   time.Time `json:"measured_at"`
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
