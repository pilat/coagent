package session

import (
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

func signalNotice(batch *boundaryBatch, input *sessionwire.InboxInput) {
	notice := inputSignalNotice(input)
	if notice == "" {
		return
	}

	batch.commit.Outputs = append(batch.commit.Outputs, sessionwire.Output{
		Type:        sessionwire.OutputMessage,
		Content:     notice,
		PersistOnly: true,
		Key:         fmt.Sprintf("input:%d:signal", input.ID),
		MessageRef:  -1,
	})
}

func inputSignalNotice(input *sessionwire.InboxInput) string {
	if input.Source != sessionwire.InputSourceSubagent {
		return ""
	}

	notice, _ := input.Attributes[sessionwire.InputAttributeSignalNotice].(string)

	return notice
}
