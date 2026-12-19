package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/sessionwire"
)

type retirementAnswerServer struct {
	*scriptedServer
	entered chan struct{}
	release chan struct{}
}

func TestAgent_ARetirementFinishesBeforeItsAnswerIsDelivered(t *testing.T) {
	script, build := newScriptedServer(t)
	s := &retirementAnswerServer{
		scriptedServer: script,
		entered:        make(chan struct{}),
		release:        make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-s.release:
		default:
			close(s.release)
		}
	})
	a := New(s, build)
	cancel, done := startAgent(t, a)
	a.retireSession(t.Context(), 1, 1)
	receive(t, s.entered)
	a.mu.Lock()
	retirement := a.retiring[1]
	a.mu.Unlock()
	if retirement != nil {
		select {
		case <-retirement:
		default:
			t.Error("the retirement still depends on delivery of its answer")
		}
	}
	a.retireSession(t.Context(), 2, 1)
	assert.Equal(t, uint64(2), receive(t, s.answers))
	close(s.release)
	cancel()
	receive(t, done)
}

func (s *retirementAnswerServer) Answer(ctx context.Context, requestID uint64,
	previews map[string]sessionwire.OutputPreview, err error,
) error {
	if requestID == 1 {
		close(s.entered)
		<-s.release
	}
	return s.scriptedServer.Answer(ctx, requestID, previews, err)
}
