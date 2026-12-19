package environment

import (
	"context"

	"connectrpc.com/connect/v2"
)

// AgentProgram runs a tree's agent over its authenticated transport.
type AgentProgram func(ctx context.Context, transport connect.Transport, token string)

// Agent closes Done only after the program has released its resources.
type Agent struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// StartAgent starts an independently cancellable program for one tree.
func (s *svc) StartAgent(transport connect.Transport, token string) *Agent {
	ctx, cancel := context.WithCancel(context.Background())
	a := &Agent{
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go func() {
		defer close(a.done)

		s.program(ctx, transport, token)
	}()

	return a
}

// Stop requests cancellation without joining the program.
func (a *Agent) Stop() { a.cancel() }

// Done closes when the program has returned.
func (a *Agent) Done() <-chan struct{} { return a.done }
