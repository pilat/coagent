package daemon

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestAppSend_ContinuesARootWithRetiredToolHistory(t *testing.T) {
	const readTool = `read_session`
	const sendTool = `send_to_session`
	retired := []string{
		`list_sessions`, `spawn_session`, readTool, sendTool,
		`subscribe`, `unsubscribe`, `stop_session`, `kill_session`,
	}
	requests := make(chan providerRequest, 1)
	h := newHarness(t, harnessOptions{respond: trivialRespond, observeRequest: func(req providerRequest) {
		select {
		case requests <- req:
		default:
		}
	}})
	root, target := h.createRoot(nil), h.createRoot(nil)
	args := fmt.Appendf(nil, `{"session_id":%d}`, target)
	calls, err := json.Marshal([]llmwire.ToolCall{
		{ID: "old-read", Name: readTool, Arguments: args},
		{ID: "old-send", Name: sendTool, Arguments: fmt.Appendf(nil, `{"session_id":%d,"message":"continue"}`, target)},
	})
	require.NoError(t, err)
	const signal = "[Signal from coagent: another session finished a turn with an answer.]"
	queued, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: root, Source: sessionwire.InputSourceSubagent, Content: signal,
		Attributes: map[string]any{
			sessionwire.InputAttributeSignalTargetID: target,
			sessionwire.InputAttributeSignalNotice:   "🔔 Session answered",
		},
	})
	require.NoError(t, err)
	_, err = h.store.Commit(h.ctx, sessionwire.Commit{
		SessionID: root,
		Messages: []*transcript.Message{
			{Role: llmwire.RoleUser, Content: "Check on the other session"},
			{Role: llmwire.RoleAssistant, ToolCalls: calls},
			{Role: llmwire.RoleTool, ToolCallID: "old-read", ToolName: readTool, Content: "An answer"},
			{Role: llmwire.RoleTool, ToolCallID: "old-send", ToolName: sendTool, Content: "Message queued"},
		},
		Accept: []sessionwire.Accept{
			{
				InputID:    queued.Input.ID,
				State:      sessionwire.InputStateAccepted,
				Content:    signal,
				LinkRef:    -1,
				ModelBound: true,
			},
		},
		Outputs: []sessionwire.Output{{
			Type: sessionwire.OutputMessage, Content: "🔔 Session answered", PersistOnly: true, MessageRef: -1,
			Key: fmt.Sprintf("input:%d:signal", queued.Input.ID),
		}},
	})
	require.NoError(t, err)

	h.startInboxWake()
	id, err := h.mgr.SendForApp(h.ctx, "bot", root, "What should we do next?", "", nil)
	require.NoError(t, err)
	assert.Equal(t, root, id)
	waitSettledAnswer(t, h, root, "done")
	assertAppTurnOver(t, h, root, root, true)
	var req providerRequest
	select {
	case req = <-requests:
	default:
		t.Fatal("no provider request")
	}
	require.NotEmpty(t, req.Tools)
	for _, schema := range req.Tools {
		assert.NotContains(t, retired, schema.Function.Name)
	}
	names := make(map[string]string)
	results := make(map[string]string)
	for _, message := range req.Messages {
		for _, call := range message.ToolCalls {
			names[call.ID] = call.Function.Name
		}
		if message.Role == llmwire.RoleTool {
			var content string
			require.NoError(t, json.Unmarshal(message.Content, &content))
			results[message.ToolCallID] = content
		}
	}
	assert.Equal(t, map[string]string{"old-read": readTool, "old-send": sendTool}, names)
	assert.Equal(t, map[string]string{"old-read": "An answer", "old-send": "Message queued"}, results)
	encoded, err := json.Marshal(req.Messages)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), signal)
	rows, err := h.store.ChatOutputs(h.ctx, root, 0, 100)
	require.NoError(t, err)
	for _, row := range rows {
		if row.Content == "🔔 Session answered" {
			assert.Equal(t, target, row.SignalTargetID)
			return
		}
	}
	t.Fatal("missing old signal row")
}
