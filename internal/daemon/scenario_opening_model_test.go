package daemon

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AModelSwitchWhileTheSessionOpensReachesItsFirstCall(t *testing.T) {
	fake := newFakeMCPServer(t, "pong", false)
	fifo := fake.log + ".opening"
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	release, err := os.OpenFile(fifo, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = release.Close() })
	script := strings.Replace(
		fakeMCPScript,
		"*'\"method\":\"initialize\"'*)",
		"*'\"method\":\"initialize\"'*)\n      echo opening >> \"$LOG\"\n      read -r released < \"$LOG.opening\"",
		1,
	)
	require.NoError(t, os.WriteFile(fake.path, []byte(script), 0o700))
	requests := make(chan providerRequest, 8)
	h := newHarness(t, harnessOptions{
		respond:        trivialRespond,
		configure:      withTestModels,
		observeRequest: func(request providerRequest) { requests <- request },
	})
	require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
		Name:    "fake",
		Command: fake.path,
		Args:    fake.args(),
		Enabled: true,
	}))
	root := h.send("answer after opening", nil)
	h.waitUntil("MCP initialization holds session assembly", func() bool { return fake.countNoFail("opening") == 1 })
	require.NoError(t, h.mgr.SetModel(h.ctx, root, "new-model", "high"))
	_, err = release.WriteString("release\n")
	require.NoError(t, err)
	h.waitAnswer(root, "done")
	require.NotEmpty(t, requests)
	first := <-requests
	assert.Equal(t, "new-model", first.Model)
	assert.Equal(t, "high", first.Reasoning.Effort)
	assert.Equal(t, "new-model", h.session(root).Model)
}
