package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type committedStepStore struct {
	*sessionstore.Store
	once   sync.Once
	landed chan struct{}
}

func (s *committedStepStore) Commit(ctx context.Context, c sessionwire.Commit) (*sessionwire.CommitResult, error) {
	result, err := s.Store.Commit(ctx, c)
	if err != nil {
		return result, err
	}
	for _, message := range c.Messages {
		if message.Role == "assistant" && len(message.ToolCalls) > 0 {
			s.once.Do(func() {
				close(s.landed)
				<-ctx.Done()
			})
		}
	}
	return result, nil
}

func TestScenario_StopRightAfterAStepCommitsSettlesItOnce(t *testing.T) {
	landed := make(chan struct{})
	marker := filepath.Join(t.TempDir(), "command-ran")
	h := newHarness(t, harnessOptions{
		loopStore: func(store *sessionstore.Store) agentserver.Store {
			return &committedStepStore{Store: store, landed: landed}
		},
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "later input") {
				return textReply("later answer")
			}
			return callReply("stopped-call", "bash", mustQuoteCommand("touch "+marker))
		},
	})
	root := h.send("start work", nil)
	waitForScenarioSignal(t, landed, "committed assistant step")
	h.say(root, "/stop")
	require.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
	messages := h.messages(root)
	assert.Equal(t, 1, countAssistantToolCallsFor(messages, "bash"))
	assert.Equal(t, 1, countToolResultsFor(messages, "bash"))
	assert.Equal(t, "Stopped by user.", lastToolResultContent(messages, "bash"))
	_, err := os.Stat(marker)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "⏳ Stopping…" }))
	assert.Equal(
		t,
		1,
		h.countOutbox(
			root,
			func(text string) bool { return text == "⏸️ Session stopped\nCancelled background processes: 0" },
		),
	)
	assert.Zero(t, h.countOutbox(root, func(text string) bool { return strings.Contains(text, "Session error") }))
	h.reply(root, "later input", "later answer")
}

func mustQuoteCommand(command string) string {
	return `{"command":` + mustQuoteJSON(command) + `}`
}
