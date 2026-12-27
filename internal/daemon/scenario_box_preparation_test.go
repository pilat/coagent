package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type preparingEnvironment struct {
	environment.Service
	program *preparingAgent
	entered chan struct{}
	starts  atomic.Int32
}

type preparingAgent struct {
	started chan struct{}
	done    chan struct{}
	once    sync.Once
}

func (e *preparingEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	if e.starts.Add(1) == 1 {
		close(e.entered)
		return e.program
	}
	return e.Service.StartAgent(tree, token)
}

func (a *preparingAgent) Started() <-chan struct{} { return a.started }
func (a *preparingAgent) Done() <-chan struct{}    { return a.done }
func (*preparingAgent) Err() error                 { return context.Canceled }
func (*preparingAgent) Stale() bool                { return false }
func (a *preparingAgent) Kill()                    { a.once.Do(func() { close(a.done) }) }

func TestScenario_AStopDuringBoxPreparationEndsIt(t *testing.T) {
	for _, test := range []struct{ reason, command string }{
		{reason: "run", command: "/stop"},
		{reason: "operator's read", command: "/stop"},
		{reason: "operator's read", command: "/kill"},
		{reason: "operator's read", command: "/clear"},
		{reason: "process recovery", command: "/stop"},
	} {
		t.Run(test.reason+test.command, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			program := &preparingAgent{started: make(chan struct{}), done: make(chan struct{})}
			e := &preparingEnvironment{Service: h.mgr.environments, program: program, entered: make(chan struct{})}
			h.mgr.environments = e
			h.mgr.agents.environments = e
			t.Cleanup(program.Kill)
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			switch test.reason {
			case "run":
				h.say(root, "start a run while its box is preparing")
			case "operator's read":
				go func() {
					_, _ = h.mgr.sessionEnvironment(ctx, mustSession(ctx, t, h, root))
				}()
			case "process recovery":
				plantRecoveryProcess(t, h, root, "preparing recovery", false)
				h.mgr.startProcessRecovery(root)
			}
			waitForScenarioSignal(t, e.entered, "box preparation")
			ended := make(chan error, 1)
			go func() { ended <- h.mgr.sendToSession(ctx, root, test.command) }()
			select {
			case err := <-ended:
				require.NoError(t, err)
			case <-time.After(time.Second):
				t.Fatal("tree ending waited for the box preparation instead of cancelling it")
			}
			select {
			case <-program.Done():
			case <-time.After(time.Second):
				t.Fatal("tree ending did not end its box preparation")
			}
			require.Empty(t, lossErrorRows(h, root))
			if test.command == "/stop" {
				assert.Equal(t, 1, h.countOutbox(root, func(text string) bool {
					return text == "⏸️ Session stopped\nCancelled background processes: 0" ||
						text == "⏸️ Session stopped\nCancelled background processes: 1"
				}))
				h.reply(root, "a later message starts another agent", "done")
				assert.EqualValues(t, 2, e.starts.Load())
			}
		})
	}
}

func mustSession(ctx context.Context, t *testing.T, h *harness, id int64) *sessionwire.SessionRecord {
	t.Helper()
	record, err := h.store.GetSession(ctx, id)
	require.NoError(t, err)
	return record
}
