//go:build integration && linux

package egress

import (
	"context"
	"maps"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

// The server's ssh of this test runs what a box asks for in a folder that stands for the other machine.
const sshBoxHost = `#!/bin/sh
cd "$HOME/machine" || exit 1
if [ "$1" = -G ]; then
    printf 'user deploy\nport 2222\n'
    exit 0
fi
sftp=
while [ "$1" != -- ]; do
    [ "$1" != -s ] || sftp=1
    shift
done
shift 2
[ -z "$sftp" ] || exec /usr/lib/openssh/sftp-server
exec sh -c "$1"
`

const sshBoxScript = `set -eu
cd "$1"
head -c 5000000 /dev/urandom > data
test "$(ssh nas 'echo carried; exit 0')" = carried
code=0; ssh nas 'exit 7' || code=$?; test "$code" = 7
test "$(sudo ssh nas 'echo carried')" = carried
scp -q data nas:copied
scp -q -O nas:copied back
cmp data back
git clone -q nas:repository clone
git -C clone commit -q --allow-empty -m 'test: push over ssh'
git -C clone push -q origin HEAD
ssh root@nas true 2> refused && exit 4
grep -q 'logs in as deploy' refused
ssh -p 22 nas true 2> refused && exit 5
grep -q 'nas has port 2222' refused
ssh -o ProxyCommand=none -o HostName=127.0.0.1 -o ConnectTimeout=3 nas true 2> refused && exit 6
ssh -J nas other true 2> refused && exit 7
grep -q 'forwards nothing' refused
touch passed
`

func TestBoxEngine_SSHReachesAListedName(t *testing.T) {
	home := prepareNetworkBox(t)
	folder := filepath.Join(home, "project")
	require.NoError(t, os.Mkdir(folder, 0o700))
	require.NoError(t, os.Mkdir(filepath.Join(home, "machine"), 0o700))
	virtualGit(t, "init", "-q", "--bare", filepath.Join(home, "machine", "repository"))
	require.NoError(t, os.WriteFile(filepath.Join(home, "ssh"), []byte(sshBoxHost), 0o700))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	server, err := boxssh.New(t.Context(), []string{"nas"})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, server.Close(context.Background())) })
	proxy, err := New(nil, Identity{Name: "Operator", Email: "operator@example.test"}, server)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Close()) })
	files := proxy.BoxFiles()
	maps.Copy(files, server.BoxFiles())
	service := environment.New(nil, files)
	require.NoError(t, service.PrepareBoxes(t.Context()))
	runtime := filepath.Join(home, coagenthome.DirName, coagenthome.RuntimeDirName)
	script := "set -- '" + folder + "'\n" + sshBoxScript
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "egress-probe.sh"), []byte(script), 0o600))
	socket, err := net.Listen("unix", filepath.Join(runtime, coagenthome.EgressSocketFileName))
	require.NoError(t, err)
	go func() { _ = proxy.Serve(socket) }()
	proxy.Open(testToken, nil)
	agent := service.StartAgent(sessionwire.Tree{ProjectID: 1, WorkDir: folder}, testToken)
	t.Cleanup(func() {
		agent.Kill()
		waitNetworkBoxAgent(t, agent)
	})
	waitNetworkBoxAgent(t, agent)
	require.NoError(t, agent.Err())
	assert.FileExists(t, filepath.Join(folder, "passed"))
}
