package session

import (
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

func sentMessageContent(input *sessionwire.InboxInput, content string) string {
	app := input.SenderApp()
	if app != "" {
		return fmt.Sprintf(
			"[Message from the program %q — sent through the local API, not by the human]\n\n%s",
			app,
			content,
		)
	}

	if run := input.SenderRun(); run > 0 {
		return fmt.Sprintf(
			"[Message from run #%d — put together by the server from the project's pipeline]\n\n%s", run, content)
	}

	id := input.SenderSessionID()
	if id <= 0 {
		return content
	}

	title, _ := input.Attributes[sessionwire.InputAttributeSenderTitle].(string)
	sender := fmt.Sprintf("coagent session #%d", id)

	if title != "" {
		sender += fmt.Sprintf(" %q", title)
	}

	return "[Message from " + sender + " — written by that session's agent, not by the human]\n\n" + content
}
