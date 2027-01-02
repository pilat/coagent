package egress

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
)

// greeted reads on from what came with the answer to the request.
type greeted struct {
	net.Conn

	reader io.Reader
}

func TestProxy_SSHReachesOnlyListedNames(t *testing.T) {
	f := newSSHProxyFixture(t, "nas")
	for target, want := range map[string]string{
		"ssh://other:2222": "coagent: other is not a name that boxes may use with ssh; the operator lists them in box.ssh\n",
		"ssh://nas:22":     "coagent: nas has port 2222 in the ssh settings of coagent's machine, not 22\n",
	} {
		response := f.request(t, "GET "+target+" HTTP/1.1\r\nHost: nas\r\n\r\n")
		assert.Equal(t, http.StatusForbidden, response.StatusCode)
		assert.Equal(t, want, readBody(t, response))
	}
	response := f.request(t, "POST ssh://nas:2222 HTTP/1.1\r\nHost: nas\r\nContent-Length: 0\r\n\r\n")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode)
}

func TestProxy_AListedNameOpensNoTunnelAndNoAddress(t *testing.T) {
	f := newSSHProxyFixture(t, "127.0.0.1")
	response := f.request(t, "CONNECT 127.0.0.1:2222 HTTP/1.1\r\nHost: 127.0.0.1:2222\r\n\r\n")
	assert.Equal(t, http.StatusForbidden, response.StatusCode)
	assert.Contains(t, readBody(t, response), "a box reaches only public hosts")
}

func TestProxy_EndClosesAnSSHConnection(t *testing.T) {
	f := newSSHProxyFixture(t, "nas")
	conn := f.conn(t, testToken)
	_, err := io.WriteString(conn, "GET ssh://nas:2222 HTTP/1.1\r\nHost: nas\r\n\r\n")
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "SSH-2.0-coagent\r\n", line)
	f.proxy.End(testToken)
	_, err = io.Copy(io.Discard, reader)
	assert.NoError(t, err, "the connection stayed open")
}

func TestProxy_TheLogSaysWhoOpenedAName(t *testing.T) {
	var log strings.Builder
	logger.Init(logger.WithConsoleOutput(&log))
	t.Cleanup(func() { logger.Init(logger.WithConsoleOutput(os.Stderr)) })
	f := newSSHProxyFixture(t, "nas")
	f.proxy.Open(testToken, nil, zap.Int64("project_id", 7), zap.Int64("run_id", 12))
	conn := f.conn(t, testToken)
	_, err := io.WriteString(conn, "GET ssh://nas:2222 HTTP/1.1\r\nHost: nas\r\n\r\n")
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	_, err = http.ReadResponse(reader, nil)
	require.NoError(t, err)
	_, _, key, _, _, err := ssh.ParseKnownHosts(f.proxy.ssh.BoxFiles()[coagenthome.BoxKnownHostsFileName])
	require.NoError(t, err)
	client, _, _, err := ssh.NewClientConn(greeted{Conn: conn, reader: reader}, "coagent:22", &ssh.ClientConfig{
		User:            "deploy",
		HostKeyCallback: ssh.FixedHostKey(key),
	})
	require.NoError(t, err)
	require.NoError(t, client.Close())
	f.proxy.End(testToken)
	require.NoError(t, f.proxy.Close())
	require.NoError(t, f.proxy.ssh.Close(t.Context()))
	for _, part := range []string{"opened", `"project_id": 7`, `"run_id": 12`, `"name": "nas"`} {
		assert.Contains(t, log.String(), part)
	}
}

func newSSHProxyFixture(t *testing.T, name string) *proxyFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	settings := "#!/bin/sh\nprintf 'user deploy\\nport 2222\\n'\n"
	require.NoError(t, os.WriteFile(filepath.Join(home, "ssh"), []byte(settings), 0o700))
	server, err := boxssh.New(t.Context(), []string{name})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, server.Close(context.Background())) })

	return newProxyFixtureWith(t, nil, server)
}

func (g greeted) Read(data []byte) (int, error) { return g.reader.Read(data) }
