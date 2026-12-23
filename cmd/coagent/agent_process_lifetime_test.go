//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHarnessE2E_AKilledAgentsTurnGoesOn(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f := newProcessFixture(t, boxed)
			f.start(t)
			script := filepath.Join(f.project, "mcp.py")
			require.NoError(t, os.WriteFile(script, []byte(processMCPScript), 0o600))
			started := filepath.Join(f.project, "started")
			line := filepath.Join(f.project, "once.txt")
			blocked := "printf 'once\\n' >> " + processQuote(
				line,
			) + "; printf ready > " + processQuote(
				started,
			) + "; exec sleep 100"
			release := make(chan struct{})
			held := make(chan struct{})
			var once sync.Once
			var cancelled atomic.Bool
			f.provider.set(func(request processModelRequest) processModelReply {
				if request.marker() == "e2e:mcp" {
					return processMCPReply(request, script)
				}
				if request.marker() == "e2e:other" {
					once.Do(func() { close(held) })
					if !processHold(request.Context, release) {
						cancelled.Store(true)
					}
					return processModelReply{Text: "other-unaffected"}
				}
				if _, ok := request.result("background-one"); !ok {
					return processCall(
						"background-one",
						"bash",
						map[string]any{"command": "sleep 100", "background": true},
					)
				}
				if _, ok := request.result("blocked-one"); !ok {
					return processCall("blocked-one", "bash", map[string]any{"command": blocked})
				}
				return processModelReply{Text: "lost-turn-recovered"}
			})
			id := f.root(t, "")
			f.send(t, id, "/config e2e:mcp register the probe MCP server")
			f.await(t, id, "mcp-configured")
			f.send(t, id, "e2e:kill")
			processWaitFile(t, started)
			pid := f.agent(t)
			children := processChildren(pid)
			require.GreaterOrEqual(t, len(children), 3, "command, guardian and MCP server were not all live")
			require.True(t, processHasMCP(children, f.project), "no real MCP server was running")
			require.True(t, processHasGuardian(children), "no command guardian was running")
			background := f.processes(t, id)
			require.NotEmpty(t, background, "background command was not advertised")
			backgroundID := background[0].GetId()
			other := f.root(t, filepath.Join(f.base, "other-project"))
			f.send(t, other, "e2e:other")
			select {
			case <-held:
			case <-time.After(15 * time.Second):
				t.Fatal("second tree did not reach its model")
			}
			f.signal(t, pid, syscall.SIGKILL)
			processAssertGone(t, append(children, pid))
			f.await(t, id, "lost-turn-recovered")
			assert.False(t, cancelled.Load(), "losing one agent cancelled another tree")
			close(release)
			f.await(t, other, "other-unaffected")
			value, err := os.ReadFile(line)
			require.NoError(t, err)
			assert.Equal(t, "once\n", string(value), "recovery repeated a destructive command")
			found := false
			for _, process := range f.processes(t, id) {
				if process.GetId() == backgroundID {
					found = true
					assert.Equal(t, "interrupted", process.GetState())
				}
			}
			assert.True(t, found, "advertised background record disappeared")
		})
	}
}

func TestHarnessE2E_NoAgentOutlivesItsServer(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f, id, line := processDeathFixture(t, boxed)
			children := f.remember()
			require.GreaterOrEqual(t, len(children), 3, "agent, command and MCP process were not all live")
			assert.True(t, processHasMCP(children, f.project), "no real MCP server was running")
			stopObserver := func() {}
			if boxed {
				processReportOuterFlags(t, children)
				pid := f.agent(t)
				require.Contains(t, children, pid, "frozen agent was absent from the survival checks")
				stopObserver = processObserveGroup(t, f, pid)
				f.signal(t, pid, syscall.SIGSTOP)
				require.Eventually(t, func() bool { return processFrozen(pid) }, 5*time.Second, 10*time.Millisecond,
					"agent threads did not all reach the stopped state")
			}
			f.signal(t, f.daemon.pid, syscall.SIGKILL)
			require.Eventually(t, func() bool {
				for _, pid := range children {
					if !processGone(pid) {
						return false
					}
				}
				return true
			}, 10*time.Second, 10*time.Millisecond, "an owned agent, command or MCP process outlived its server")
			select {
			case <-f.daemon.done:
			case <-time.After(10 * time.Second):
				t.Fatal("killed daemon did not exit")
			}
			stopObserver()
			f.start(t)
			f.await(t, id, "death-turn-recovered")
			value, err := os.ReadFile(line)
			require.NoError(t, err)
			assert.Equal(t, "once\n", string(value))
		})
	}
}

func TestHarnessE2E_ARestartSignalsTheWholeService(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f, id, line := processDeathFixture(t, boxed)
			children := f.remember()
			require.True(t, processHasMCP(children, f.project), "no real MCP server was running")
			require.True(t, processHasGuardian(children), "no command guardian was running")
			f.signal(t, f.daemon.pid, syscall.SIGTERM)
			for _, pid := range children {
				f.signal(t, pid, syscall.SIGTERM)
			}
			select {
			case <-f.daemon.done:
			case <-time.After(15 * time.Second):
				t.Fatal("whole-service SIGTERM did not finish in time")
			}
			assert.NotContains(t, f.logs.String(), "Session error:")
			processAssertGone(t, children)
			f.start(t)
			f.await(t, id, "death-turn-recovered")
			value, err := os.ReadFile(line)
			require.NoError(t, err)
			assert.Equal(t, "once\n", string(value))
		})
	}
}

func processDeathFixture(t *testing.T, boxed bool) (*processFixture, int64, string) {
	t.Helper()
	f := newProcessFixture(t, boxed)
	f.start(t)
	script := filepath.Join(f.project, "mcp.py")
	require.NoError(t, os.WriteFile(script, []byte(processMCPScript), 0o600))
	started := filepath.Join(f.project, "death-started")
	line := filepath.Join(f.project, "death-once.txt")
	f.provider.set(func(request processModelRequest) processModelReply {
		if request.marker() == "e2e:mcp" {
			return processMCPReply(request, script)
		}
		if _, ok := request.result("death-command"); !ok {
			return processCall("death-command", "bash", map[string]any{
				"command": "printf 'once\\n' >> " + processQuote(
					line,
				) + "; printf ready > " + processQuote(
					started,
				) + "; exec sleep 100",
			})
		}
		return processModelReply{Text: "death-turn-recovered"}
	})
	id := f.root(t, "")
	f.send(t, id, "/config e2e:mcp register the probe MCP server")
	f.await(t, id, "mcp-configured")
	f.send(t, id, "e2e:death")
	processWaitFile(t, started)
	processWaitFile(t, filepath.Join(f.project, "mcp.pid"))
	return f, id, line
}

func processHasMCP(children []int, project string) bool {
	for _, pid := range children {
		if strings.Contains(strings.Join(processArguments(pid), " "), filepath.Join(project, "mcp.py")) {
			return true
		}
	}
	return false
}

const processMCPScript = `import json, os, sys
with open(os.path.join(os.path.dirname(__file__), "mcp.pid"), "w") as f:
    f.write(str(os.getpid()))
for line in sys.stdin:
    request = json.loads(line)
    if "id" not in request:
        continue
    method = request.get("method")
    if method == "server/discover":
        result = {"supportedVersions": ["2026-07-28"], "capabilities": {"tools": {}}}
    elif method == "initialize":
        result = {"protocolVersion": "2024-11-05", "capabilities": {"tools": {}}, "serverInfo": {"name": "probe", "version": "1"}}
    elif method == "tools/list":
        result = {"tools": [{"name": "ping", "description": "Answers pong", "inputSchema": {"type": "object", "properties": {}}}]}
    elif method == "tools/call":
        result = {"content": [{"type": "text", "text": "pong"}]}
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "error": {"code": -32601, "message": "Method not found"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "result": result}), flush=True)
`
