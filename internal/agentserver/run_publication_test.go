package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

type runStartEvents struct {
	Events
	started func(sessionID int64)
}

func TestReportRunStart_PublishesAfterReleasingRunRights(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	server.OpenRun(1, grantModelChoice("m"))
	server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	t.Cleanup(func() { endRun(server, 1) })
	publications := 0
	server.events = runStartEvents{started: func(sessionID int64) {
		publications++
		assert.Equal(t, int64(1), sessionID)
		if !server.runMu.TryLock() {
			t.Error("run publication holds the rights mutex")
			return
		}
		defer server.runMu.Unlock()
		assert.True(t, server.runs[sessionID].started)
	}}

	_, err := client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: 1})
	require.NoError(t, err)
	_, err = client.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: 1})
	require.Error(t, err)
	assert.Equal(t, 1, publications)
}

func (e runStartEvents) RunStarted(sessionID int64) {
	e.started(sessionID)
}
