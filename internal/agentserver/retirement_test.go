package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

func TestRetireSession_QueuesBeforeTheNextActivation(t *testing.T) {
	server, client, token, ctx := controlFixture(t)
	server.Launched(token)
	answer := server.RetireSession(1, 1)
	require.NotNil(t, answer)
	server.OpenRun(1, grantModelChoice("m"))
	t.Cleanup(func() { endRun(server, 1) })
	server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	stream, err := client.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	require.NoError(t, err)
	defer stream.Close()
	receiveTestTree(t, stream)
	retirement, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, retirement.GetRetireSession())
	activation, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, activation.GetActivate())
	assert.Less(t, retirement.GetSequence(), activation.GetSequence())
	_, err = client.Answer(ctx, &agentv1.AnswerRequest{RequestId: retirement.GetRequestId()})
	require.NoError(t, err)
	require.NoError(t, <-answer)
}
