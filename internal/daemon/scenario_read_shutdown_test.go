package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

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
	done    chan struct{}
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
		done:    make(chan struct{}),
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
	waitForScenarioSignal(t, stopped, "shutdown joins the read and its preparation")
	release()
	waitForScenarioSignal(t, environments.done, "preparation cannot launch after shutdown")
	err := receiveRetirementValue(t, read)
	require.ErrorIs(t, err, controllerapi.ErrUnavailable)
	assert.Zero(t, environments.starts.Load())
}

// Preparation must remain cancellable before it can delegate to a running agent.
func (e *heldReadEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &harnessAgent{cancel: cancel, started: make(chan struct{}), done: e.done}
	close(e.entered)
	go e.prepare(ctx, a, tree, token)
	return a
}

// Read cancellation precedes joining the agent's independently cancellable preparation.
func (s cancelledReadStore) GetProjectWorkDir(ctx context.Context, projectID int64) (string, error) {
	context.AfterFunc(ctx, func() { close(s.cancelled) })
	return s.Store.GetProjectWorkDir(ctx, projectID)
}

func (e *heldReadEnvironment) prepare(ctx context.Context, a *harnessAgent, tree sessionwire.Tree, token string) {
	defer close(a.done)
	defer a.cancel()
	select {
	case <-e.release:
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		a.err = err
		return
	}
	e.starts.Add(1)
	program := e.Service.StartAgent(tree, token)
	stop := context.AfterFunc(ctx, program.Kill)
	defer stop()
	select {
	case <-program.Started():
		close(a.started)
	case <-program.Done():
	}
	<-program.Done()
	a.err = program.Err()
}
