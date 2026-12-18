package sessionwire

import (
	"errors"
	"time"
)

const (
	InputSourceUser       InputSource = "user"
	InputSourceAgent      InputSource = "agent"
	InputSourceProcess    InputSource = "process"
	InputSourceSubagent   InputSource = "subagent"
	InputSourceSchedule   InputSource = "schedule"
	InputSourceCallResult InputSource = "call_result"
)

const (
	InputStatePending   InputState = "pending"
	InputStateAccepted  InputState = "accepted"
	InputStateHandled   InputState = "handled"
	InputStateRejected  InputState = "rejected"
	InputStateCancelled InputState = "cancelled"
)

const (
	InputAttributeSenderSessionID = "sender_session_id"
	InputAttributeSenderApp       = "sender_app"
	InputAttributeSenderName      = "sender_name"
	InputAttributeSenderTitle     = "sender_title"
	InputAttributeSignalTargetID  = "signal_target_id"
	InputAttributeSignalNotice    = "signal_notice"
	// InputAttributeFollowUp* name the session and tool call that sent a subagent follow-up; never rendered to the model.
	InputAttributeFollowUpSessionID = "follow_up_session_id"
	InputAttributeFollowUpCallID    = "follow_up_call_id"
)

var ErrInputResolved = errors.New("session input already resolved")

type InputSource string

type InputState string

type InboxInput struct {
	ID                int64          `json:"id"`
	SessionID         int64          `json:"session_id"`
	Source            InputSource    `json:"source"`
	RawContent        string         `json:"raw_content"`
	Attributes        map[string]any `json:"attributes"`
	ReceivedAt        time.Time      `json:"received_at"`
	State             InputState     `json:"state"`
	ResolvedAt        *time.Time     `json:"resolved_at"`
	ResolutionReason  string         `json:"resolution_reason"`
	AcceptedMessageID int64          `json:"accepted_message_id"`
	DeliveryKey       string         `json:"delivery_key"`
}
