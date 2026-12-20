package daemon

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

type countedAppReadEnvironment struct {
	environment.Service
	cause  error
	starts atomic.Int32
}

type countedAppInspections struct {
	agent.Server
	count *atomic.Int32
}

func TestScenario_AnAppsFileIsCheckedAfterItsTarget(t *testing.T) {
	for _, kind := range []string{"killed", "parked"} {
		for _, broken := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/broken=%t", kind, broken), func(t *testing.T) {
				h := operatorReadHarness(t, harnessOptions{})
				root := h.createRoot(nil)
				file, err := sessionfile.SaveInput(h.projectID, root, "input.txt", []byte("input"))
				require.NoError(t, err)
				want := fmt.Sprintf("session #%d is killed", root)
				if kind == "killed" {
					h.say(root, "/kill")
				} else {
					fireOrchestratorBudget(t, h, root)
					want = fmt.Sprintf(
						"session #%d is parked at its budget checkpoint; only the human can resume it",
						root,
					)
				}
				environments := &countedAppReadEnvironment{Service: h.mgr.environments}
				if broken {
					environments.cause = errors.New("agent cannot start")
				}
				h.mgr.environments = environments
				h.mgr.agents.environments = environments
				_, err = h.mgr.SendForApp(t.Context(), "bot", root, "review", "", []string{file.Path})
				require.EqualError(t, err, want)
				assert.Zero(t, environments.starts.Load())
				assert.Nil(t, h.treeAgent(root))
				_, err = h.mgr.SendForApp(t.Context(), "bot", root, "review", "", []string{"/outside.txt"})
				require.EqualError(t, err, errNotUploaded.Error())
				assert.Zero(t, environments.starts.Load())
			})
		}
	}
}

func TestAppSend_InspectsUploadedFilesOnce(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	file, err := sessionfile.SaveInput(h.projectID, root, "input.txt", []byte("input"))
	require.NoError(t, err)
	var inspections atomic.Int32
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &countedAppInspections{
			Server: server,
			count:  &inspections,
		}
	}
	_, err = h.mgr.SendForApp(t.Context(), "bot", root, "review", "", []string{file.Path})
	require.NoError(t, err)
	assert.EqualValues(t, 1, inspections.Load())
}

// Sandbox makes the refusal order observable when preparing an agent would fail.
func (e *countedAppReadEnvironment) Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error) {
	if e.cause != nil {
		return sessionwire.Sandbox{}, e.cause
	}
	return e.Service.Sandbox(workDir, repoRoot)
}

// StartAgent counts launches even when a refusal leaves no model run.
func (e *countedAppReadEnvironment) StartAgent(transport connect.Transport, token string) *environment.Agent {
	e.starts.Add(1)
	return e.Service.StartAgent(transport, token)
}

// Follow observes real inspection requests without replacing their answers.
func (a *countedAppInspections) Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetInspectFiles() != nil {
			a.count.Add(1)
		}
		consume(message)
	})
}
