package daemon

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_WorkGoesOnWhileAStopWaits(t *testing.T) {
	t.Run("subagent stop", func(t *testing.T) {
		s := newHeldEndingScenario(t, true)
		stopped := s.stopChild()
		require.Equal(t, sessionwire.SessionStatusStopping, s.session(s.target).Status)
		s.reply(s.root, "work while child stops", "done")
		require.NoError(t, s.mgr.sendToSession(s.ctx, s.root, "/status"))
		assert.Positive(
			t,
			s.countOutbox(s.root, func(text string) bool { return strings.HasPrefix(text, "## Session progress") }),
		)
		require.NoError(t, s.mgr.SetModel(s.ctx, s.root, "next-model", ""))
		assert.Equal(t, "next-model", s.session(s.root).Model)
		sibling, err := s.mgr.Spawn(s.ctx, sessionwire.SubagentSpawn{
			ParentID:  s.root,
			AgentType: "general",
			Prompt:    "sibling commits while stop waits",
			Blocking:  false,
		})
		require.NoError(t, err)
		s.waitAnswer(sibling.ChildID, "done")
		assert.True(t, hasUserContaining(s.messages(sibling.ChildID), "sibling commits"))
		other := s.ask("another tree works", "done")
		assert.NotEqual(t, s.root, other)
		assert.True(t, s.mgr.HasActiveLoop(s.target))
		closeOnce(s.hold.release)
		require.NoError(t, <-stopped)
		assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.target).Status)
	})
	t.Run("root stop", func(t *testing.T) {
		s := newHeldEndingScenario(t, false)
		stopped := s.stopRoot()
		require.ErrorContains(
			t,
			s.mgr.sendToSession(s.ctx, s.root, "input during stop"),
			"session is not accepting input",
		)
		require.ErrorContains(t, s.mgr.sendToSession(s.ctx, s.root, "/kill"), "session is not accepting input")
		require.NoError(t, s.mgr.SetModel(s.ctx, s.root, "next-model", ""))
		assert.Equal(t, "next-model", s.session(s.root).Model)
		s.ask("another root while stop waits", "done")
		assert.True(t, s.mgr.HasActiveLoop(s.root))
		closeOnce(s.hold.release)
		require.NoError(t, <-stopped)
		assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.root).Status)
	})
}

func TestScenario_ARootStopWaitsForAStopOfItsSubagent(t *testing.T) {
	s := newHeldEndingScenario(t, true)
	childStopped := s.stopChild()
	input := lifecycleInput(s.ctx, t, s.mgr, s.root, "/stop")
	rootStopped := make(chan error, 1)
	go func() { rootStopped <- s.mgr.stop(s.ctx, input) }()
	assert.Equal(t, sessionwire.SessionStatusStopping, s.session(s.target).Status)
	closeOnce(s.hold.release)
	require.NoError(t, <-childStopped)
	require.NoError(t, <-rootStopped)
	assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.root).Status)
	assert.Equal(t, sessionwire.SessionStatusStopped, s.session(s.target).Status)
	assert.False(t, s.mgr.HasActiveLoop(s.target))
	assert.Equal(t, 1, s.countOutbox(s.root, func(text string) bool {
		return text == sessionstore.StopTerminalContent+"\nCancelled background processes: 0"
	}))
	require.NoError(t, llmtest.ValidateToolPairing(s.messages(s.target)))
}
