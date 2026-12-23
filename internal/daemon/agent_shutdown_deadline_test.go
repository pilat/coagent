package daemon

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type shutdownDeadlineEnvironment struct {
	environment.Service
	programs chan *shutdownDeadlineAgent
}

type shutdownDeadlineAgent struct {
	environment.Agent
	done   chan struct{}
	killed chan struct{}
	once   sync.Once
}

func TestShutdown_DeadlineKillsRemainingAgents(t *testing.T) {
	for _, leaving := range []bool{false, true} {
		t.Run(map[bool]string{false: "live", true: "leaving"}[leaving], func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			e := &shutdownDeadlineEnvironment{
				Service:  h.mgr.agents.environments,
				programs: make(chan *shutdownDeadlineAgent, 1),
			}
			h.mgr.agents.environments = e
			root := h.ask("warm an agent", "done")
			entry := h.treeAgent(root)
			program := <-e.programs
			t.Cleanup(program.Kill)
			if leaving {
				h.mgr.agents.mu.Lock()
				h.mgr.agents.retire(root)
				h.mgr.agents.mu.Unlock()
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			h.mgr.Shutdown(ctx, time.Hour)
			select {
			case <-program.killed:
			default:
				t.Error("shutdown deadline left an agent alive")
			}
			program.Kill()
			requireBarrierSignal(t, entry.gone, "killed agent did not settle")
		})
	}
}

// StartAgent withholds cooperative completion to exercise the outer shutdown deadline.
func (e *shutdownDeadlineEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	program := &shutdownDeadlineAgent{
		Agent:  e.Service.StartAgent(tree, token),
		done:   make(chan struct{}),
		killed: make(chan struct{}),
	}
	e.programs <- program
	return program
}

// Done remains open until the supervisor enforces its deadline.
func (p *shutdownDeadlineAgent) Done() <-chan struct{} { return p.done }

// Err keeps cancellation errors out of the deadline assertion.
func (*shutdownDeadlineAgent) Err() error { return nil }

// Kill unblocks the owner once, as a forcibly ended process would.
func (p *shutdownDeadlineAgent) Kill() {
	p.once.Do(func() {
		p.Agent.Kill()
		close(p.killed)
		close(p.done)
	})
}
