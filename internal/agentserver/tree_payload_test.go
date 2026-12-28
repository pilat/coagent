package agentserver

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

func TestAttach_SendsTheTreeFirst(t *testing.T) {
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	tree := sessionwire.Tree{
		WorkDir:     "/project",
		WebSearch:   true,
		VirtualKeys: map[string]string{"BOX_CRED": "coagent-virtual-example"},
	}
	token, err := server.Open(1, tree)
	require.NoError(t, err)
	t.Cleanup(func() { server.End(token, ErrAgentEnded) })
	server.OpenRun(1, grantModelChoice("m"))
	t.Cleanup(func() { endRun(server, 1) })
	server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	client := agentv1connect.NewAgentServiceClient(bearerClient(socketTransport(t, server), token))
	stream, err := client.Attach(t.Context(), &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	assert.Equal(t, tree, receiveTestTree(t, stream))
	next, err := stream.Receive()
	require.NoError(t, err)
	assert.NotNil(t, next.GetActivate())
	assert.EqualValues(t, 2, next.GetSequence())
}

func roundTripTreePayload(t *testing.T, overHTTP, filled bool) {
	t.Helper()
	var tree sessionwire.Tree
	requirePayloadJSONTags(t, reflect.TypeOf(tree))
	if filled {
		fillPayload(t, reflect.ValueOf(&tree).Elem())
	}
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	token, err := server.Open(1, tree)
	require.NoError(t, err)
	t.Cleanup(func() { server.End(token, ErrAgentEnded) })
	client := agentv1connect.NewAgentServiceClient(bearerClient(protocolTransport(t, server, overHTTP), token))
	stream, err := client.Attach(t.Context(), &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	assert.Equal(t, tree, receiveTestTree(t, stream))
}
