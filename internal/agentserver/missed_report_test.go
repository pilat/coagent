package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestReportRunEnd_AMissedAgentWaitsForItsEnd(t *testing.T) {
	server, client, token, ctx := controlFixture(t)
	model := &protocolModel{}
	server.OpenRun(1, ModelChoice{
		Model:  "m",
		Client: model,
	})
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	commands := server.treeControl(1)
	require.NoError(t, commands.attach())
	commands.miss(errDetached)
	_, err := client.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId: 1,
		RunError:  "context canceled",
	})
	require.ErrorContains(t, err, ErrAgentEnded.Error())
	select {
	case <-run.end:
		t.Fatal("a missed agent released its run before End could settle its tree")
	default:
	}
	assert.Contains(t, server.runs, int64(1))
	assert.Zero(t, model.closed)
	server.End(token, ErrAgentEnded)
	_, err = run.Wait(ctx)
	require.ErrorIs(t, err, ErrAgentEnded)
	assert.Equal(t, 1, model.closed)
}
