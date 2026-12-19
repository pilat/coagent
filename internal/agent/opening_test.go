package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_AStopReachesARunThatIsStillOpening(t *testing.T) {
	s, build := newScriptedServer(t)
	entered := make(chan struct{})
	s.onOpen = func(ctx context.Context, _ int64) (sessionwire.Opening, error) {
		close(entered)
		<-ctx.Done()
		return sessionwire.Opening{}, ctx.Err()
	}
	a := New(s, build)
	cancel, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	receive(t, entered)
	s.controls <- stopMessage(1)
	end := receive(t, s.ends)
	assert.Equal(t, int64(1), end.id)
	assert.Equal(t, context.Canceled.Error(), end.report.OpenError)
	cancel()
	receive(t, done)
}

func TestAgent_AModelSwitchWhileOpeningReachesTheFirstCall(t *testing.T) {
	s, build := newScriptedServer(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	requests := make(chan llmwire.Request, 1)
	s.onOpen = func(context.Context, int64) (sessionwire.Opening, error) {
		close(entered)
		<-release
		return s.opening, nil
	}
	s.onChat = func(_ context.Context, request llmwire.Request) (*llmwire.Response, error) {
		requests <- request
		return nil, context.Canceled
	}
	a := New(s, build)
	cancel, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	receive(t, entered)
	s.controls <- &agentv1.AttachResponse{
		RequestId: 7,
		Message: &agentv1.AttachResponse_SetModel{SetModel: &agentv1.SetModel{
			SessionId: 1,
			Model:     "replacement",
			Effort:    "high",
		}},
	}
	require.Equal(t, uint64(7), receive(t, s.answers))
	close(release)
	request := receive(t, requests)
	assert.Equal(t, "replacement", request.Model)
	assert.Equal(t, "high", request.Effort)
	end := receive(t, s.ends)
	assert.False(t, end.report.Panicked)
	cancel()
	receive(t, done)
}
