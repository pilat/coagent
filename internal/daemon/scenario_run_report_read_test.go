package daemon

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type runReportReadStore struct {
	agentserver.Store
	failing atomic.Bool
}

type runReportReadAgent struct {
	agent.Server
	store    *runReportReadStore
	tried    atomic.Bool
	reported chan runReportAttempt
}

type runReportAttempt struct {
	report sessionwire.RunEnd
	err    error
}

func TestScenario_AFailedReadAtRunEndDoesNotHoldItsRunnerOrStop(t *testing.T) {
	var store *runReportReadStore
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		loopStore: func(base *sessionstore.Store) agentserver.Store {
			store = &runReportReadStore{Store: base}
			return store
		},
	})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &runReportReadAgent{
			Server:   server,
			store:    store,
			reported: make(chan runReportAttempt, 1),
		}
	}
	root := h.send("finish despite the store read failure", nil)
	program, connected := h.agentClient(root).(*runReportReadAgent)
	require.True(t, connected, "the connected client preserves the run-report decorator")
	attempt := receiveRetirementValue(t, program.reported)
	if attempt.err != nil {
		require.NoError(
			t,
			program.Server.ReportRunEnd(h.ctx, root, attempt.report),
			"release the baseline runner for cleanup",
		)
	}
	require.NoError(t, attempt.err, "the failed session read must not reject an activated run's end report")
	h.waitUntil("the completed runner is joined", func() bool { return !h.mgr.HasActiveLoop(root) })
	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.sendToSession(h.ctx, root, "/stop") }()
	require.NoError(t, receiveRetirementValue(t, stopped))
	assert.False(t, h.mgr.HasActiveLoop(root))
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
}

func (s *runReportReadStore) GetSession(ctx context.Context, id int64) (*sessionwire.SessionRecord, error) {
	if s.failing.Load() {
		return nil, assert.AnError
	}
	return s.Store.GetSession(ctx, id)
}

func (a *runReportReadAgent) ReportRunEnd(ctx context.Context, id int64, report sessionwire.RunEnd) error {
	if !a.tried.CompareAndSwap(false, true) {
		return a.Server.ReportRunEnd(ctx, id, report)
	}
	a.store.failing.Store(true)
	err := a.Server.ReportRunEnd(ctx, id, report)
	a.store.failing.Store(false)
	a.reported <- runReportAttempt{
		report: report,
		err:    err,
	}
	return err
}
