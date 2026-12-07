package daemon

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_EndedBackgroundProcessIsListedAfterRestart(t *testing.T) {
	const command = "printf 'first line\\nsecond line\\n'; exit 3"
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "bash") || hasUserContaining(messages, "<process_completion>") {
			return textReply("command finished")
		}
		return callReply("background-build", "bash", `{"command":`+mustQuoteJSON(command)+`,"background":true}`)
	}
	dbPath := filepath.Join(t.TempDir(), "ended-process.db")
	first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	installScenarioProcessService(t, first)
	root := first.send("run a background build", nil)
	var id string
	first.waitUntil("the command has a process row", func() bool {
		err := first.db.QueryRowContext(
			first.ctx,
			`SELECT id FROM background_processes WHERE session_id = ? AND tool_call_id = 'background-build'`,
			root,
		).Scan(&id)
		return err == nil
	})
	first.waitProcess(id, backgroundprocess.StateFailed)
	first.waitAnswer(root, "command finished")
	first.waitUntil("the root is idle", func() bool { return !first.mgr.HasActiveLoop(root) })
	first.shutdown()
	second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	installScenarioProcessService(t, second)
	require.NoError(t, second.mgr.Start(second.ctx))
	rows, more, err := second.mgr.BackgroundProcesses(second.ctx, root, "", 10)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, rows, 1)
	process := rows[0]
	assert.Equal(t, id, process.ID)
	assert.Equal(t, "failed", process.State)
	require.NotNil(t, process.ExitCode)
	assert.Equal(t, 3, *process.ExitCode)
	require.NotNil(t, process.EndedAt)
	assert.False(t, process.EndedAt.Before(process.StartedAt))
	require.NotNil(t, process.ToolCall)
	assert.Equal(t, "background-build", process.ToolCall.ID)
	assert.Equal(t, command, process.ToolCall.Argument)
	out, err := second.mgr.BackgroundProcessOutput(second.ctx, root, id, 100)
	require.NoError(t, err)
	assert.Equal(t, process, out.Process)
	assert.Equal(t, []byte("first line\nsecond line\n"), out.Output)
	assert.Zero(t, out.OmittedBytes)
}
