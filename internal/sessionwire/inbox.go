package sessionwire

import (
	"errors"
	"strings"
	"time"
	"unicode"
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
	InputAttributeSenderRun       = "sender_run"
	InputAttributeSignalTargetID  = "signal_target_id"
	InputAttributeSignalRunID     = "signal_run_id"
	InputAttributeSignalNotice    = "signal_notice"
	InputAttributeStatus          = "status"
	InputAttributeSchedules       = "schedules"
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

// Command recognizes control syntax only from human and scheduled input.
func (i *InboxInput) Command() string {
	if i.Source != InputSourceUser && i.Source != InputSourceSchedule {
		return ""
	}

	text := strings.TrimLeftFunc(i.RawContent, unicode.IsSpace)
	if !strings.HasPrefix(text, "/") {
		return ""
	}

	return strings.Fields(text)[0]
}

// HeldAnswer returns the host's snapshot, including an explicitly empty answer.
func (i *InboxInput) HeldAnswer() (string, bool) {
	command := i.Command()
	key := strings.TrimPrefix(command, "/")
	answer, ok := i.Attributes[key].(string)

	return answer, ok && (command == StatusCommand || command == SchedulesCommand)
}

// SenderApp identifies program provenance only for sent messages.
func (i *InboxInput) SenderApp() string {
	if i.Source != InputSourceAgent {
		return ""
	}

	app, _ := i.Attributes[InputAttributeSenderApp].(string)

	return app
}

// SenderSessionID identifies session provenance only for sent messages.
func (i *InboxInput) SenderSessionID() int64 {
	if i.Source != InputSourceAgent {
		return 0
	}

	id, _ := i.Attributes[InputAttributeSenderSessionID].(float64)

	return int64(id)
}

// SenderRun identifies the run whose pipeline put a sent message together.
func (i *InboxInput) SenderRun() int64 {
	if i.Source != InputSourceAgent {
		return 0
	}

	id, _ := i.Attributes[InputAttributeSenderRun].(float64)

	return int64(id)
}

// SignalNotice returns the host's chat-only wording of an outcome signal.
func (i *InboxInput) SignalNotice() string {
	if i.Source != InputSourceSubagent {
		return ""
	}

	notice, _ := i.Attributes[InputAttributeSignalNotice].(string)

	return notice
}
