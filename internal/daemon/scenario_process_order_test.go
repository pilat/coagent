package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
)

type retryingFirstProcessAgent struct {
	agent.Server
	mu       sync.Mutex
	firstID  string
	refusals int
}

func TestHarnessScenario_RestartReportsInterruptedProcessesInStartOrder(t *testing.T) {
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "<process_completion>") {
			return textReply("interrupted processes observed")
		}
		if hasToolResultFor(messages, "bash") {
			return textReply("processes running before shutdown")
		}

		starts := &llmwire.Response{}

		for i := range processsupervisor.BackgroundProcessLimit {
			starts.ToolCalls = append(starts.ToolCalls, llmwire.ToolCall{
				ID:        fmt.Sprintf("start-%d", i),
				Name:      "bash",
				Arguments: []byte(`{"command":"sleep 30","background":true}`),
			})
		}

		return starts
	}
	dbPath := filepath.Join(t.TempDir(), "process-order-restart.db")
	first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	retrying := &retryingFirstProcessAgent{}
	first.decorateAgent = func(server agent.Server) agent.Server {
		retrying.Server = server

		return retrying
	}
	installScenarioProcessService(t, first)
	root := first.send("start four processes before shutdown", nil)
	first.waitAnswer(root, "processes running before shutdown")
	started := startedProcessIDs(t, first.messages(root))

	first.shutdown()
	assert.Equal(t, started[0], retrying.firstID)
	assert.Equal(t, 2, retrying.refusals)

	second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	installScenarioProcessService(t, second)
	collector := second.collect()
	require.NoError(t, second.mgr.Start(second.ctx))
	collector.waitIdleAfter(root, "interrupted processes observed")
	assert.Equal(t, started, processCompletionIDs(second.messages(root)))
}

func (a *retryingFirstProcessAgent) RegisterProcess(
	ctx context.Context,
	sessionID int64,
	process sessionwire.Process,
) error {
	if err := a.Server.RegisterProcess(ctx, sessionID, process); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.firstID == "" {
		a.firstID = process.ID
	}

	return nil
}

func (a *retryingFirstProcessAgent) FinalizeProcess(
	ctx context.Context,
	sessionID int64,
	processID string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	a.mu.Lock()
	refuse := processID == a.firstID && a.refusals < 2
	if refuse {
		a.refusals++
	}
	a.mu.Unlock()

	// Production retries delay the first record while unordered successors can commit.
	if refuse {
		return sessionwire.Process{}, errors.New("first process record refused")
	}

	return a.Server.FinalizeProcess(ctx, sessionID, processID, end)
}

func startedProcessIDs(t *testing.T, messages []llmwire.Message) []string {
	t.Helper()

	var started []string

	for i := range processsupervisor.BackgroundProcessLimit {
		result := toolResultForCallID(messages, fmt.Sprintf("start-%d", i))
		require.NotNil(t, result)

		id := backgroundProcessID([]llmwire.Message{*result})
		require.NotEmpty(t, id)

		started = append(started, id)
	}

	return started
}

func processCompletionIDs(messages []llmwire.Message) []string {
	var reported []string

	for _, message := range messages {
		_, after, found := strings.Cut(message.Content, "<process_completion>\nprocess_id: ")
		if !found {
			continue
		}

		id, _, _ := strings.Cut(after, "\n")
		reported = append(reported, id)
	}

	return reported
}
