package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/transcript"
)

func TestBackgroundProcesses_CoverTheSessionAndItsSubagents(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root, other := h.createRoot(nil), h.createRoot(nil)
	child := h.createUnlinkedChild(root)
	grandchild := h.createUnlinkedChild(child)
	for _, owner := range []int64{root, child, grandchild, other} {
		rootID := root
		if owner == other {
			rootID = other
		}
		seedReadableProcess(t, h, owner, rootID, fmt.Sprintf("owner-%d", owner), "call", []byte("output"))
	}
	for _, tc := range []struct {
		owner int64
		want  []int64
	}{
		{owner: root, want: []int64{root, child, grandchild}},
		{owner: child, want: []int64{child, grandchild}},
		{owner: grandchild, want: []int64{grandchild}},
	} {
		rows, more, err := h.mgr.BackgroundProcesses(h.ctx, tc.owner, "", 100)
		require.NoError(t, err)
		assert.False(t, more)
		owners := make([]int64, 0, len(rows))
		for _, row := range rows {
			owners = append(owners, row.OwnerSessionID)
		}
		assert.ElementsMatch(t, tc.want, owners)
	}
}

func TestBackgroundProcesses_NameTheStartingCallAsTheTrailDoes(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	const secret = "process-test-secret"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	command := "\t printf\n " + secret + " " + strings.Repeat("界", 90)
	args, err := json.Marshal(map[string]string{"command": command})
	require.NoError(t, err)
	raw := seedProcessCalls(t, h, root, []llmwire.ToolCall{
		{ID: "single", Name: "bash", Arguments: args},
		{ID: "parallel-a", Name: "bash", Arguments: []byte(`{"command":"echo first"}`)},
		{ID: "parallel-b", Name: "bash", Arguments: []byte(`{"command":"echo second"}`)},
		{
			ID:   "batch",
			Name: "batch",
			Arguments: []byte(
				`{"calls":[{"tool":"bash","params":{"command":"echo a"}},{"tool":"bash","params":{"command":"echo b"}}]}`,
			),
		},
	})
	want := h.mgr.TrailCalls(raw, "")
	require.Len(t, want, 5)
	assert.Len(t, []rune(want[0].Argument), 80)
	assert.NotContains(t, want[0].Argument, secret)
	assert.NotContains(t, want[0].Argument, "\n")
	assert.Contains(t, want[0].Argument, "[REDACTED]")
	for _, id := range []string{"single", "parallel-a", "parallel-b", "batch"} {
		seedReadableProcess(t, h, root, root, "process-"+id, id, nil)
	}
	rows, _, err := h.mgr.BackgroundProcesses(h.ctx, root, "", 100)
	require.NoError(t, err)
	require.Len(t, rows, 4)
	byID := make(map[string]*controllerapi.ToolCallInfo, len(rows))
	for _, row := range rows {
		byID[row.ID] = row.ToolCall
	}
	for i, id := range []string{"single", "parallel-a", "parallel-b"} {
		require.NotNil(t, byID["process-"+id])
		assert.Equal(t, want[i], *byID["process-"+id])
		out, readErr := h.mgr.BackgroundProcessOutput(h.ctx, root, "process-"+id, 100)
		require.NoError(t, readErr)
		require.NotNil(t, out.Process.ToolCall)
		assert.Equal(t, want[i], *out.Process.ToolCall)
	}
	assert.Nil(t, byID["process-batch"])
}

func TestBackgroundProcesses_StatusOmitsTheStartingCommand(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	const command = "printf private_background_command"
	seedProcessCalls(t, h, root, []llmwire.ToolCall{
		{ID: "known", Name: "bash", Arguments: []byte(`{"command":"` + command + `"}`)},
	})
	process := seedReadableProcess(t, h, root, root, "status-process", "known", nil)

	listed, _, err := h.mgr.BackgroundProcesses(h.ctx, root, "", 100)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.NotNil(t, listed[0].ToolCall)
	assert.Equal(t, command, listed[0].ToolCall.Argument)

	status, err := h.mgr.SessionStatus(h.ctx, root)
	require.NoError(t, err)
	require.Len(t, status.BackgroundProcesses, 1)
	assert.Equal(t, process.ID, status.BackgroundProcesses[0].ID)
	assert.Nil(t, status.BackgroundProcesses[0].ToolCall)

	text, err := h.mgr.currentStatus(h.ctx, root)
	require.NoError(t, err)
	assert.Contains(t, text, process.ID)
	assert.NotContains(t, text, command)
}

func TestBackgroundProcessOutput_IsBoundedAndSaysWhatItOmits(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	content := []byte{0xff, 0x00, 'a', 'b', 'c', 'd'}
	process := seedReadableProcess(t, h, root, root, "bounded", "call", content)
	for _, limit := range []int{1, len(content), len(content) + 10} {
		out, err := h.mgr.BackgroundProcessOutput(h.ctx, root, process.ID, limit)
		require.NoError(t, err)
		omitted := max(0, len(content)-limit)
		assert.Equal(t, content[omitted:], out.Output)
		assert.Equal(t, int64(omitted), out.OmittedBytes)
		assert.Equal(t, process.ID, out.Process.ID)
		assert.Equal(t, root, out.Process.OwnerSessionID)
		assert.Equal(t, int64(len(content)), out.Process.OutputBytes)
	}
}

func TestBackgroundProcessOutput_RefusesAProcessOutsideTheSessionsTree(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root, other := h.createRoot(nil), h.createRoot(nil)
	child := h.createUnlinkedChild(root)
	seedReadableProcess(t, h, root, root, "parent", "call", nil)
	seedReadableProcess(t, h, other, other, "foreign", "call", nil)
	foreground := seedReadableProcess(t, h, root, root, "foreground", "call", nil)
	_, err := h.db.ExecContext(
		h.ctx,
		`UPDATE background_processes SET advertised_at = NULL WHERE id = ?`,
		foreground.ID,
	)
	require.NoError(t, err)
	for _, tc := range []struct {
		owner int64
		id    string
	}{
		{owner: root, id: "foreign"},
		{owner: child, id: "parent"},
		{owner: root, id: "foreground"},
		{owner: root, id: "unknown"},
	} {
		_, err := h.mgr.BackgroundProcessOutput(h.ctx, tc.owner, tc.id, 100)
		require.EqualError(t, err, "background process "+tc.id+" not found")
	}
}

func TestBackgroundProcessOutput_SaysWhenTheFileIsGone(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := seedReadableProcess(t, h, root, root, "gone", "call", []byte("lost"))
	require.NoError(t, os.Rename(process.OutputPath, filepath.Join(t.TempDir(), "moved-output")))
	_, err := h.mgr.BackgroundProcessOutput(h.ctx, root, process.ID, 100)
	require.EqualError(t, err, "the captured output of background process gone is no longer on disk")
	assert.NotContains(t, err.Error(), process.OutputPath)
}

func seedReadableProcess(
	t *testing.T,
	h *harness,
	owner, root int64,
	id, call string,
	output []byte,
) backgroundprocess.Process {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output")
	require.NoError(t, os.WriteFile(path, output, 0o600))
	now := time.Now().UTC()
	process := backgroundprocess.Process{
		ID: id, SessionID: owner, RootSessionID: root, ToolCallID: call, OutputPath: path,
		CreatedAt: now, Deadline: now.Add(time.Minute), AdvertisedAt: &now,
		OutputSize: int64(len(output)), State: backgroundprocess.StateRunning,
	}
	require.NoError(t, h.mgr.processStore.InsertProcess(h.ctx, process))
	return process
}

func seedProcessCalls(t *testing.T, h *harness, owner int64, calls []llmwire.ToolCall) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(calls)
	require.NoError(t, err)
	_, err = h.store.Commit(h.ctx, sessionstore.Commit{SessionID: owner, Messages: []*transcript.Message{{
		Role: llmwire.RoleAssistant, ToolCalls: raw,
	}}})
	require.NoError(t, err)
	return raw
}
