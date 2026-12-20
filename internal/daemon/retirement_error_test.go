package daemon

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
)

type failingRetirementAgent struct{ agent.Server }

func TestRetireTreeToolResources_PreservesTheErrorText(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return failingRetirementAgent{Server: server}
	}
	root := h.createRoot(nil)
	h.agentClient(root)
	err := h.mgr.retireTreeToolResources(h.ctx, root)
	require.EqualError(t, err, fmt.Sprintf(
		"retire session %d tools: retire session tool resources: fixture retirement failure", root,
	))
}

func TestRetireTreeToolResources_WithoutAnAgentDoesNothing(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	require.NoError(t, h.mgr.retireTreeToolResources(h.ctx, root))
	require.Nil(t, h.treeAgent(root))
}

func (a failingRetirementAgent) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	request.Error = "fixture retirement failure"
	return a.Server.Answer(ctx, request)
}
