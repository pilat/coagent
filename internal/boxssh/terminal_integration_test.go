//go:build integration && linux

package boxssh

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func TestRealSSH_ATerminalHasNoEscapes(t *testing.T) {
	host := newTerminalHost(t)
	client, _, err := host.dial(t, "nas", host.user)
	require.NoError(t, err)
	session, err := client.NewSession()
	require.NoError(t, err)
	require.NoError(t, session.RequestPty("xterm", 24, 80, nil))
	session.Stdin = strings.NewReader("\n~.\n~C\nexit 5\n")
	output, err := session.CombinedOutput("sh")
	exit, ok := errors.AsType[*ssh.ExitError](err)
	require.True(t, ok, "%v: %s", err, output)
	assert.Equal(t, 5, exit.ExitStatus(), "%s", output)
}

// OpenSSH's sshd cannot write PTY login records as a regular user.
func newTerminalHost(t *testing.T) *realHost {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	host := &realHost{dir: t.TempDir(), user: "deploy", port: listener.Addr().(*net.TCPAddr).Port}
	peer, err := New(t.Context(), nil)
	require.NoError(t, err)
	peer.accounts["nas"] = account{user: host.user}
	known := fmt.Sprintf("[127.0.0.1]:%d %s", host.port, ssh.MarshalAuthorizedKey(peer.hostKey.PublicKey()))
	require.NoError(t, os.WriteFile(host.dir+"/known", []byte(known), 0o600))
	host.settings(t, "")
	host.useClient(t)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		stop := context.AfterFunc(t.Context(), func() { _ = conn.Close() })
		defer stop()

		client, channels, requests, err := peer.handshake(conn, "nas")
		if err != nil {
			return
		}
		defer client.Close()
		go ssh.DiscardRequests(requests)

		if offered, ok := <-channels; ok {
			answerTerminal(offered)
		}
	}()

	return host
}

func answerTerminal(offered ssh.NewChannel) {
	channel, requests, err := offered.Accept()
	if err != nil {
		return
	}
	defer channel.Close()

	for request := range requests {
		_ = request.Reply(request.Type == "pty-req" || request.Type == "exec", nil)
		if request.Type == "exec" {
			break
		}
	}

	lines := bufio.NewScanner(channel)
	for lines.Scan() {
		if lines.Text() == "exit 5" {
			_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: 5}))
			return
		}
	}
}
