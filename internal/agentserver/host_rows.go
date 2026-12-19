package agentserver

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/sessionwire"
)

func hostRow(inputID int64, suffix, text string, persistOnly, releasesInput bool) sessionwire.Output {
	return sessionwire.Output{
		Type:          sessionwire.OutputMessage,
		Content:       text,
		Key:           fmt.Sprintf("input:%d:%s", inputID, suffix),
		MessageRef:    -1,
		PersistOnly:   persistOnly,
		ReleasesInput: releasesInput,
	}
}

func inputRow(input *sessionwire.InboxInput, accept sessionwire.Accept) *sessionwire.Output {
	if input.Source == sessionwire.InputSourceCallResult {
		return nil
	}

	var output sessionwire.Output
	app := input.SenderApp()
	senderID := input.SenderSessionID()
	signal := input.SignalNotice()

	switch {
	case accept.State == sessionwire.InputStateRejected:
		output = hostRow(input.ID, "rejected", "⚠️ "+accept.Reason, false, true)
	case accept.State == sessionwire.InputStateHandled:
		return commandRow(input, accept.Answer)
	case input.Source == sessionwire.InputSourceSchedule:
		key := input.DeliveryKey
		if key == "" {
			key = strconv.FormatInt(input.ID, 10)
		}

		output = hostRow(input.ID, "", "⏰ scheduled\n\n"+input.RawContent, true, false)
		output.Key = "schedule:" + key + ":announcement"
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "scheduler"}
	case app != "":
		output = hostRow(input.ID, "sent", "↪ from app "+app+"\n\n"+input.RawContent, true, false)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "agent"}
	case senderID > 0:
		name, _ := input.Attributes[sessionwire.InputAttributeSenderName].(string)
		text := fmt.Sprintf("↪ from #%d %s\n\n%s", senderID, name, input.RawContent)
		output = hostRow(input.ID, "sent", text, true, false)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "agent"}
	case signal != "":
		output = hostRow(input.ID, "signal", signal, true, false)
	default:
		return nil
	}

	return &output
}

func commandRow(input *sessionwire.InboxInput, fallback string) *sessionwire.Output {
	command := strings.TrimPrefix(input.Command(), "/")
	if command != "help" && command != "status" && command != "schedules" {
		return nil
	}

	answer, ok := input.HeldAnswer()
	if !ok {
		answer = fallback
	}

	output := hostRow(input.ID, command+":result", answer, false, false)

	return &output
}
