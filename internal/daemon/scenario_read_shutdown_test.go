package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldReadEnvironment struct {
	environment.Service
	entered chan struct{}
	release chan struct{}
	starts  atomic.Int32
}

type cancelledReadStore struct {
	Store
	cancelled chan struct{}
}

func TestScenario_ShutdownDuringReadPreparationStartsNoAgent(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	fixture := seedOperatorReads(t, h, root)
	environments := &heldReadEnvironment{
		Service: h.mgr.environments,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(environments.release) })
	t.Cleanup(release)
	h.mgr.environments = environments
	h.mgr.agents.environments = environments
	control := toolCallController(t, h)
	cancelled := make(chan struct{})
	h.mgr.store = cancelledReadStore{
		Store:     h.mgr.store,
		cancelled: cancelled,
	}
	read := make(chan error, 1)
	go func() {
		_, err := control.OutputFile(t.Context(), root, fixture.outputID, 0, 100)
		read <- err
	}()
	waitForScenarioSignal(t, environments.entered, "read composes its tree")
	stopped := make(chan struct{})
	go func() {
		h.shutdown()
		close(stopped)
	}()
	waitForScenarioSignal(t, cancelled, "shutdown cancels the admitted read")
	release()
	err := receiveRetirementValue(t, read)
	require.ErrorIs(t, err, controllerapi.ErrUnavailable)
	waitForScenarioSignal(t, stopped, "shutdown joins the read")
	assert.Zero(t, environments.starts.Load())
}

// Sandbox holds tree preparation across shutdown to expose a late agent start.
func (e *heldReadEnvironment) Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error) {
	close(e.entered)
	<-e.release
	return e.Service.Sandbox(workDir, repoRoot)
}

// StartAgent counts launches even after shutdown has removed their tree entries.
func (e *heldReadEnvironment) StartAgent(transport connect.Transport, token string) *environment.Agent {
	e.starts.Add(1)
	return e.Service.StartAgent(transport, token)
}

// GetProjectWorkDir lets the test await read cancellation before releasing Sandbox.
func (s cancelledReadStore) GetProjectWorkDir(ctx context.Context, projectID int64) (string, error) {
	context.AfterFunc(ctx, func() { close(s.cancelled) })
	return s.Store.GetProjectWorkDir(ctx, projectID)
}
