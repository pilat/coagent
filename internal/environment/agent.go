package environment

import (
	"context"

	"connectrpc.com/connect/v2"
)

var _ Agent = (*runningAgent)(nil)

// AgentProgram runs a tree's agent over its authenticated transport.
type AgentProgram func(ctx context.Context, transport connect.Transport, token string)

// Agent reports its end only after the program has released its resources.
type Agent interface {
	Done() <-chan struct{}
	Err() error
	Kill()
}

type runningAgent struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// StartAgent starts an independently cancellable program for one tree.
func (s *svc) StartAgent(transport connect.Transport, token string) Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &runningAgent{
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go func() {
		defer close(a.done)

		s.program(ctx, transport, token)
	}()

	return a
}

// Kill requests cancellation without joining the in-process program.
func (a *runningAgent) Kill() { a.cancel() }

// Done closes when the program has returned.
func (a *runningAgent) Done() <-chan struct{} { return a.done }

// Err is nil because the in-process program has no error result.
func (*runningAgent) Err() error { return nil }
