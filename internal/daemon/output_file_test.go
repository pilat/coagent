package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestOutputFile_ExactBytesAndPathlessRefusals(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("exact bytes"))
	require.NoError(t, err)
	_, err = h.store.Commit(h.ctx, sessionstore.Commit{
		SessionID: root,
		Outputs: []sessionstore.Output{{
			Type:       sessionstore.OutputMessage,
			Content:    "file",
			Key:        "tool:send:file:0",
			MessageRef: -1,
			Attributes: map[string]any{sessionstore.OutputAttributeFile: sessionstore.File(file)},
		}},
	})
	require.NoError(t, err)
	rows := h.outbox(root)
	require.Len(t, rows, 1)
	rowID := rows[0].ID
	logger.SetRedactedValues([]string{"exact bytes"})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	part, err := h.mgr.OutputFile(h.ctx, root, rowID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, "exact bytes", string(part.Content))
	_, err = h.mgr.OutputFile(h.ctx, root, rowID, file.Size+1, 100)
	require.ErrorContains(t, err, fmt.Sprintf("size %d", file.Size))
	assert.NotContains(t, err.Error(), file.Path)
	other := h.createRoot(nil)
	_, err = h.mgr.OutputFile(h.ctx, other, rowID, 0, 100)
	require.ErrorContains(t, err, "has no file")
	require.NoError(t, os.Rename(file.Path, file.Path+".kept"))
	_, err = h.mgr.OutputFile(h.ctx, root, rowID, 0, 100)
	require.EqualError(t, err, fmt.Sprintf("the sent file of output %d is no longer on disk", rowID))
	outside := filepath.Join(t.TempDir(), "outside.txt")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0o600))
	require.NoError(t, os.Symlink(outside, file.Path))
	_, err = h.mgr.OutputFile(h.ctx, root, rowID, 0, 100)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), file.Path)
	assert.NotContains(t, err.Error(), outside)
}
