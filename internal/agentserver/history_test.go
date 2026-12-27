package agentserver

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestLoadActiveMessages_DropsInvalidStoredReasoning(t *testing.T) {
	t.Parallel()
	store, db, _, root := protocolDatabase(t)
	valid := json.RawMessage(`{"reasoning":"keep these bytes","tokens":3}`)
	result, err := store.Commit(t.Context(), sessionwire.Commit{
		SessionID: root,
		Messages: []*transcript.Message{
			{Role: "assistant", Content: "valid reasoning", ReasoningRaw: valid},
			{Role: "assistant", Content: "invalid reasoning", ReasoningRaw: json.RawMessage(`{"reasoning":"replace"}`)},
			{Role: "assistant", Content: "no reasoning"},
		},
	})
	require.NoError(t, err)
	require.Len(t, result.MessageIDs, 3)
	_, err = db.ExecContext(
		t.Context(),
		`UPDATE messages SET reasoning_raw = ? WHERE id = ?`,
		"{broken",
		result.MessageIDs[1],
	)
	require.NoError(t, err)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	messages, err := client.LoadActiveMessages(t.Context(), root)
	require.NoError(t, err)
	require.Len(t, messages, 3)
	assert.Equal(t, valid, messages[0].ReasoningRaw)
	assert.Empty(t, messages[1].ReasoningRaw)
	assert.Nil(t, messages[2].ReasoningRaw)
	for i, content := range []string{"valid reasoning", "invalid reasoning", "no reasoning"} {
		assert.Equal(t, result.MessageIDs[i], messages[i].ID)
		assert.Equal(t, root, messages[i].SessionID)
		assert.Equal(t, content, messages[i].Content)
	}
}
