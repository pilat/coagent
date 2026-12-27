package agentserver

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRunEnd_SurvivesBytesThatAreNotUTF8(t *testing.T) {
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	token := openTestTree(t, server, 1)
	t.Cleanup(func() { server.End(token, ErrAgentEnded) })
	server.OpenRun(1, grantModelChoice("m"))
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	client := agentclient.New(protocolTransport(t, server, true), token)
	err := client.ReportRunEnd(t.Context(), 1, sessionwire.RunEnd{
		OpenError: "open \xff file",
		RunError:  "run \xff command",
	})
	require.NoError(t, err, "a run's error must survive HTTP serialization")
	report, err := run.Wait(t.Context())
	require.NoError(t, err)
	require.Equal(t, "open \uFFFD file", report.OpenError)
	require.Equal(t, "run \uFFFD command", report.RunError)
}
