package controllerapi

const (
	ToolCallPending   = "pending"
	ToolCallCompleted = "completed"
	ToolCallFailed    = "failed"
)

// ToolCallInfo is a tool trail line with its stored result state when read.
type ToolCallInfo struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Argument string `json:"argument,omitempty"`
	State    string `json:"state,omitempty"`
}

// ToolCallDetail reads one stored call, retaining a batch as one call.
type ToolCallDetail struct {
	Call      ToolCallInfo `json:"call"`
	Arguments ClippedText  `json:"arguments"`
	Result    ClippedText  `json:"result"`
}

// ClippedText counts bytes omitted after masking and UTF-8 replacement.
type ClippedText struct {
	Text         string `json:"text"`
	OmittedBytes int64  `json:"omitted_bytes"`
}
