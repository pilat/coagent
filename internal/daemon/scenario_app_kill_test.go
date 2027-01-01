package daemon

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type appKillCaller struct {
	*scriptedLLM
	kill      func(context.Context) error
	cancelled chan struct{}
}

func TestAppKillFromATurnOutlivesTheCaller(t *testing.T) {
	targetEntered, targetRelease := make(chan struct{}), make(chan struct{})
	callerEntered, callerRelease := make(chan struct{}), make(chan struct{})
	h := newAppHarness(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "hold target") {
			closeOnce(targetEntered)
			<-targetRelease
		} else {
			closeOnce(callerEntered)
			<-callerRelease
		}
		return callReply("prepare-turn", "ls", `{"path":"."}`)
	})
	t.Cleanup(func() {
		closeOnce(targetRelease)
		closeOnce(callerRelease)
	})
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	killDone := make(chan error, 1)
	client := &appKillCaller{
		scriptedLLM: &scriptedLLM{},
		cancelled:   make(chan struct{}),
		kill: func(ctx context.Context) error {
			resolved, err := h.mgr.KillForApp(ctx, "bot", target)
			if err == nil && resolved != target {
				err = fmt.Errorf("kill resolved to session %d, want %d", resolved, target)
			}
			killDone <- err
			return err
		},
	}
	h.startInboxWake()
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "hold target", "", nil)
	require.NoError(t, err)
	waitForScenarioSignal(t, targetEntered, "target bootstraps its turn")
	hold := h.holdRunner(target)
	closeOnce(targetRelease)
	waitForScenarioSignal(t, hold.entered, "target's live turn")

	caller, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	_, err = h.mgr.SendForApp(h.ctx, "bot", caller, "kill target", "", nil)
	require.NoError(t, err)
	waitForScenarioSignal(t, callerEntered, "caller bootstraps its turn")
	record := h.session(caller)
	ready := h.mgr.agents.server.SwitchModel(caller, agentserver.ModelChoice{
		Model: record.Model, Effort: config.StoredEffort(record.ReasoningLevel), Client: client,
	})
	require.NotNil(t, ready)
	require.NoError(t, receiveRetirementValue(t, ready))
	closeOnce(callerRelease)
	waitForScenarioSignal(t, hold.cancelled, "app kill cancelled the target runner")
	require.Equal(t, sessionwire.SessionStatusTerminating, h.session(target).Status)

	callerStopped := make(chan struct{})
	var stopErr error
	go func() {
		defer close(callerStopped)
		stopErr = h.mgr.sendToSession(h.ctx, caller, "/stop")
	}()
	waitForScenarioSignal(t, client.cancelled, "operator stop cancelled the caller's turn context")
	assert.Equal(t, sessionwire.SessionStatusStopping, h.session(caller).Status)
	assert.Nil(t, h.session(target).KilledAt)
	closeOnce(hold.release)
	waitForScenarioSignal(t, callerStopped, "caller stop returns")
	require.NoError(t, stopErr)
	require.NoError(t, receiveRetirementValue(t, killDone))
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(caller).Status)
	assert.Equal(t, sessionwire.SessionStatusKilled, h.session(target).Status)
	assert.NotNil(t, h.session(target).KilledAt)
	assert.False(t, h.mgr.HasActiveLoop(target))
	assert.Equal(t, 1, h.countOutbox(target, func(text string) bool {
		return text == "Session killed. Cancelled background processes: 0"
	}))
	assertAppTurnOver(t, h, target, target, true)

	before := endRowCounts(t, h, target)
	killed := h.session(target)
	resolved, err := h.mgr.KillForApp(h.ctx, "bot", target)
	require.NoError(t, err)
	assert.Equal(t, target, resolved)
	assert.Equal(t, killed, h.session(target))
	assert.Equal(t, before, endRowCounts(t, h, target))
}

func (c *appKillCaller) Chat(
	ctx context.Context,
	_ string,
	_ []llmwire.Message,
	_ []llmwire.ToolSchema,
	_ ...llmwire.ChatOption,
) (*llmwire.Response, error) {
	stop := context.AfterFunc(ctx, func() { close(c.cancelled) })
	defer stop()
	if err := c.kill(ctx); err != nil {
		return nil, err
	}
	return textReply("target killed"), nil
}
