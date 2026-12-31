package agentserver

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func releasingNotice(inputID int64, suffix, text string) sessionwire.Output {
	return sessionwire.Output{
		Type:          sessionwire.OutputMessage,
		Content:       logger.Redact(text),
		Key:           fmt.Sprintf("input:%d:%s", inputID, suffix),
		MessageRef:    -1,
		ReleasesInput: true,
	}
}

func persistedNotice(key, text string) sessionwire.Output {
	return sessionwire.Output{
		Type:        sessionwire.OutputMessage,
		Content:     logger.Redact(text),
		Key:         key,
		MessageRef:  -1,
		PersistOnly: true,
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
		output = releasingNotice(input.ID, "rejected", "⚠️ "+accept.Reason)
	case accept.State == sessionwire.InputStateHandled:
		return commandRow(input, accept.Answer)
	case input.Source == sessionwire.InputSourceSchedule:
		key := input.DeliveryKey
		if key == "" {
			key = strconv.FormatInt(input.ID, 10)
		}

		output = persistedNotice("schedule:"+key+":announcement", "⏰ scheduled\n\n"+input.RawContent)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "scheduler"}
	case app != "":
		output = persistedNotice(fmt.Sprintf("input:%d:sent", input.ID), "↪ from app "+app+"\n\n"+input.RawContent)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "agent"}
	case input.SenderRun() > 0:
		text := fmt.Sprintf("↪ from run #%d\n\n%s", input.SenderRun(), input.RawContent)
		output = persistedNotice(fmt.Sprintf("input:%d:sent", input.ID), text)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: string(input.Source)}
	case senderID > 0:
		name, _ := input.Attributes[sessionwire.InputAttributeSenderName].(string)
		text := fmt.Sprintf("↪ from #%d %s\n\n%s", senderID, name, input.RawContent)
		output = persistedNotice(fmt.Sprintf("input:%d:sent", input.ID), text)
		output.Attributes = map[string]any{sessionwire.OutputAttributeSource: "agent"}
	case signal != "":
		output = persistedNotice(fmt.Sprintf("input:%d:signal", input.ID), signal)
	default:
		return nil
	}

	return &output
}

func commandRow(input *sessionwire.InboxInput, fallback string) *sessionwire.Output {
	command := input.Command()
	if !sessionwire.IsLoopCommand(command) || command == sessionwire.CompactCommand {
		return nil
	}

	answer, ok := input.HeldAnswer()
	if !ok {
		answer = fallback
	}

	output := sessionwire.Output{
		Type:       sessionwire.OutputMessage,
		Content:    logger.Redact(answer),
		Key:        fmt.Sprintf("input:%d:%s:result", input.ID, strings.TrimPrefix(command, "/")),
		MessageRef: -1,
	}

	return &output
}
