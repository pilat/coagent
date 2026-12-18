package session

import (
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

func sentMessageContent(batch *boundaryBatch, input *sessionwire.InboxInput, content string) string {
	app, _ := input.Attributes[sessionwire.InputAttributeSenderApp].(string)
	if input.Source == sessionwire.InputSourceAgent && app != "" {
		batch.commit.Outputs = append(batch.commit.Outputs, sessionwire.Output{
			Type:        sessionwire.OutputMessage,
			Content:     "↪ from app " + app + "\n\n" + content,
			PersistOnly: true,
			Key:         fmt.Sprintf("input:%d:sent", input.ID),
			Attributes:  map[string]any{sourceAttribute: "agent"},
			MessageRef:  -1,
		})

		return fmt.Sprintf(
			"[Message from the program %q — sent through the local API, not by the human]\n\n%s",
			app,
			content,
		)
	}

	id, _ := input.Attributes[sessionwire.InputAttributeSenderSessionID].(float64)
	if input.Source != sessionwire.InputSourceAgent || id <= 0 {
		return content
	}

	name, _ := input.Attributes[sessionwire.InputAttributeSenderName].(string)
	title, _ := input.Attributes[sessionwire.InputAttributeSenderTitle].(string)
	sender := fmt.Sprintf("coagent session #%d", int64(id))

	if title != "" {
		sender += fmt.Sprintf(" %q", title)
	}

	batch.commit.Outputs = append(batch.commit.Outputs, sessionwire.Output{
		Type:        sessionwire.OutputMessage,
		Content:     fmt.Sprintf("↪ from #%d %s\n\n%s", int64(id), name, content),
		PersistOnly: true,
		Key:         fmt.Sprintf("input:%d:sent", input.ID),
		Attributes:  map[string]any{sourceAttribute: "agent"},
		MessageRef:  -1,
	})

	return "[Message from " + sender + " — written by that session's agent, not by the human]\n\n" + content
}
