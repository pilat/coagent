//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func TestHarnessE2E_AnAgentTakesATurn(t *testing.T) {
	f := newProcessFixture(t)
	f.start(t)
	file := filepath.Join(f.project, "written.txt")
	command := "test -s " + processQuote(file) + "; printf 'plain-command-ok\\n'"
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
	assert.Contains(t, response.GetResult(), "plain-command-ok", "the real Bash command did not confirm its checks")
	pid := f.agent(t)
	f.descriptors(t, pid)
}

func TestHarnessE2E_AReplacedProjectFolderIsWritable(t *testing.T) {
	f := newProcessFixture(t)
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
	f.idle(t, id)

	// Keep the old inode alive as Docker's bind mount would; the fake engine does not pin it.
	require.NoError(t, os.Rename(f.project, filepath.Join(f.base, "previous-project")))
	require.NoError(t, os.Mkdir(f.project, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.project, "new.txt"), []byte("new directory"), 0o600))
	f.send(t, id, "e2e:replaced")
	f.await(t, id, "replaced-complete")
	value, err := os.ReadFile(filepath.Join(f.project, "replaced.txt"))
	require.NoError(t, err, "replacement project was not writable")
	assert.Equal(t, "replaced", string(value))
	assert.NotEqual(t, previous, f.agent(t))
	require.Eventually(t, func() bool { return processGone(previous) }, 5*time.Second, 10*time.Millisecond)
	f.idle(t, id)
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
