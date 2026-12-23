//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarnessE2E_AFrozenAgentIsKilledAtTheStopDeadline(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			testFrozenAgentStop(t, boxed)
		})
	}
}

func testFrozenAgentStop(t *testing.T, boxed bool) {
	f := newProcessFixture(t, boxed)
	script := filepath.Join(f.project, "mcp.py")
	require.NoError(t, os.WriteFile(script, []byte(processStubbornMCPScript), 0o600))
	f.start(t)
	started := filepath.Join(f.project, "frozen-started")
	f.provider.set(func(request processModelRequest) processModelReply {
		if request.marker() == "e2e:mcp" {
			return processMCPReply(request, script)
		}
		if request.marker() == "e2e:after-stop" {
			return processModelReply{Text: "new-agent-answered"}
		}
		return processCall("freeze-command", "bash", map[string]any{
			"command": "printf ready > " + processQuote(started) + "; exec sleep 100",
		})
	})
	id := f.root(t, "")
	f.send(t, id, "/config e2e:mcp register the probe MCP server")
	f.await(t, id, "mcp-configured")
	f.send(t, id, "e2e:freeze")
	processWaitFile(t, started)
	pid := f.agent(t)
	children := processChildren(pid)
	require.True(t, processHasMCP(children, f.project), "no MCP server was running before the frozen stop")
	require.True(t, processHasGuardian(children), "no command guardian was running before the frozen stop")
	f.signal(t, pid, syscall.SIGSTOP)
	began := time.Now()
	f.send(t, id, "/stop")
	require.Eventually(t, func() bool { return f.stopped(t, id) }, 45*time.Second, 100*time.Millisecond,
		"frozen agent held /stop past its deadline: %s", f.logs.String())
	elapsed := time.Since(began)
	assert.GreaterOrEqual(t, elapsed, 29*time.Second)
	assert.Less(t, elapsed, 40*time.Second)
	assert.True(t, processGone(pid))
	processAssertGone(t, children)
	f.send(t, id, "e2e:after-stop")
	f.await(t, id, "new-agent-answered")
	assert.NotEqual(t, pid, f.agent(t))
}
