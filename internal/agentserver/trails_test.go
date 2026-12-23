package agentserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

type trailCountingStore struct {
	Store
	sessionReads int
	projectReads int
}

func TestCommit_LoadsTheCallerOnceForAllTrails(t *testing.T) {
	store, _, _, root := protocolDatabase(t)
	counted := &trailCountingStore{Store: store}
	server := New(counted, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	result, err := client.Commit(t.Context(), sessionwire.Commit{
		SessionID: root,
		Messages: []*transcript.Message{{
			Role:      "assistant",
			ToolCalls: storedTrailCall(t, "first"),
		}, {
			Role:      "assistant",
			ToolCalls: storedTrailCall(t, "second"),
		}},
		Unfired: sessionwire.Parts{Outputs: []sessionwire.Output{
			{Type: sessionwire.OutputMessage, Content: "first", Phase: sessionwire.OutputPhaseReply, MessageRef: 0},
			{Type: sessionwire.OutputMessage, Content: "second", Phase: sessionwire.OutputPhaseReply, MessageRef: 1},
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, counted.sessionReads)
	assert.Equal(t, 1, counted.projectReads)
	require.Len(t, result.Outputs, 2)
	assert.Contains(t, result.Outputs[0].Content, "first\n\n→ ls")
	assert.Contains(t, result.Outputs[1].Content, "second\n\n→ ls")
}

func storedTrailCall(t *testing.T, id string) []byte {
	t.Helper()
	encoded, err := json.Marshal([]llmwire.ToolCall{{
		ID:        id,
		Name:      "ls",
		Arguments: []byte(`{"path":"."}`),
	}})
	require.NoError(t, err)

	return encoded
}

func (s *trailCountingStore) GetSession(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error) {
	s.sessionReads++

	return s.Store.GetSession(ctx, sessionID)
}

func (s *trailCountingStore) GetProjectWorkDir(ctx context.Context, projectID int64) (string, error) {
	s.projectReads++

	return s.Store.GetProjectWorkDir(ctx, projectID)
}
