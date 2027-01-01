package daemon

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestOutputFile_AfterClearAndKill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("kept report"))
	require.NoError(t, err)
	_, err = h.store.Commit(h.ctx, sessionwire.Commit{
		SessionID: root,
		Outputs: []sessionwire.Output{{
			Type:       sessionwire.OutputMessage,
			Content:    "report",
			MessageRef: -1,
			Attributes: map[string]any{sessionwire.OutputAttributeFile: sessionwire.File(file)},
		}},
	})
	require.NoError(t, err)
	row := h.outbox(root)[0].ID
	control := toolCallController(t, h)
	replacement := clearScenarioRoot(t, h, root)
	part, err := control.OutputFile(h.ctx, root, row, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("kept report"), part.Content)
	assert.Zero(t, part.OmittedBytes)
	_, err = newTestController(h.mgr).ForManager("alpha").KillSession(h.ctx,
		controllerapi.SessionKillData{SessionID: replacement})
	require.NoError(t, err)
	part, err = control.OutputFile(h.ctx, root, row, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("kept report"), part.Content)
	assert.Zero(t, part.OmittedBytes)
}

func TestBackgroundProcessOutput_OfASubagentThroughItsRoot(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	child := h.createUnlinkedChild(root)
	process := seedReadableProcess(t, h, child, root, "child-process", "call", []byte("child output"))
	control := toolCallController(t, h)
	output, err := control.BackgroundProcessOutput(h.ctx, root, process.ID, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("child output"), output.Output)
	assert.Equal(t, child, output.Process.OwnerSessionID)
	assert.Equal(t, process.ID, output.Process.ID)
	assert.Zero(t, output.OmittedBytes)
}

func TestBackgroundProcessOutput_OfALargeRunningProcess(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	content := bytes.Repeat([]byte("0123456789abcdef"), (2<<20)/16)
	process := seedReadableProcess(t, h, root, root, "large-process", "call", content)
	control := toolCallController(t, h)
	const limit = 1 << 20
	first, err := control.BackgroundProcessOutput(h.ctx, root, process.ID, limit)
	require.NoError(t, err)
	assert.Equal(t, content[len(content)-limit:], first.Output)
	assert.Equal(t, int64(len(content)-limit), first.OmittedBytes)
	assert.Equal(t, string(sessionwire.ProcessStateRunning), first.Process.State)
	f, err := os.OpenFile(process.OutputPath, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	appended := bytes.Repeat([]byte("next"), 10_000)
	_, err = f.Write(appended)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	content = append(content, appended...)
	second, err := control.BackgroundProcessOutput(h.ctx, root, process.ID, limit)
	require.NoError(t, err)
	assert.Equal(t, content[len(content)-limit:], second.Output)
	assert.Equal(t, int64(len(content)-limit), second.OmittedBytes)
	assert.Equal(t, string(sessionwire.ProcessStateRunning), second.Process.State)
}
