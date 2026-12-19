package agent

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

type retirementServer struct {
	*scriptedServer
	entered chan struct{}
	release chan struct{}
}

func TestAgent_AWaitingRunOpensOnlyAfterItsRetirementEnds(t *testing.T) {
	s, opened, cancel, done := retiringAgent(t)
	s.controls <- activateMessage(1)
	s.controls <- stopMessage(1)
	receive(t, s.ends)
	assert.Empty(t, opened, "a run must not open while its retirement is held")
	close(s.release)
	receive(t, s.answers)
	s.controls <- activateMessage(1)
	assert.Equal(t, int64(1), receive(t, opened))
	receive(t, s.ends)
	cancel()
	receive(t, done)
}

func TestAgent_AnotherSessionOpensWhileRetirementIsHeld(t *testing.T) {
	s, opened, cancel, done := retiringAgent(t)
	s.controls <- activateMessage(2)
	assert.Equal(t, int64(2), receive(t, opened))
	assert.Equal(t, int64(2), receive(t, s.ends).id)
	close(s.release)
	cancel()
	receive(t, done)
}

func TestAgent_AStopEndsARunWaitingForRetirementAndItReports(t *testing.T) {
	s, opened, cancel, done := retiringAgent(t)
	s.controls <- activateMessage(1)
	s.controls <- stopMessage(1)
	end := receive(t, s.ends)
	assert.Equal(t, int64(1), end.id)
	assert.False(t, end.report.Panicked)
	assert.Empty(t, opened, "stop must end the wait without opening the session")
	close(s.release)
	cancel()
	receive(t, done)
}

func TestAgent_ALaterRetirementKeepsTheEarlierRunBarrier(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, opened, cancel, done := retiringAgent(t)
		s.controls <- &agentv1.AttachResponse{
			RequestId: 2,
			Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{
				SessionId: 1,
			}},
		}
		synctest.Wait()
		assert.Empty(t, s.answers, "a retirement must not answer before an earlier retirement finishes")
		s.controls <- activateMessage(1)
		s.controls <- stopMessage(1)
		receive(t, s.ends)
		assert.Empty(t, opened, "a later retirement must not bypass the earlier one")
		close(s.release)
		answers := []uint64{receive(t, s.answers), receive(t, s.answers)}
		assert.ElementsMatch(t, []uint64{1, 2}, answers)
		cancel()
		receive(t, done)
	})
}

func retiringAgent(t *testing.T) (*retirementServer, chan int64, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	script, build := newScriptedServer(t)
	opened := make(chan int64, 4)
	script.onOpen = func(_ context.Context, id int64) (sessionwire.Opening, error) {
		opened <- id
		return sessionwire.Opening{}, errors.New("fixture opening refused")
	}
	server := &retirementServer{
		scriptedServer: script,
		entered:        make(chan struct{}),
		release:        make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-server.release:
		default:
			close(server.release)
		}
	})
	a := New(server, build)
	a.retiring[1] = server.release
	cancel, done := startAgent(t, a)
	script.controls <- &agentv1.AttachResponse{
		RequestId: 1,
		Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{
			SessionId: 1,
		}},
	}
	receive(t, server.entered)
	return server, opened, cancel, done
}

func (s *retirementServer) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return s.scriptedServer.Follow(ctx, func(message *agentv1.AttachResponse) {
		consume(message)
		if message.GetRequestId() == 1 {
			close(s.entered)
		}
	})
}
