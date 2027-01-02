//go:build integration && linux

package egress

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestBoxEngine_ReachesOnlyPublicHosts(t *testing.T) {
	home := prepareNetworkBox(t)
	folder := filepath.Join(home, "project")
	require.NoError(t, os.Mkdir(folder, 0o700))
	proxy, err := New(nil, Identity{}, nil)
	require.NoError(t, err)
	service := environment.New(nil, proxy.BoxFiles())
	require.NoError(t, service.PrepareBoxes(t.Context()))
	var requests atomic.Int32
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, "public test host")
	}))
	listener, err := net.Listen("tcp", net.JoinHostPort(networkBoxOwnAddress(t), "0"))
	require.NoError(t, err)
	require.NoError(t, upstream.Listener.Close())
	upstream.Listener = listener
	upstream.Start()
	t.Cleanup(upstream.Close)
	tlsUpstream := httptest.NewTLSServer(upstream.Config.Handler)
	t.Cleanup(tlsUpstream.Close)
	dial := proxy.dial
	proxy.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "public.example.test:80" {
			return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
		}
		if address == "public.example.test:443" {
			return (&net.Dialer{}).DialContext(ctx, network, tlsUpstream.Listener.Addr().String())
		}
		return dial(ctx, network, address)
	}
	runtime := filepath.Join(home, coagenthome.DirName, coagenthome.RuntimeDirName)
	socket, err := net.Listen("unix", filepath.Join(runtime, coagenthome.EgressSocketFileName))
	require.NoError(t, err)
	require.NoError(t, os.Chmod(socket.Addr().String(), 0o600))
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(socket) }()
	t.Cleanup(func() {
		require.NoError(t, proxy.Close())
		select {
		case err := <-served:
			assert.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Error("egress serving did not end")
		}
	})
	result := filepath.Join(folder, "network-result")
	script := fmt.Sprintf(`set -eu
test "$(ls /sys/class/net)" = lo
test "$(curl --max-time 10 -fsS http://public.example.test/curl)" = 'public test host'
test "$(sudo curl --max-time 10 -fsS http://public.example.test/sudo)" = 'public test host'
test "$(curl --max-time 10 -kfsS https://public.example.test/tunnel)" = 'public test host'
test "$(curl --max-time 10 --noproxy '' -sS -o /dev/null -w '%%{http_code}' %s/refused)" = 403
test "$(curl --max-time 10 -fsS "$1")" = 'box loopback'
if env -u HTTP_PROXY -u http_proxy -u HTTPS_PROXY -u https_proxy -u NO_PROXY -u no_proxy -u ALL_PROXY -u all_proxy curl --max-time 3 -sS http://public.example.test/unproxied; then
    exit 4
fi
printf 'public hosts through the relay; box loopback directly\n' > %s
`, upstream.URL, result)
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "egress-probe.sh"), []byte(script), 0o600))
	token := strings.Repeat("a", treeTokenLength)
	proxy.Open(token, nil)
	agent := service.StartAgent(sessionwire.Tree{ProjectID: 1, WorkDir: folder}, token)
	t.Cleanup(func() {
		agent.Kill()
		waitNetworkBoxAgent(t, agent)
		proxy.End(token)
	})
	waitNetworkBoxAgent(t, agent)
	require.NoError(t, agent.Err())
	proof, err := os.ReadFile(result)
	require.NoError(t, err)
	assert.Equal(t, "public hosts through the relay; box loopback directly\n", string(proof))
	assert.EqualValues(t, 5, requests.Load(), "refused or unproxied requests must not reach the host")
}

func prepareNetworkBox(t *testing.T) string {
	t.Helper()
	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "image", "inspect", config.BoxConfig{}.ImageName()).
		CombinedOutput()
	require.NoError(t, err, "box image required: %s", output)
	home, err := os.MkdirTemp("", "egress-box-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(home)) })
	t.Setenv("HOME", home)
	t.Cleanup(func() { cleanNetworkBox(t, home) })
	return home
}

func networkBoxOwnAddress(t *testing.T) string {
	t.Helper()
	addresses, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		require.NoError(t, err)
		if addr := prefix.Addr(); addr.Is4() && !addr.IsLoopback() {
			return addr.String()
		}
	}
	return "127.0.0.1"
}

func cleanNetworkBox(t *testing.T, home string) {
	t.Helper()
	filter := "label=coagent.home=" + filepath.Join(home, coagenthome.DirName)
	for name := range strings.FieldsSeq(networkBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter)) {
		networkBoxDocker(t, "rm", "--force", name)
	}
	for name := range strings.FieldsSeq(networkBoxDocker(t, "volume", "ls", "--quiet", "--filter", filter)) {
		networkBoxDocker(t, "volume", "rm", name)
	}
	assert.Empty(t, networkBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter))
	assert.Empty(t, networkBoxDocker(t, "volume", "ls", "--quiet", "--filter", filter))
}

func networkBoxDocker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %q: %s", args, output)
	return strings.TrimSpace(string(output))
}

func waitNetworkBoxAgent(t *testing.T, agent environment.Agent) {
	t.Helper()
	select {
	case <-agent.Done():
	case <-time.After(45 * time.Second):
		t.Fatal("owned box agent did not end")
	}
}
