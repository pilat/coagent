package environment

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"

	"github.com/pilat/coagent/internal/sessionwire"
)

var _ Agent = (*boxAgent)(nil)

type boxAgent struct {
	boxEntry

	done chan struct{}
	err  error
}

// StartAgent reports launch failures through Done and Err, just like process exits.
func (s *svc) StartAgent(tree sessionwire.Tree, token string) Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &boxAgent{
		kind:    "agent",
		mode:    AgentMode,
		mark:    rand.Text(),
		keys:    tree.VirtualKeys,
		input:   token,
		stdout:  io.Discard,
		stderr:  newAgentOutput(tree.ProjectID, token),
		started: make(chan struct{}),
		cancel:  cancel,
		done:    make(chan struct{}),
	}

	a.box, a.err = s.projectBox(BoxRef{ProjectID: tree.ProjectID, WorkDir: tree.WorkDir, Image: tree.Image})
	if a.err != nil {
		cancel()
		close(a.done)

		return a
	}

	go a.run(ctx)

	return a
}

// Started stays open while an image is pulled or the container starts.
func (a *boxAgent) Started() <-chan struct{} { return a.started }

// Done closes after the tree's processes have ended and an empty box has stopped.
func (a *boxAgent) Done() <-chan struct{} { return a.done }

// Err is available after Done closes.
func (a *boxAgent) Err() error {
	select {
	case <-a.done:
		return a.err
	default:
		return nil
	}
}

// Kill ends the preparation or the docker client; run then ends the tree in the box.
func (a *boxAgent) Kill() { a.cancel() }

// Stale reports that the host replaced a folder this agent's box still has mounted.
func (a *boxAgent) Stale() bool { return a.box != nil && a.box.stale() }

func (a *boxAgent) run(ctx context.Context) {
	defer func() {
		if value := recover(); value != nil {
			a.err = fmt.Errorf("run agent: panic: %v", value)
		}

		a.cancel()
		close(a.done)
	}()

	a.err = a.visit(ctx)
}
