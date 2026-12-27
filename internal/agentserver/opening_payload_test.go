package agentserver

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func roundTripOpeningPayload(t *testing.T, overHTTP, filled bool) {
	t.Helper()
	var opening sessionwire.Opening
	requirePayloadJSONTags(t, reflect.TypeOf(opening))
	if filled {
		fillPayload(t, reflect.ValueOf(&opening).Elem())
	}

	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1))
	server.OpenRun(1, grantModelChoice("m"))
	t.Cleanup(func() { endRun(server, 1) })
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, false, true)
	// The zero payload deliberately has no record; activation itself always supplies one.
	run.opening = opening
	got, err := client.OpenSession(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, opening, got)
}
