package localapi

import (
	"context"

	"github.com/pilat/coagent/internal/controllerapi"
)

type apiCallRead struct {
	sessionID int64
	callID    string
	maxBytes  int
}

func (b *apiBackend) ToolCall(
	_ context.Context, sessionID int64, callID string, maxBytes int,
) (controllerapi.ToolCallDetail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.callReads = append(b.callReads, apiCallRead{sessionID: sessionID, callID: callID, maxBytes: maxBytes})

	return b.call, nil
}

func (*apiBackend) ClientText(text string, width int) (string, bool) {
	runes := []rune(text)
	if len(runes) > width {
		return string(runes[:width]), true
	}

	return text, false
}

func (*apiBackend) MaskClientText(text string) string {
	return text
}
