package sessionstore

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestChatOutputs_StepRowsCarryTheirCallsAndStates(t *testing.T) {
	t.Parallel()

	store, _, project := newTestStore(t)
	root, _, err := store.CreateRoot(t.Context(), RootCreate{
		ProjectID: project,
		Model:     "m",
		Name:      "test",
		WorkDir:   "/project",
	})
	require.NoError(t, err)
	raw := storedCalls(t, "pending", "completed", "failed")
	_, _, err = appendPublished(t.Context(), store, root.ID,
		&transcript.Message{Role: llmwire.RoleAssistant, ToolCalls: raw}, sessionwire.OutputMessage, "step", false)
	require.NoError(t, err)
	_, err = appendMessages(t.Context(), store, root.ID, []*transcript.Message{
		{Role: llmwire.RoleTool, ToolCallID: "completed", Content: "ok"},
		{Role: llmwire.RoleTool, ToolCallID: "failed", Content: "bad", ToolError: true},
	})
	require.NoError(t, err)
	chatTestOutput(t, store, root.ID, "notice")
	_, err = store.Commit(t.Context(), sessionwire.Commit{
		SessionID: root.ID,
		Messages: []*transcript.Message{{
			Role:    llmwire.RoleAssistant,
			Content: "answer",
		}},
		Outputs: []sessionwire.Output{{
			Type:       sessionwire.OutputMessage,
			Content:    "answer",
			MessageRef: 0,
			Phase:      sessionwire.OutputPhaseFinal,
		}},
	})
	require.NoError(t, err)
	_, err = store.MarkSessionKilledWithOutput(t.Context(), root.ID, 0)
	require.NoError(t, err)

	forward, err := store.ChatOutputs(t.Context(), root.ID, 0, 100)
	require.NoError(t, err)
	backward, more, err := store.ChatOutputsBefore(t.Context(), root.ID, 0, 100)
	require.NoError(t, err)
	assert.False(t, more)
	assert.Equal(t, forward, backward)
	entry, _, err := store.ChatEntry(t.Context(), root.ID, 100)
	require.NoError(t, err)

	for _, page := range [][]ChatOutput{forward, backward, entry} {
		var steps int

		for _, row := range page {
			if row.Kind != outputKindStep {
				assert.Empty(t, row.ToolCalls)
				assert.Empty(t, row.States)

				continue
			}

			steps++
			assert.JSONEq(t, string(raw), string(row.ToolCalls))
			assert.Equal(
				t,
				map[string]string{"pending": "pending", "completed": "completed", "failed": "failed"},
				row.States,
			)
		}

		assert.Equal(t, 1, steps)
	}
}

func TestChatOutputs_FindsAResultStoredAfterALaterResponse(t *testing.T) {
	t.Parallel()

	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	_, _, err := appendPublished(
		t.Context(),
		store,
		root.ID,
		&transcript.Message{
			Role:      llmwire.RoleAssistant,
			ToolCalls: storedCalls(t, "first"),
		},
		sessionwire.OutputMessage,
		"first step",
		false,
	)
	require.NoError(t, err)
	_, err = appendMessage(t.Context(), store, root.ID,
		&transcript.Message{Role: llmwire.RoleAssistant, ToolCalls: storedCalls(t, "scheduled")})
	require.NoError(t, err)
	_, err = appendMessage(t.Context(), store, root.ID,
		&transcript.Message{Role: llmwire.RoleTool, ToolCallID: "first", Content: "late result", ToolError: true})
	require.NoError(t, err)
	rows, err := store.ChatOutputs(t.Context(), root.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "failed", rows[0].States["first"])
}

func TestSubagentMessages_CarryCallStates(t *testing.T) {
	t.Parallel()

	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	child, err := store.CreateSubagentSession(t.Context(), project, root.ID, root.ID, "general", "m", "")
	require.NoError(t, err)
	raw := storedCalls(t, "pending", "completed", "failed")
	_, err = appendMessages(t.Context(), store, child, []*transcript.Message{
		{Role: llmwire.RoleAssistant, ToolCalls: raw},
		{Role: llmwire.RoleTool, ToolCallID: "completed", Content: "ok"},
		{Role: llmwire.RoleTool, ToolCallID: "failed", Content: "bad", ToolError: true},
	})
	require.NoError(t, err)
	rows, more, err := store.SubagentMessages(t.Context(), child, 0, 10)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, rows, 3)
	assert.JSONEq(t, string(raw), string(rows[0].ToolCalls))
	assert.Equal(
		t,
		map[string]string{"pending": "pending", "completed": "completed", "failed": "failed"},
		rows[0].States,
	)
	assert.Empty(t, rows[1].States)
	assert.Empty(t, rows[2].States)
}

func TestSubagentTree_NamesTheSpawningCall(t *testing.T) {
	t.Parallel()

	store, db, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	description := "\tinspect  stored\n description "
	args, err := json.Marshal(map[string]string{"description": description})
	require.NoError(t, err)

	calls, err := json.Marshal([]llmwire.ToolCall{{ID: "task-parent", Name: "task", Arguments: args}})
	require.NoError(t, err)

	messageID, err := appendMessage(t.Context(), store, root.ID, &transcript.Message{
		Role:      llmwire.RoleAssistant,
		ToolCalls: calls,
	})
	require.NoError(t, err)

	child, err := store.CreateSubagentSession(t.Context(), project, root.ID, root.ID, "general", "m", "")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO subagent_links
		(parent_id, child_id, task_call_id, depth, state, created_at) VALUES (?, ?, 'task-parent', 1, 'running', ?)`,
		root.ID, child, time.Now().Unix())
	require.NoError(t, err)
	sessionstoretest.LinkRound(t, db, child, "running", "")
	_, err = db.ExecContext(
		t.Context(),
		"UPDATE subagent_rounds SET from_message_id = ? WHERE child_id = ?",
		messageID,
		child,
	)
	require.NoError(t, err)

	rows, err := store.SubagentTree(t.Context(), root.ID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "task-parent", rows[0].TaskCallID)
	assert.Equal(t, description, rows[0].Description)
}

func TestCallResult(t *testing.T) {
	t.Parallel()

	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	_, err := appendMessages(t.Context(), store, root.ID, []*transcript.Message{
		{Role: llmwire.RoleTool, ToolCallID: "done", Content: "before call", ToolError: true},
		{Role: llmwire.RoleAssistant, ToolCalls: storedCalls(t, "done", "bad", "waiting")},
		{Role: llmwire.RoleAssistant, ToolCalls: storedCalls(t, "other")},
		{Role: llmwire.RoleTool, ToolCallID: "done", Content: "first result"},
		{Role: llmwire.RoleTool, ToolCallID: "done", Content: "second result", ToolError: true},
		{Role: llmwire.RoleTool, ToolCallID: "bad", Content: "failure", ToolError: true},
	})
	require.NoError(t, err)

	for _, tt := range []struct {
		call  string
		state string
		text  string
	}{
		{call: "done", state: "completed", text: "first result"},
		{call: "bad", state: "failed", text: "failure"},
		{call: "waiting", state: "pending"},
	} {
		t.Run(tt.call, func(t *testing.T) {
			state, content, err := store.CallResult(t.Context(), root.ID, tt.call)
			require.NoError(t, err)
			assert.Equal(t, tt.state, state)
			assert.Equal(t, tt.text, content)
		})
	}
}

func storedCalls(t *testing.T, ids ...string) json.RawMessage {
	t.Helper()

	calls := make([]llmwire.ToolCall, 0, len(ids))

	for _, id := range ids {
		calls = append(calls, llmwire.ToolCall{ID: id, Name: "read", Arguments: []byte(`{"path":"file"}`)})
	}
	raw, err := json.Marshal(calls)
	require.NoError(t, err)

	return raw
}
