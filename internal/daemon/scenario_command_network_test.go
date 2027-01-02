package daemon

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_CommandNetworkLivesUntilItsProgramReturns(t *testing.T) {
	for _, ending := range []string{"own end", "failed start", "stop", "stop box"} {
		t.Run(ending, func(t *testing.T) {
			probe := newCommandJoinProbe(t)
			h := newHarness(
				t,
				harnessOptions{
					runCommand: func(ctx context.Context, command environment.Command, out, errOut io.Writer) (int, error) {
						if ending == "failed start" {
							return -1, assert.AnError
						}

						return probe.run(ctx, command, out, errOut)
					},
				},
			)
			t.Cleanup(func() { closeOnce(probe.release) })
			network := commandNetwork(t, h)
			if ending == "stop box" {
				boxes := stopBoxes(h)
				boxes.seen = func() {
					assert.Len(t, network.events, 1, "the box stopped before its command's network closed")
				}
			}
			id := h.startRun(commandOnlyDefinition(), nil)
			require.Equal(t, "open", network.next())
			require.Equal(t, "launch", network.next())
			assert.NotEmpty(t, network.token)
			assert.NotEmpty(t, network.keys)
			_, err := agentclient.New(h.agentTransport(), network.token).HasBackgroundWakeSource(h.ctx, 0)
			require.EqualError(t, err, "the agent's token is not valid")
			finishNetworkCommand(t, h, id, ending, probe, network)
			require.Equal(t, "end", network.next())
			assert.Empty(t, network.events)
		})
	}
}

func commandNetwork(t *testing.T, h *harness) *lifetimeNetwork {
	t.Helper()
	program := &lifetimeNetworkAgent{done: make(chan struct{})}
	t.Cleanup(program.Kill)
	network := &lifetimeNetwork{
		t:      t,
		events: make(chan string, 3),
		agent:  program,
	}
	h.mgr.agents.egress = network
	h.mgr.environments = &lifetimeNetworkEnvironment{
		Service: h.mgr.environments,
		network: network,
	}

	return network
}

func finishNetworkCommand(
	t *testing.T,
	h *harness,
	id int64,
	ending string,
	probe *commandJoinProbe,
	network *lifetimeNetwork,
) {
	t.Helper()
	if ending == "failed start" {
		h.waitRun(id, controllerapi.RunFailed)
		return
	}

	waitForScenarioSignal(t, probe.started, "command has its network")
	assert.Empty(t, network.events, "network stays open while the program works")
	stopped := make(chan error, 1)
	switch ending {
	case "stop":
		go func() { stopped <- h.mgr.StopRun(h.ctx, id, "") }()
	case "stop box":
		go func() { stopped <- h.mgr.StopBox(h.ctx, h.projectID, "") }()
	default:
		closeOnce(probe.finish)
	}

	waitForScenarioSignal(t, probe.ending, "command still joins its work")
	assert.Empty(t, network.events, "network stays open through program cleanup")
	closeOnce(probe.release)
	if ending != "own end" {
		require.NoError(t, receiveRetirementValue(t, stopped))
		return
	}

	h.waitRun(id, controllerapi.RunSucceeded)
}

func (e *lifetimeNetworkEnvironment) RunCommand(
	ctx context.Context,
	tree sessionwire.Tree,
	token string,
	command environment.Command,
	stdout, stderr io.Writer,
) (int, error) {
	e.launched(tree, token)
	defer e.network.agent.Kill()

	return e.Service.RunCommand(ctx, tree, token, command, stdout, stderr)
}
