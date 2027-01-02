package boxssh

import (
	"context"
	"errors"
	"fmt"
	"io"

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

func serveSession(ctx context.Context, name string, target account, offered ssh.NewChannel) {
	log := logger.Ctx(ctx).Named("boxssh.session").With(zap.String("name", name))

	defer func() {
		if value := recover(); value != nil {
			log.Error("session_panic", zap.Any("panic", value), zap.Stack("stack"))
		}
	}()

	channel, requests, err := offered.Accept()
	if err != nil {
		log.Debug("accept_failed", zap.Error(err))

		return
	}
	defer channel.Close()

	wanted, err := readCall(requests)
	if err != nil {
		log.Debug("no_call", zap.Error(err))

		_ = channel.Close()
		// Requests that nobody takes would keep the connection from noticing its end.
		ssh.DiscardRequests(requests)

		return
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	closed := drainSessionRequests(requests, cancel)
	status := carryOut(ctx, name, target, wanted, channel)

	if _, err := channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status})); err != nil {
		log.Debug("send_status", zap.Error(err))
	}

	_ = channel.Close()
	// Until the box closes its side too, the channel still buffers what it sends, so the session still counts.
	<-closed
}

// The requests end with the channel, and the process must not outlive it.
func drainSessionRequests(requests <-chan *ssh.Request, cancel context.CancelFunc) <-chan struct{} {
	closed := make(chan struct{})

	go func() {
		defer close(closed)
		defer cancel()

		ssh.DiscardRequests(requests)
	}()

	return closed
}

// carryOut runs the machine's own ssh until it has ended and its output has been passed on.
func carryOut(ctx context.Context, name string, target account, wanted call, channel ssh.Channel) uint32 {
	errorOutput := channel.Stderr()
	cmd := hostSSH(ctx, wanted.arguments(name, target)...)
	cmd.Env = append(cmd.Environ(), "TERM="+wanted.terminal)
	cmd.Stdout = channel
	cmd.Stderr = errorOutput

	// Wait must not wait for input: the client ends that only after it has the status.
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}

	if err != nil {
		_, _ = fmt.Fprintln(errorOutput, "coagent: cannot start ssh on coagent's machine:", err)

		return failedStatus
	}

	go func() {
		_, _ = io.Copy(stdin, channel)
		_ = stdin.Close()
	}()

	_ = cmd.Wait() // The status below says it.

	status := cmd.ProcessState.ExitCode()
	if status < 0 || status == failedStatus {
		_, _ = fmt.Fprintf(errorOutput, loginHint, target.user, target.port, name)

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
