package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	agentv1 "github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

type heldSkillAnswer struct {
	agent.Server
	entered  chan struct{}
	release  chan struct{}
	answered chan error
}

func TestScenario_ACancelledSkillListIsNoFailure(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	held := &heldSkillAnswer{
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
		answered: make(chan error, 1),
	}
	t.Cleanup(func() { closeOnce(held.release) })
	h.decorateAgent = func(server agent.Server) agent.Server {
		held.Server = server
		return held
	}
	root := h.createRoot(nil)
	core, logs := observer.New(zap.WarnLevel)
	ctx, cancel := context.WithCancel(logger.ToContext(t.Context(), zap.New(core)))
	defer cancel()
	listed := make(chan error, 1)
	go func() {
		_, err := h.mgr.Skills(ctx, root)
		listed <- err
	}()
	waitForScenarioSignal(t, held.entered, "the agent has the skill list ready")
	cancel()
	require.ErrorIs(t, receiveRetirementValue(t, listed), controllerapi.ErrUnavailable)
	assert.Empty(t, logs.All())
	closeOnce(held.release)
	require.NoError(t, receiveRetirementValue(t, held.answered))
}

// Answer holds the ready list until its caller has given up.
func (a *heldSkillAnswer) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	if len(request.GetSkills()) == 0 {
		return a.Server.Answer(ctx, request)
	}

	close(a.entered)
	<-a.release
	err := a.Server.Answer(ctx, request)
	a.answered <- err

	return err
}
