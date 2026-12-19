package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AFollowUpGetsTheResultAfterTheToolsEnd(t *testing.T) {
	for _, async := range []bool{false, true} {
		name := "send_to_subagent"
		if async {
			name = "async inputReady"
		}
		t.Run(name, func(t *testing.T) {
			s := newRetirementDeliveryScenario(t, async)
			done := s.input(s.ctx, async)
			assert.Zero(t, s.link(s.child).DeliveredAt, "the outcome was delivered while its tools were alive")
			closeOnce(s.probe.release)
			closeOnce(s.parentRelease)
			request := receiveRetirementValue(t, s.parentStep)
			assert.False(t, request.carried, "a parent request carried the outcome before retirement")
			closeOnce(s.message.release)
			require.NoError(t, receiveRetirementValue(t, done))
			assert.GreaterOrEqual(t, receiveRetirementValue(t, s.parentResult), 1)
			waitForScenarioSignal(t, s.finalized, "finalization delivery completes")
			s.waitAnswer(s.child, "delivery follow-up answered")
			s.waitDelivered(s.child)
			assert.Equal(t, 1, freshOutcomeCount(s.messages(s.root), "kept delivery outcome"))
		})
	}
}

func TestScenario_AStoppedRootKeepsTheResultWhileItsChildRetires(t *testing.T) {
	s := newRetirementDeliveryScenario(t, false)
	done := s.input(s.ctx, false)
	assert.Zero(t, s.link(s.child).DeliveredAt, "the outcome was delivered before retirement")
	closeOnce(s.probe.release)
	stopped := make(chan error, 1)
	go func() { stopped <- s.mgr.sendToSession(s.ctx, s.root, "/stop") }()
	s.waitUntil("root stop crosses the retirement gap", func() bool {
		return s.session(s.root).Status == sessionwire.SessionStatusStopping
	})
	closeOnce(s.parentRelease)
	closeOnce(s.message.release)
	require.NoError(t, receiveRetirementValue(t, done))
	require.NoError(t, receiveRetirementValue(t, stopped))
	waitForScenarioSignal(t, s.finalized, "saved result finalization completes")
	s.reply(s.root, "NEXT_AFTER_DELIVERY_STOP", "parent received delivery outcome")
	assert.Equal(t, 1, freshOutcomeCount(s.messages(s.root), "kept delivery outcome"))
}

func TestScenario_ACancelledFollowUpLeavesTheResultForFinalization(t *testing.T) {
	s := newRetirementDeliveryScenario(t, false)
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	done := s.input(ctx, false)
	assert.Zero(t, s.link(s.child).DeliveredAt)
	closeOnce(s.probe.release)
	fenceCtx, fenceCancel := context.WithTimeout(s.ctx, time.Second)
	defer fenceCancel()
	unlock, err := s.mgr.lockSessionTree(fenceCtx, s.child)
	require.NoError(t, err, "the helper must release its fence before waiting for retirement")
	unlock()
	cancel()
	require.ErrorIs(t, receiveRetirementValue(t, done), context.Canceled)
	assert.Zero(t, s.link(s.child).DeliveredAt, "cancelled callers must leave delivery to finalization")
	rows, err := s.store.ListPending(s.ctx, s.child)
	require.NoError(t, err)
	require.NotEmpty(t, rows, "accepted follow-up input must stay durable")
	closeOnce(s.parentRelease)
	closeOnce(s.message.release)
	waitForScenarioSignal(t, s.finalized, "finalizer owns the undelivered result")
	assert.GreaterOrEqual(t, receiveRetirementValue(t, s.parentResult), 1)
	assert.Equal(t, 1, freshOutcomeCount(s.messages(s.root), "kept delivery outcome"))
}

func receiveRetirementValue[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("retirement scenario did not reach its next observation")
		var zero T
		return zero
	}
}
