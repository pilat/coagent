package daemon

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestScenario_AMemoryReachesTheNextSessionOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ready := make(chan struct{})
	release := make(chan struct{})
	defer closeOnce(release)
	requests := &sourcesRequests{}
	h := newHarness(t, harnessOptions{
		observeRequest: requests.record,
		respond:        memoryOpeningRespond(ready, release),
	})
	running := h.send("RUNNING_SESSION", nil)
	requireBarrierSignal(t, ready, "running session did not reach its first model call")
	saver := h.ask("SAVE_MEMORY", "memory saved")
	result := toolResultForCallID(h.messages(saver), "save-memory")
	require.NotNil(t, result)
	assert.False(t, result.ToolError)
	assert.Contains(t, result.Content, "Saved memory")

	next := h.ask("NEXT_SESSION", "opening checked")
	otherProject := testProject(t, h.store, t.TempDir())
	other, err := h.mgr.Send(h.ctx, otherProject, "OTHER_PROJECT", "fake-model", nil)
	require.NoError(t, err)
	h.waitAnswer(other, "opening checked")
	closeOnce(release)
	h.waitAnswer(running, "running finished")
	h.reply(running, "CONTINUE_RUNNING", "running finished")

	assertMemoryOpening(t, requests.forSession(t, saver)[0], false)
	assertMemoryOpening(t, requests.forSession(t, next)[0], true)
	assertMemoryOpening(t, requests.forSession(t, other)[0], false)
	runningRequests := requests.forSession(t, running)
	require.GreaterOrEqual(t, len(runningRequests), 3)
	for _, request := range runningRequests {
		assertMemoryOpening(t, request, false)
	}
}

func memoryOpeningRespond(
	ready chan struct{},
	release <-chan struct{},
) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "SAVE_MEMORY") {
			if !hasToolResultFor(messages, "memory_save") {
				return callReply("save-memory", "memory_save", `{"text":"Shared project preference."}`)
			}

			return textReply("memory saved")
		}
		if hasUserContaining(messages, "RUNNING_SESSION") {
			if !hasToolResultFor(messages, "ls") {
				closeOnce(ready)
				if !closedInTime(release) {
					return textReply("release timed out")
				}

				return callReply("after-save", "ls", `{"path":"."}`)
			}

			return textReply("running finished")
		}

		return textReply("opening checked")
	}
}

func assertMemoryOpening(t *testing.T, request providerRequest, present bool) {
	t.Helper()
	var opening string
	for _, message := range request.Messages {
		if !present {
			assert.NotContains(t, string(message.Content), "Shared project preference.")
		}
		if message.Role == llmwire.RoleUser && opening == "" {
			require.NoError(t, json.Unmarshal(message.Content, &opening))
		}
	}
	require.NotEmpty(t, opening)
	if present {
		assert.Contains(t, opening, "Shared project preference.")
		assert.Contains(t, opening, "# YOUR MEMORIES\nPer-project memories. Manage with memory_save / memory_delete.\n")
		return
	}

	assert.NotContains(t, opening, "Shared project preference.")
}
