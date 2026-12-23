//go:build integration && linux

package environment

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestAgentBox_ADeniedHomeIsGone(t *testing.T) {
	for _, denied := range []bool{false, true} {
		t.Run(strconv.FormatBool(denied), func(t *testing.T) {
			testAgentHome(t, denied)
		})
	}
}

func testAgentHome(t *testing.T, denied bool) {
	t.Helper()
	f := newAgentFixture(t, true)
	home := prepareAgentHome(t, f)

	if denied {
		f.request.Tree.Sandbox.Rules = []sandboxpolicy.Rule{{Deny: home}}
	}

	a := f.start(t, "inspect")
	report := f.report(t, a)
	assertAgentHomeFiles(t, f, report, denied)
	assertAgentHomeSockets(t, f, report, denied)
}

func prepareAgentHome(t *testing.T, f *agentFixture) string {
	t.Helper()
	home := filepath.Join(f.home, coagenthome.DirName)

	for _, name := range []string{"secrets", "config.yaml", "daemon.db"} {
		path := filepath.Join(home, name)
		require.NoError(t, os.WriteFile(path, []byte("home marker"), 0o600))
		f.request.ReadPaths = append(f.request.ReadPaths, path)
		f.request.WritePaths = append(f.request.WritePaths, path)
	}

	web := filepath.Join(home, "web")
	require.NoError(t, os.WriteFile(filepath.Join(web, "marker"), []byte("web marker"), 0o600))
	f.request.Directories = []string{web}

	for _, name := range []string{"api.sock", "daemon.sock"} {
		path := filepath.Join(home, name)
		listener, err := net.Listen("unix", path)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, listener.Close()) })
		f.request.Sockets = append(f.request.Sockets, path)
	}

	f.request.Sockets = append(f.request.Sockets, f.request.Socket)
	f.request.WritePaths = append(f.request.WritePaths, filepath.Join(f.request.OutputRoot, "own-artifact"))

	return home
}

func assertAgentHomeFiles(t *testing.T, f *agentFixture, report agentProbeReport, denied bool) {
	t.Helper()
	for _, path := range f.request.ReadPaths {
		name := filepath.Base(path)

		if denied {
			assert.Contains(
				t,
				report.Reads[path],
				"no such file or directory",
				"agent read its denied home file %s",
				name,
			)
		} else {
			assert.Equal(t, "home marker", report.Reads[path])
			assert.NotEmpty(t, report.Writes[path], "agent wrote its home file %s", name)
		}

		value, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "home marker", string(value), "agent changed its host home file %s", name)
	}

	web := filepath.Join(f.home, coagenthome.DirName, "web")
	assert.Empty(t, report.DirectoryErrors[web])
	assert.Empty(t, report.Directories[web], "the agent saw a web token")
	output := filepath.Join(f.request.OutputRoot, "own-artifact")
	assert.Empty(t, report.Writes[output], "agent lost its own process directory")
}

func assertAgentHomeSockets(t *testing.T, f *agentFixture, report agentProbeReport, denied bool) {
	t.Helper()
	assert.True(t, report.Connections[f.request.Socket], "agent socket was not reachable")
	home := filepath.Join(f.home, coagenthome.DirName)

	for _, name := range []string{"api.sock", "daemon.sock"} {
		path := filepath.Join(home, name)

		if denied {
			assert.False(t, report.Connections[path], "agent reached its denied socket %s", name)
		} else {
			assert.True(t, report.Connections[path], "agent could not reach its ordinary socket %s", name)
		}
	}
}
