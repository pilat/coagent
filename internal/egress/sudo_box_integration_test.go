//go:build integration && linux

package egress

import (
	"context"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestBoxEngine_SudoReachesAListedHost(t *testing.T) {
	home := prepareNetworkBox(t)
	folder := filepath.Join(home, "project")
	require.NoError(t, os.Mkdir(folder, 0o700))
	value := strings.Repeat("sample", 3)
	host := newVirtualGitHost(t, value)
	proxy, err := New([]Secret{{Name: "BOX_CRED", Value: value, Hosts: []string{listedTestHost}}}, Identity{}, nil)
	require.NoError(t, err)
	proxy.transport.TLSClientConfig = &tls.Config{RootCAs: host.roots, MinVersion: tls.VersionTLS12}
	proxy.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, host.server.Listener.Addr().String())
	}
	service := environment.New(nil, proxy.BoxFiles())
	require.NoError(t, service.PrepareBoxes(t.Context()))
	runtime := filepath.Join(home, coagenthome.DirName, coagenthome.RuntimeDirName)
	script := "set -eu\nsudo git ls-remote https://git.example.test/public/r.git\nprintf passed > '" + folder + "/result'\n"
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "egress-probe.sh"), []byte(script), 0o600))
	socket, err := net.Listen("unix", filepath.Join(runtime, coagenthome.EgressSocketFileName))
	require.NoError(t, err)
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(socket) }()
	t.Cleanup(func() {
		require.NoError(t, proxy.Close())
		select {
		case err := <-served:
			require.NoError(t, err)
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
	waitNetworkBoxAgent(t, agent)
	require.NoError(t, agent.Err())
	result, err := os.ReadFile(filepath.Join(folder, "result"))
	require.NoError(t, err)
	require.Equal(t, "passed", string(result))
}
