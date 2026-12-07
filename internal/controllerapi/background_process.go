package controllerapi

import "time"

type BackgroundProcessInfo struct {
	ID             string        `json:"id"`
	OwnerSessionID int64         `json:"owner_session_id"`
	State          string        `json:"state"`
	StartedAt      time.Time     `json:"started_at"`
	DeadlineAt     time.Time     `json:"deadline_at"`
	OutputBytes    int64         `json:"output_bytes"`
	EndedAt        *time.Time    `json:"ended_at,omitempty"`
	ExitCode       *int          `json:"exit_code,omitempty"`
	ToolCall       *ToolCallInfo `json:"tool_call,omitempty"`
}

type BackgroundProcessOutput struct {
	Process      BackgroundProcessInfo
	Output       []byte
	OmittedBytes int64
}
