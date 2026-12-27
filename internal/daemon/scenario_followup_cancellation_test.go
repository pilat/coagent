package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AStopCancelsOnlyTheFollowUpThatWasWaitingForRetirement(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "completed child"
		if failed {
			name = "failed child"
		}
		t.Run(name, func(t *testing.T) {
			s := newFollowUpCancellationScenario(t, failed, false)
			var wake <-chan error
			if !failed {
				wake = s.wakeChild()
			}
			stopped := make(chan error, 1)
			go func() { stopped <- s.mgr.sendToSession(s.ctx, s.root, "/stop") }()
			require.Error(t, receiveRetirementValue(t, s.returned))
			pending, err := s.store.ListPending(s.ctx, s.child)
			require.NoError(t, err)
			assert.Empty(t, pending, "the cancelled tool call must cancel its own pending input before joining")
			closeOnce(s.release)
			require.NoError(t, receiveRetirementValue(t, stopped))
			if wake != nil {
				require.NoError(t, receiveRetirementValue(t, wake))
			}
			waitForScenarioSignal(t, s.finalized, "first outcome finalizes after retirement")
			assert.False(t, s.mgr.HasActiveLoop(s.child))
			assert.Equal(t, int64(1), s.link(s.child).ActivationSeq)
			second := s.restart(s.respond)
			second.resume()
			recoverable, err := second.store.ListSessionsWithRecoverableInput(second.ctx)
			require.NoError(t, err)
			assert.NotContains(t, recoverable, s.child, "restart must not recover a cancelled follow-up")
			assert.False(t, second.mgr.HasActiveLoop(s.child))
			assert.Equal(t, int64(1), second.link(s.child).ActivationSeq)
			second.reply(s.root, "CALLER_NEXT_INPUT", "caller continues after stop")
			assert.Equal(t, 1, childCompletionCount(second.messages(s.root), s.child))
			second.followUp(s.root, s.child, "EXPLICIT_CHILD_FOLLOW_UP")
			second.waitAnswer(s.child, "explicit child follow-up answered")
			second.waitDelivered(s.child)
			assert.False(t, hasUserContaining(second.messages(s.child), "CANCELLED_CHILD_FOLLOW_UP"))
			assert.Equal(t, int64(2), second.link(s.child).ActivationSeq)
		})
	}
}

func TestScenario_AStoppedMiddleCallerLeavesNoEmptyChildRound(t *testing.T) {
	s := newFollowUpCancellationScenario(t, false, true)
	wake := s.wakeChild()
	s.reply(s.root, "ROOT_PROGRESS", "caller continues after stop")
	stopped := make(chan error, 1)
	go func() {
		_, err := s.mgr.StopChild(s.ctx, s.root, s.caller)
		stopped <- err
	}()
	require.Error(t, receiveRetirementValue(t, s.returned))
	pending, err := s.store.ListPending(s.ctx, s.child)
	require.NoError(t, err)
	assert.Empty(t, pending)
	closeOnce(s.release)
	require.NoError(t, receiveRetirementValue(t, stopped))
	require.NoError(t, receiveRetirementValue(t, wake))
	waitForScenarioSignal(t, s.finalized, "child outcome delivery remains exactly once")
	assert.False(t, s.mgr.HasActiveLoop(s.child))
	assert.Equal(t, int64(1), s.link(s.child).ActivationSeq, "the cancelled wake must not open an empty round")
	assert.Equal(t, sessionwire.SessionStatusCompleted, s.session(s.root).Status)
	s.followUp(s.root, s.caller, "CALLER_NEXT_INPUT")
	s.waitAnswer(s.caller, "caller continues after stop")
	assert.Equal(t, 1, childCompletionCount(s.messages(s.caller), s.child))
}
