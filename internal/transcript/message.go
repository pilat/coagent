package transcript

import (
	"encoding/json"
	"time"
)

// Message is one durable append-only conversation row.
type Message struct {
	ID         int64  `json:"id"`
	SessionID  int64  `json:"session_id"`
	Role       string `json:"role"`
	Content    string `json:"content"`
	ToolCallID string `json:"tool_call_id"`
	ToolName   string `json:"tool_name"`
	// ToolError is the typed failure bit on tool result rows; pre-00032 rows
	// read as false.
	ToolError            bool            `json:"tool_error"`
	ToolCalls            json.RawMessage `json:"tool_calls,omitempty"`
	ReasoningContent     string          `json:"reasoning_content"`
	ReasoningRaw         json.RawMessage `json:"reasoning_raw,omitempty"`
	Attachments          json.RawMessage `json:"attachments,omitempty"`
	CostUSD              float64         `json:"cost_usd"`
	Usage                json.RawMessage `json:"usage,omitempty"`
	FinishType           string          `json:"finish_type"`
	ProviderFinishReason string          `json:"provider_finish_reason"`
	RejectedReason       string          `json:"rejected_reason"`
	CompactedAt          *time.Time      `json:"compacted_at"`
	CreatedAt            time.Time       `json:"created_at"`
}
