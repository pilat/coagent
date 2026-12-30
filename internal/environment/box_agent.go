package environment

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	endTreeRetry    = time.Second
	endTreeAttempts = 10
)

var _ Agent = (*boxAgent)(nil)

type boxAgent struct {
	box     *box
	mark    string // Random, so ending this agent never reaches its successor.
	keys    map[string]string
	cancel  context.CancelFunc
	started chan struct{}
	done    chan struct{}
	err     error
}

// StartAgent reports launch failures through Done and Err, just like process exits.
func (s *svc) StartAgent(tree sessionwire.Tree, token string) Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &boxAgent{
		mark:    rand.Text(),
		keys:    tree.VirtualKeys,
		cancel:  cancel,
		started: make(chan struct{}),
		done:    make(chan struct{}),
	}

	a.box, a.err = s.projectBox(BoxRef{ProjectID: tree.ProjectID, WorkDir: tree.WorkDir, Image: tree.Image})
	if a.err != nil {
		cancel()
		close(a.done)

		return a
	}

	go a.run(ctx, token)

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

func (a *boxAgent) run(ctx context.Context, token string) {
	defer func() {
		if value := recover(); value != nil {
			a.err = fmt.Errorf("run agent: panic: %v", value)
		}

		a.cancel()
		close(a.done)
	}()

	release, err := a.box.enter(ctx)
	if err != nil {
		a.err = err
		return
	}
	defer a.leave(ctx)

	a.err = a.attach(ctx, token, release)
}

// leave returns only when nothing of the tree runs any more, because the caller reports the agent gone.
func (a *boxAgent) leave(ctx context.Context) {
	for attempt := 1; ; attempt++ {
		err := a.box.leave(ctx, a.mark, attempt > endTreeAttempts)
		if err == nil {
			return
		}

		logger.Ctx(ctx).Named("environment.agent").Warn("end_tree", zap.String("box", a.box.name), zap.Error(err))
		time.Sleep(endTreeRetry)
	}
}
