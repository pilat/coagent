package boxssh

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// A program that answers as OpenSSH's -G does, and otherwise records its arguments and acts as the remote shell.
const standInSSH = `#!/bin/sh
if [ "$1" = -G ]; then
    [ "$3" != unknown ] || { echo "no such settings" >&2; exit 255; }
    cat "$HOME/settings"
    exit 0
fi
printf '%s\n' "$@" >>"$HOME/arguments"
echo $$ >"$HOME/pid"
while [ "$1" != -- ]; do shift; done
shift 2
[ $# -eq 0 ] || exec sh -c "$1"
exec sh
`

type fixture struct {
	home   string
	server *Server
}

type bannerError struct {
	banner string
	cause  error
}

func newFixture(t *testing.T, names ...string) *fixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, "ssh"), []byte(standInSSH), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, "settings"), []byte("user deploy\nport 2222\n"), 0o600))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	server, err := New(t.Context(), names)
	require.NoError(t, err)

	return &fixture{home: home, server: server}
}

// dial opens a connection as a box's ssh does; the returned function ends it as the end of a tree does.
func (f *fixture) dial(t *testing.T, name, user string) (*ssh.Client, context.CancelFunc, error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	near, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	far, err := listener.Accept()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go f.server.Serve(ctx, far, name)
	_, _, key, _, _, err := ssh.ParseKnownHosts(f.server.BoxFiles()["ssh_known_hosts"])
	require.NoError(t, err)
	require.NoError(t, near.SetDeadline(time.Now().Add(30*time.Second)))
	var banner strings.Builder
	conn, channels, requests, err := ssh.NewClientConn(near, "coagent:22", &ssh.ClientConfig{
		User:            user,
		HostKeyCallback: ssh.FixedHostKey(key),
		BannerCallback: func(message string) error {
			banner.WriteString(message)
			return nil
		},
	})
	if err != nil {
		return nil, cancel, &bannerError{banner: banner.String(), cause: err}
	}

	return ssh.NewClient(conn, channels, requests), cancel, nil
}

func (f *fixture) session(t *testing.T) (*ssh.Session, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	client, _, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	session, err := client.NewSession()
	require.NoError(t, err)
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	return session, &stdout, &stderr
}

func (f *fixture) arguments(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.home, "arguments"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (e *bannerError) Error() string { return e.banner + e.cause.Error() }
