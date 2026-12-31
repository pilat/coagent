package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/pipelinestore"
)

type runningCommand struct {
	runID    int64
	cancel   context.CancelFunc
	stopping <-chan struct{}
	done     chan struct{}
}

// Registration precedes the goroutine so Stop and recovery cannot miss committed work about to start.
func (s *Service) registerCommand(ctx context.Context, command pipelinestore.Command) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	live := &runningCommand{
		runID:    command.RunID,
		cancel:   cancel,
		stopping: ctx.Done(),
		done:     make(chan struct{}),
	}
	s.commands.Store(command.ExecutionID, live)

	return ctx, func() {
		cancel()
		close(live.done)
		s.commands.Delete(command.ExecutionID)
	}
}

func (s *Service) cancelCommands(executions []int64) {
	for _, id := range executions {
		value, _ := s.commands.Load(id)
		if live, ok := value.(*runningCommand); ok {
			live.cancel()
		}
	}
}

func (s *Service) waitCommands(ctx context.Context, runID int64) error {
	var ended []<-chan struct{}

	s.commands.Range(func(_, value any) bool {
		live, ok := value.(*runningCommand)
		if !ok || live.runID != runID {
			return true
		}

		select {
		case <-live.stopping:
			ended = append(ended, live.done)
		default:
		}

		return true
	})

	for _, done := range ended {
		select {
		case <-done:
		case <-ctx.Done():
			return fmt.Errorf("programs of run #%d are still being ended: %w", runID, ctx.Err())
		}
	}

	return nil
}
