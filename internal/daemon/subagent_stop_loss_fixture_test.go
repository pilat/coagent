package daemon

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
)

type subagentStopLossFixture struct {
	h            *harness
	childEntered chan struct{}
	childRelease chan struct{}
	stopped      chan struct{}
	disconnect   chan context.CancelFunc
	requests     chan uint64
	stopStarted  chan time.Time
	killEntered  chan time.Time
	releaseKill  chan struct{}
	calls        atomic.Int32
}

func newSubagentStopLossFixture(t *testing.T, cause string) *subagentStopLossFixture {
	t.Helper()
	f := &subagentStopLossFixture{
		childEntered: make(chan struct{}),
		childRelease: make(chan struct{}),
		stopped:      make(chan struct{}),
		disconnect:   make(chan context.CancelFunc, 1),
		requests:     make(chan uint64, 1),
		stopStarted:  make(chan time.Time, 1),
		killEntered:  make(chan time.Time, 1),
		releaseKill:  make(chan struct{}),
	}
	f.h = newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		return stoppedChildLossReply(messages, f.childEntered, f.childRelease)
	}})
	t.Cleanup(func() {
		closeOnce(f.childRelease)
		closeOnce(f.releaseKill)
	})
	f.configure(cause)
	return f
}

func (f *subagentStopLossFixture) configure(cause string) {
	if cause == "overdue stop" {
		f.h.mgr.agents.environments = &stopDeadlineEnvironment{
			Service: f.h.mgr.agents.environments,
			release: f.releaseKill,
			entered: f.killEntered,
		}
	}
	var first atomic.Bool
	f.h.decorateAgent = func(server agent.Server) agent.Server {
		return &heldSubagentStop{
			Server:     server,
			first:      first.CompareAndSwap(false, true),
			stopped:    f.stopped,
			disconnect: f.disconnect,
			calls:      &f.calls,
			requests:   f.requests,
			started:    f.stopStarted,
		}
	}
}
