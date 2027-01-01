package agentserver

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolToolPayloads struct {
	spawn  sessionwire.SubagentSpawn
	callID string
	owner  *protocolToolOwner
}

func TestSubagentPayloadsSurviveTheWire(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "socket", true: "http"}[overHTTP], func(t *testing.T) {
			for _, filled := range []bool{false, true} {
				t.Run(map[bool]string{false: "zero", true: "filled"}[filled], func(t *testing.T) {
					payloads := newProtocolToolPayloads(t, filled)
					owner := payloads.owner
					server := New(&protocolStore{}, nil, nil, owner, owner, nil, nil, nil, nil, nil, nil, nil)
					client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1))
					assertSubagentPayloads(t, client, payloads)
				})
			}
		})
	}
}

func newProtocolToolPayloads(t *testing.T, filled bool) protocolToolPayloads {
	t.Helper()
	payloads := protocolToolPayloads{owner: &protocolToolOwner{}}
	owner := payloads.owner
	if filled {
		for _, value := range []any{
			&payloads.spawn, &payloads.callID, &owner.result, &owner.stop,
		} {
			fillPayload(t, reflect.ValueOf(value).Elem())
		}
	}

	payloads.spawn.ParentID = 2
	owner.parent = owner.result.ChildID
	owner.pending = owner.result.Terminal

	return payloads
}

func assertSubagentPayloads(t *testing.T, client *agentclient.Client, payloads protocolToolPayloads) {
	t.Helper()
	owner := payloads.owner
	spawned, err := client.Spawn(t.Context(), payloads.spawn)
	require.NoError(t, err)
	assert.Equal(t, owner.result, spawned)
	assert.Equal(t, payloads.spawn, owner.recorded()[0].spawn)
	result, err := client.Result(t.Context(), 2, 31)
	require.NoError(t, err)
	assert.Equal(t, owner.result, result)
	stopped, err := client.StopChild(t.Context(), 2, 31)
	require.NoError(t, err)
	assert.Equal(t, owner.stop, stopped)
	parent, err := client.SendToChild(t.Context(), 2, 31, payloads.callID, "message")
	require.NoError(t, err)
	assert.Equal(t, owner.parent, parent)
	assert.Equal(t, protocolToolCall{
		method: "SendToChild",
		caller: 2,
		target: 31,
		callID: payloads.callID,
		text:   "message",
	}, owner.recorded()[3])
	pending, err := client.LinkPending(t.Context(), 2, payloads.callID)
	require.NoError(t, err)
	assert.Equal(t, owner.pending, pending)
}
