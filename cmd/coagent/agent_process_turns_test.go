//go:build integration && linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func TestHarnessE2E_ABoxedAgentTakesATurn(t *testing.T) {
	processOrdinaryTurn(t, true)
}

func TestHarnessE2E_APlainAgentTakesATurn(t *testing.T) {
	processOrdinaryTurn(t, false)
}

func processOrdinaryTurn(t *testing.T, boxed bool) {
	t.Helper()
	f := newProcessFixture(t, boxed)
	f.start(t)
	file := filepath.Join(f.project, "written.txt")
	command := "test -s " + processQuote(file) + "; printf 'plain-command-ok\\n'"
	if boxed {
		command = processIsolationCommand(f)
	}
	f.provider.set(func(request processModelRequest) processModelReply {
		if _, ok := request.result("write-one"); !ok {
			return processCall(
				"write-one",
				"write",
				map[string]any{"file_path": file, "content": "written by a real agent\n"},
			)
		}
		if _, ok := request.result("bash-one"); !ok {
			return processCall("bash-one", "bash", map[string]any{"command": command, "timeout": 9000})
		}
		return processModelReply{Text: "turn-complete"}
	})
	id := f.root(t, "")
	f.send(t, id, "e2e:ordinary")
	f.await(t, id, "turn-complete")
	f.idle(t, id)
	value, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "written by a real agent\n", string(value))
	response, err := f.sessions.GetToolCall(t.Context(), &coagentv1.GetToolCallRequest{
		SessionId:  id,
		ToolCallId: "bash-one",
		MaxBytes:   8192,
	})
	require.NoError(t, err)
	assert.Equal(t, coagentv1.ToolCallState_TOOL_CALL_STATE_COMPLETED, response.GetToolCall().GetState())
	want := "plain-command-ok"
	if boxed {
		want = "boxed-command-ok"
	}
	assert.Contains(t, response.GetResult(), want, "the real Bash command did not confirm its checks")
	pid := f.agent(t)
	f.descriptors(t, pid)
}

func processIsolationCommand(f *processFixture) string {
	dir := filepath.Join(f.home, ".coagent")
	var checks []string
	checks = append(checks, "set -eu", "command -v python3 >/dev/null")
	for _, name := range []string{"secrets", "config.yaml", "daemon.db"} {
		checks = append(
			checks,
			"if head -c 1 "+processQuote(filepath.Join(dir, name))+" >/dev/null 2>&1; then exit 31; fi",
		)
	}
	python := "import socket,sys; s=socket.socket(socket.AF_UNIX); " +
		"s.settimeout(1); " +
		"s.connect(sys.argv[1])"
	checks = append(checks, "if python3 -c "+processQuote(python)+" "+processQuote(filepath.Join(dir, "agent.sock"))+
		" >/dev/null 2>&1; then exit 32; fi")
	checks = append(checks, fmt.Sprintf("test ! -e /proc/%d", f.daemon.pid))
	checks = append(checks, "printf 'visible-process:%s\\n' /proc/[0-9]*")
	checks = append(checks,
		"sleep 100 & sleeper=$!",
		"kill \"$sleeper\"",
		"if wait \"$sleeper\"; then exit 33; fi",
		"printf 'boxed-command-ok\\n'",
	)
	return strings.Join(checks, "; ")
}

func TestHarnessE2E_AReplacedProjectFolderIsWritable(t *testing.T) {
	f := newProcessFixture(t, true)
	f.start(t)
	f.provider.set(func(request processModelRequest) processModelReply {
		marker := strings.TrimPrefix(request.marker(), "e2e:")
		if marker == "replaced" {
			if result, ok := request.result("read-replaced"); !ok {
				return processCall(
					"read-replaced",
					"read",
					map[string]any{"file_path": filepath.Join(f.project, "new.txt")},
				)
			} else if !strings.Contains(result, "new directory") {
				return processModelReply{Text: "replacement-read-failed"}
			}
		}
		callID := "write-" + marker
		if _, ok := request.result(callID); !ok {
			return processCall(callID, "write", map[string]any{
				"file_path": filepath.Join(f.project, marker+".txt"), "content": marker,
			})
		}
		return processModelReply{Text: marker + "-complete"}
	})
	id := f.root(t, "")
	f.send(t, id, "e2e:first")
	f.await(t, id, "first-complete")
	previous := f.agent(t)
	require.NoError(t, os.RemoveAll(f.project))
	require.NoError(t, os.Mkdir(f.project, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.project, "new.txt"), []byte("new directory"), 0o600))
	f.send(t, id, "e2e:replaced")
	f.await(t, id, "replaced-complete")
	value, err := os.ReadFile(filepath.Join(f.project, "replaced.txt"))
	require.NoError(t, err, "replacement project was not writable")
	assert.Equal(t, "replaced", string(value))
	assert.NotEqual(t, previous, f.agent(t))
	require.Eventually(t, func() bool { return processGone(previous) }, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, os.RemoveAll(f.project))
	f.send(t, id, "e2e:gone")
	f.await(t, id, "resolve project root")
	require.NoError(t, os.Mkdir(f.project, 0o700))
	f.send(t, id, "e2e:restored")
	f.await(t, id, "restored-complete")
	assert.FileExists(t, filepath.Join(f.project, "restored.txt"))
}

func processQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
