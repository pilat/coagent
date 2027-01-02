//go:build integration && linux

package egress

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

const virtualBoxScript = `set -eu
git clone -q git@git.example.test:r.git checkout
cd checkout
head -c 60000000 /dev/urandom > blob
git add blob
git commit -qm 'test: push a large blob'
git push -q origin HEAD
git config user.email local@example.test
git commit --allow-empty -qm 'test: use the project identity'
git push -q origin HEAD
test "$(curl --max-time 10 -fsS -H "Authorization: Bearer $BOX_CRED" https://git.example.test/check)" = accepted
test "$(curl --max-time 10 -fsS -H "Authorization: token $BOX_CRED" https://git.example.test/check)" = accepted
test "$(curl --max-time 10 -fsS -u "x-access-token:$BOX_CRED" https://git.example.test/check)" = accepted
python3 - <<'PY'
import os, urllib.request
request = urllib.request.Request('https://git.example.test/check', headers={'Authorization': 'Bearer ' + os.environ['BOX_CRED']})
assert urllib.request.urlopen(request, timeout=10).read() == b'accepted'
PY
env > ../virtual-env
touch ../ready
for i in $(seq 1 600); do
    test ! -e ../release || exit 0
    sleep 0.1
done
exit 7
`

type virtualBoxScanner struct {
	scanner *logger.SecretScanner
}

func TestBoxEngine_PushesWithAVirtualKey(t *testing.T) {
	home := prepareNetworkBox(t)
	folder := filepath.Join(home, "project")
	require.NoError(t, os.Mkdir(folder, 0o700))
	value := strings.Repeat("sample", 5)
	host := newVirtualGitHost(t, value)
	identity := Identity{Name: `Ольга "O" \ Example`, Email: "operator@example.test"}
	proxy, err := New([]Secret{{Name: "BOX_CRED", Value: value, Hosts: []string{"git.example.test"}}}, identity, nil)
	require.NoError(t, err)
	proxy.exchange.Transport.(*http.Transport).TLSClientConfig = &tls.Config{
		RootCAs:    host.roots,
		MinVersion: tls.VersionTLS12,
	}
	proxy.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "git.example.test:443" {
			return nil, fmt.Errorf("unexpected fake host address %s", address)
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, host.server.Listener.Addr().String())
	}
	service := environment.New(nil, proxy.BoxFiles())
	require.NoError(t, service.PrepareBoxes(t.Context()))
	runtime := filepath.Join(home, coagenthome.DirName, coagenthome.RuntimeDirName)
	script := "cd '" + folder + "'\n" + virtualBoxScript
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "egress-probe.sh"), []byte(script), 0o600))
	socket, err := net.Listen("unix", filepath.Join(runtime, coagenthome.EgressSocketFileName))
	require.NoError(t, err)
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(socket) }()
	t.Cleanup(func() {
		require.NoError(t, proxy.Close())
		select {
		case err := <-served:
			assert.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Error("proxy did not stop")
		}
	})
	keys := proxy.NewKeys()
	proxy.Open(testToken, keys)
	agent := service.StartAgent(sessionwire.Tree{ProjectID: 1, WorkDir: folder, VirtualKeys: keys}, testToken)
	t.Cleanup(func() {
		agent.Kill()
		waitNetworkBoxAgent(t, agent)
		proxy.End(testToken)
	})
	ready := filepath.Join(folder, "ready")
	require.Eventually(t, func() bool {
		_, err := os.Stat(ready)
		select {
		case <-agent.Done():
			return true
		default:
		}
		return err == nil
	}, 90*time.Second, 50*time.Millisecond)
	require.NoError(t, agent.Err())
	require.FileExists(t, ready)
	assert.EqualValues(t, 4, host.checks.Load())
	assert.Equal(t, "60000000", virtualGit(t, "--git-dir", host.repo, "cat-file", "-s", "main:blob"))
	assert.Equal(
		t,
		identity.Name+" <"+identity.Email+">",
		virtualGit(t, "--git-dir", host.repo, "show", "-s", "--format=%an <%ae>", "HEAD~"),
	)
	assert.Equal(t, "local@example.test", virtualGit(t, "--git-dir", host.repo, "show", "-s", "--format=%ae", "HEAD"))
	env, err := os.ReadFile(filepath.Join(folder, "virtual-env"))
	require.NoError(t, err)
	assert.Contains(t, string(env), "BOX_CRED="+keys["BOX_CRED"])
	assert.NotContains(t, string(env), value)
	require.False(t, searchVirtualBox(t, home, value), "a real value reached the box's variables or files")
	require.True(t, searchVirtualBox(t, home, keys["BOX_CRED"]), "the search did not find its virtual-key control")
	require.NoError(t, os.WriteFile(filepath.Join(folder, "release"), nil, 0o600))
	waitNetworkBoxAgent(t, agent)
	require.NoError(t, agent.Err())
	t.Log("SSH clone, 60 MB push, operator identity, local email, curl and urllib passed; real value absent from box")
}

func (w virtualBoxScanner) Write(part []byte) (int, error) {
	w.scanner.Write(part)
	return len(part), nil
}

func searchVirtualBox(t *testing.T, home, value string) bool {
	t.Helper()
	logger.SetRedactedValues([]string{value})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	scanner := logger.NewSecretScanner()
	filter := "label=coagent.home=" + filepath.Join(home, coagenthome.DirName)
	name := networkBoxDocker(t, "ps", "--quiet", "--filter", filter)
	require.NotEmpty(t, name)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "docker", "exec", "--user=0:0", name, "sh", "-c",
		`set -e
find /run/coagent /tmp `+coagenthome.BoxTrustBundlePath+` -type f -exec cat {} +
for entry in /proc/[0-9]*/environ; do
    cat "$entry" 2>/dev/null || :
done`)
	var errors bytes.Buffer
	command.Stdout = virtualBoxScanner{scanner: scanner}
	command.Stderr = &errors
	require.NoError(t, command.Run(), "%s", errors.String())
	return scanner.Found()
}
