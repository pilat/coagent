//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (w *walkState) virtualKey(t *testing.T) {
	t.Helper()
	f := w.fixture
	b := w.b
	f.send(t, b, "e2e:keys")
	f.await(t, b, "keys-confirmed")
	f.idle(t, b)
	result := walkToolResult(t, f, b, "walk-keys")
	require.Contains(t, walkProcessEnvironment(result), "WALK_TOKEN=coagent-virtual-")
	require.Contains(t, result, "metadata-http=403")
	require.Contains(t, result, "coagent: 169.254.169.254 does not lead to a public address")
	require.Contains(t, walkProcessEnvironment(string(w.provider.request("e2e:keys"))), "WALK_TOKEN=coagent-virtual-")
	filter := "label=coagent.home=" + filepath.Join(f.home, ".coagent")
	containers := strings.Fields(realBoxDocker(t, "ps", "--all", "--quiet", "--filter", filter))
	require.Len(t, containers, 1)
	inspection := realBoxDocker(t, "inspect", containers[0])
	require.Contains(t, inspection, "buildpack-deps:noble-scm")
	require.NotContains(t, inspection, w.provider.value)
	require.False(t, w.provider.leakedValue(), "the real value reached a provider request")
}

func walkProcessEnvironment(output string) string {
	_, tail, found := strings.CutLast(output, walkProcessMarker)
	if !found {
		return ""
	}
	return tail
}

func (w *walkState) subagent(t *testing.T) {
	t.Helper()
	f := w.fixture
	b := w.b
	f.send(t, b, "e2e:subagent")
	f.await(t, b, "subagent-confirmed")
	f.idle(t, b)
	require.Contains(t, walkToolResult(t, f, b, "walk-subagent"), "child-confirmed")
	content, err := os.ReadFile(filepath.Join(f.project, "child.txt"))
	require.NoError(t, err)
	require.Equal(t, "child file\n", string(content))
}

func (w *walkState) mcp(t *testing.T) {
	t.Helper()
	f := w.fixture
	b := w.b
	f.send(t, b, "/config e2e:mcp register the probe MCP server")
	f.await(t, b, "mcp-configured")
	f.idle(t, b)
	walkToolResult(t, f, b, "add-mcp")
	f.send(t, b, "e2e:mcp-call")
	f.await(t, b, "mcp-confirmed")
	f.idle(t, b)
	require.Contains(t, walkToolResult(t, f, b, "walk-mcp"), "pong")
}

func (w *walkState) clear(t *testing.T) {
	t.Helper()
	f := w.fixture
	a := w.a
	f.send(t, a, "/clear")
	replaced := f.await(t, a, "Session cleared.")
	require.Equal(t, "Session cleared.", replaced.GetContent())
	require.NotEqual(t, a, replaced.GetSessionId())
	a = replaced.GetSessionId()
	w.a = a
	f.send(t, a, "e2e:clear")
	f.await(t, a, "clear-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-clear"), "project payload")
	require.NotContains(t, string(w.provider.request("e2e:clear")), "e2e:skill")
}
