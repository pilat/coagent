package agentserver

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
)

func openTestTree(t *testing.T, server *Server, rootID int64) string {
	t.Helper()
	token, err := server.Open(rootID, sessionwire.Tree{})
	require.NoError(t, err)
	return token
}

func receiveTestTree(t *testing.T, stream agentv1connect.AgentServiceAttachClientStream) sessionwire.Tree {
	t.Helper()
	message, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, message.GetTree())
	require.EqualValues(t, 1, message.GetSequence())
	require.Zero(t, message.GetRequestId())
	var tree sessionwire.Tree
	require.NoError(t, json.Unmarshal(message.GetTree(), &tree))
	return tree
}
