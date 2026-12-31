package environment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
)

const (
	endTreeRetry    = time.Second
	endTreeAttempts = 10
)

// boxEntry is one process tree in a box, from docker exec until nothing with its mark runs.
type boxEntry struct {
	box     *box
	kind    string // What errors call the tree.
	mode    string
	mark    string // Random, so ending this tree never reaches its successor.
	keys    map[string]string
	input   string
	stdout  io.Writer // Gets what follows the ready byte.
	stderr  errorOutput
	started chan struct{}
	cancel  context.CancelFunc
}

// errorOutput receives standard error; finish gives its last line, masked, once the process has ended.
type errorOutput interface {
	io.Writer
	finish() string
}

// readySignal scans stdout to gate input on bootstrap entry, and passes on what follows.
type readySignal struct {
	ready chan struct{}
	next  io.Writer
}

// Write signals readiness once the bootstrap marker appears.
func (r *readySignal) Write(data []byte) (int, error) {
	rest := data

	if r.ready != nil {
		_, after, found := bytes.Cut(data, []byte(AgentReady))
		if !found {
			return len(data), nil
		}

		close(r.ready)
		r.ready = nil
		rest = after
	}

	if _, err := r.next.Write(rest); err != nil {
		return 0, fmt.Errorf("pass output on: %w", err)
	}

	return len(data), nil
}

// visit returns only when nothing of the tree runs any more.
func (e *boxEntry) visit(ctx context.Context) error {
	release, err := e.box.enter(ctx)
	if err != nil {
		return err
	}
	defer e.leave(ctx)

	// The old folder may be another project's by now. Agents are replaced once their neighbours are idle.
	if e.mode == CommandMode && e.box.stale() {
		release()

		return errors.New("the project's folder was replaced, and its box shows the old one while sessions use it")
	}

	done, err := e.launch(ctx, release)
	if err == nil {
		err = <-done
	}

	last := e.stderr.finish()

	if err != nil {
		return fmt.Errorf("%s process: %w: %s", e.kind, err, last)
	}

	return nil
}

func (e *boxEntry) leave(ctx context.Context) {
	for attempt := 1; ; attempt++ {
		err := e.box.leave(ctx, e.mark, attempt > endTreeAttempts)
		if err == nil {
			return
		}

		logger.Ctx(ctx).Named("environment.entry").Warn("end_tree", zap.String("box", e.box.name), zap.Error(err))
		time.Sleep(endTreeRetry)
	}
}

func (e *boxEntry) launch(ctx context.Context, release func()) (<-chan error, error) {
	defer release()

	cmd := e.box.docker.command(ctx, e.box.entryCommand(e.mode, e.mark, relayAddress(), e.keys)...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("prepare %s input: %w", e.kind, err)
	}
	defer stdin.Close()

	ready := make(chan struct{})
	cmd.Stdout = &readySignal{ready: ready, next: e.stdout}
	cmd.Stderr = e.stderr
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s process: %w", e.kind, err)
	}

	done := make(chan error, 1)

	go func() {
		defer func() {
			if value := recover(); value != nil {
				done <- fmt.Errorf("wait for %s process: panic: %v", e.kind, value)
			}
		}()

		done <- cmd.Wait()
	}()

	if err := e.admit(ctx, stdin, ready, done); err != nil {
		return nil, err
	}

	close(e.started)

	return done, nil
}

func (e *boxEntry) admit(
	ctx context.Context,
	stdin io.Writer,
	ready <-chan struct{},
	done <-chan error,
) error {
	timer := time.NewTimer(e.box.entryTimeout)
	defer timer.Stop()

	select {
	case <-ready:
	case err := <-done:
		return errors.Join(fmt.Errorf("%s ended before readiness", e.kind), err)
	case <-timer.C:
		e.cancel()

		return errors.Join(fmt.Errorf("wait for %s readiness: %w", e.kind, context.DeadlineExceeded), <-done)
	}

	// An exec queued before an external restart can enter another container generation.
	current, err := e.box.unchanged(ctx)
	if err != nil || !current {
		if err == nil {
			err = fmt.Errorf("the project's box changed before its %s was admitted; try again", e.kind)
		}

		e.cancel()

		return errors.Join(err, <-done)
	}

	// A frozen process does not read, and the project's other trees wait for this turn.
	limit := time.AfterFunc(e.box.entryTimeout, e.cancel)
	defer limit.Stop()

	if _, err := io.WriteString(stdin, e.input); err != nil {
		e.cancel()

		kind := "input"
		if e.mode == AgentMode {
			kind = "token"
		}

		return errors.Join(fmt.Errorf("send %s %s: %w", e.kind, kind, err), <-done)
	}

	return nil
}
