package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

type refusingRunReportServer struct {
	*scriptedServer
	attempts chan reportedRun
}

func TestAgent_LeavesWhenAsked(t *testing.T) {
	s, build := newScriptedServer(t)
	entered := make(chan struct{})
	s.onChat = func(ctx context.Context, _ llmwire.Request) (*llmwire.Response, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	a := New(s, build)
	_, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	receive(t, entered)
	s.controls <- &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Shutdown{Shutdown: &agentv1.Shutdown{}}}
	end := receive(t, s.ends)
	assert.Equal(t, int64(1), end.id)
	assert.False(t, end.report.Panicked)
	receive(t, done)
	_, _, err := sessionbuild.Build(t.Context(), a.input(s.opening))
	require.ErrorContains(t, err, "session tool resources are closed")
}

func TestAgent_LeavesWhenItsReportIsRefused(t *testing.T) {
	script, build := newScriptedServer(t)
	s := &refusingRunReportServer{
		scriptedServer: script,
		attempts:       make(chan reportedRun, 1),
	}
	a := New(s, build)
	_, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	end := receive(t, s.attempts)
	assert.Equal(t, int64(1), end.id)
	receive(t, done)
	_, _, err := sessionbuild.Build(t.Context(), a.input(s.opening))
	require.ErrorContains(t, err, "session tool resources are closed")
}

func (s *refusingRunReportServer) ReportRunEnd(_ context.Context, id int64, report sessionwire.RunEnd) error {
	s.attempts <- reportedRun{
		id:     id,
		report: report,
	}
	return errors.New("report refused")
}
