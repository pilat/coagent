package boxssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/pilat/coagent/internal/logger"
)

// failedStatus is what ssh itself ends with when it could not carry out a command.
const failedStatus = 255

// ssh does not tell its own failure from a command that ended with the same status.
const loginHint = `
coagent: ssh on coagent's machine ended with status 255. If it could not log in, this has to work there first:
  ssh -l %s -p %s -o BatchMode=yes -o StrictHostKeyChecking=yes %s true
The operator accepts the host's key by connecting once by hand, and provides a key without a passphrase or an agent
that IdentityAgent in ~/.ssh/config names.
`

func (s *Server) serveSession(ctx context.Context, cancel context.CancelFunc, name string, offered ssh.NewChannel) {
	log := logger.Ctx(ctx).Named("boxssh.session").With(zap.String("name", name))
	defer logSessionPanic(ctx)

	process, stop := context.WithCancel(ctx)
	defer stop()

	channel, wanted, readErr := acceptCall(ctx, stop, offered, log)
	if channel == nil {
		cancel() // After a failed Accept the mux can still send requests to this channel.

		return
	}

	if readErr != nil {
		log.Debug("no_call", zap.Error(readErr))
		runUntilDone(ctx, func() { _ = channel.Close() })
	} else {
		status := carryOut(process, name, s.accounts[name], wanted, channel)
		payload := ssh.Marshal(struct{ Status uint32 }{status})

		runUntilDone(ctx, func() {
			defer channel.Close()

			if _, err := channel.SendRequest("exit-status", false, payload); err != nil {
				log.Debug("send_status", zap.Error(err))
			}
		})
	}
	// Until the box closes its side too, the channel can still buffer requests.
	<-process.Done()
}

func acceptCall(
	ctx context.Context,
	stop context.CancelFunc,
	offered ssh.NewChannel,
	log *zap.Logger,
) (ssh.Channel, call, error) {
	var channel ssh.Channel
	var wanted call
	var readErr error

	ready := runUntilDone(ctx, func() {
		accepted, requests, err := offered.Accept()
		if err != nil {
			log.Debug("accept_failed", zap.Error(err))

			return
		}

		defer func() { go drainSessionRequests(requests, stop) }()

		channel = accepted
		wanted, readErr = readCall(requests)
	})
	if !ready {
		return nil, call{}, ctx.Err()
	}

	return channel, wanted, readErr
}

// runUntilDone keeps abandoned calls from holding slots or delaying shutdown.
// The SSH library can block forever on a connection a box breaks on purpose.
func runUntilDone(ctx context.Context, work func()) bool {
	done := make(chan bool, 1)
	go func() {
		defer close(done)
		defer logSessionPanic(ctx)

		work()

		done <- true
	}()

	select {
	case returned := <-done:
		return returned
	case <-ctx.Done():
		return false
	}
}

func logSessionPanic(ctx context.Context) {
	if value := recover(); value != nil {
		logger.Ctx(ctx).Named("boxssh.session").Error("session_panic", zap.Any("panic", value), zap.Stack("stack"))
	}
}

// The requests end with the channel, and the process must not outlive it.
func drainSessionRequests(requests <-chan *ssh.Request, cancel context.CancelFunc) {
	defer cancel()

	ssh.DiscardRequests(requests)
}

// carryOut runs the machine's own ssh until it has ended and its output has been passed on.
func carryOut(ctx context.Context, name string, target account, wanted call, channel ssh.Channel) uint32 {
	errorOutput := channel.Stderr()
	cmd := hostSSH(ctx, wanted.arguments(name, target)...)
	cmd.Env = append(cmd.Environ(), "TERM="+wanted.terminal)

	stdin, inErr := cmd.StdinPipe()
	stdout, outErr := cmd.StdoutPipe()
	stderr, errErr := cmd.StderrPipe()

	err := errors.Join(inErr, outErr, errErr)
	if err == nil {
		err = cmd.Start()
	}

	if err != nil {
		message := "coagent: cannot start ssh on coagent's machine:"

		runUntilDone(ctx, func() { _, _ = fmt.Fprintln(errorOutput, message, err) })

		return failedStatus
	}

	// The client ends input only after receiving the status.
	go func() {
		defer logSessionPanic(ctx)
		defer stdin.Close()

		_, _ = io.Copy(stdin, channel)
	}()

	runUntilDone(ctx, func() {
		var copies sync.WaitGroup

		copies.Go(func() {
			defer logSessionPanic(ctx)

			_, _ = io.Copy(channel, stdout)
		})
		defer copies.Wait()

		_, _ = io.Copy(errorOutput, stderr)
	})

	_ = cmd.Wait() // The status below says it.

	status := cmd.ProcessState.ExitCode()
	if status < 0 || status == failedStatus {
		runUntilDone(ctx, func() { _, _ = fmt.Fprintf(errorOutput, loginHint, target.user, target.port, name) })

		return failedStatus
	}

	return uint32(status)
}

// readCall answers the requests before the one that starts the session, and that one.
func readCall(requests <-chan *ssh.Request) (call, error) {
	var wanted call

	for request := range requests {
		accepted, starts := wanted.take(request)
		if err := request.Reply(accepted, nil); err != nil {
			return call{}, fmt.Errorf("answer the box's ssh: %w", err)
		}

		if starts {
			return wanted, nil
		}
	}

	return call{}, errors.New("the channel closed before it asked for a command")
}
