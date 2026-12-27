package environment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"
)

// readySignal scans stdout to gate token delivery on bootstrap entry.
type readySignal struct {
	ready chan struct{}
}

// Write consumes stdout and signals readiness once the bootstrap marker appears.
func (r *readySignal) Write(data []byte) (int, error) {
	if r.ready != nil && bytes.Contains(data, []byte(AgentReady)) {
		close(r.ready)
		r.ready = nil
	}

	return len(data), nil
}

func (a *boxAgent) attach(ctx context.Context, token string, release func()) error {
	output := newAgentOutput(a.box.projectID, token)

	done, err := a.launch(ctx, token, release, output)
	if err == nil {
		err = <-done
	}

	output.finish()

	if err != nil {
		return fmt.Errorf("agent process: %w: %s", err, output.last)
	}

	return nil
}

func (a *boxAgent) launch(
	ctx context.Context,
	token string,
	release func(),
	output *agentOutput,
) (<-chan error, error) {
	defer release()

	cmd, err := a.box.docker.runner.Command(ctx, dockerRequest(a.box.agentCommand(a.mark)...))
	if err != nil {
		return nil, fmt.Errorf("prepare agent process: %w", err)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("prepare agent input: %w", err)
	}
	defer stdin.Close()

	ready := make(chan struct{})
	cmd.Stdout = &readySignal{ready: ready}
	cmd.Stderr = output
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start agent process: %w", err)
	}

	done := make(chan error, 1)

	go func() {
		defer func() {
			if value := recover(); value != nil {
				done <- fmt.Errorf("wait for agent process: panic: %v", value)
			}
		}()

		done <- cmd.Wait()
	}()

	if err := a.admit(ctx, token, stdin, ready, done); err != nil {
		return nil, err
	}

	close(a.started)

	return done, nil
}

func (a *boxAgent) admit(
	ctx context.Context,
	token string,
	stdin io.Writer,
	ready <-chan struct{},
	done <-chan error,
) error {
	timer := time.NewTimer(a.box.entryTimeout)
	defer timer.Stop()

	select {
	case <-ready:
	case err := <-done:
		return errors.Join(errors.New("agent ended before readiness"), err)
	case <-timer.C:
		a.cancel()

		return errors.Join(fmt.Errorf("wait for agent readiness: %w", context.DeadlineExceeded), <-done)
	}

	// An exec queued before an external restart can enter another container generation.
	current, err := a.box.unchanged(ctx)
	if err != nil || !current {
		if err == nil {
			err = errors.New("the project's box changed before its agent was admitted; try again")
		}

		a.cancel()

		return errors.Join(err, <-done)
	}

	if _, err := io.WriteString(stdin, token); err != nil {
		a.cancel()

		return errors.Join(fmt.Errorf("send agent token: %w", err), <-done)
	}

	return nil
}
