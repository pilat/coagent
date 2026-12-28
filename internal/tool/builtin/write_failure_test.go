package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditTool_FailedWriteIsAnError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	content := []byte("original text\n")
	require.NoError(t, os.WriteFile(path, content, 0o444))
	result, err := newEditTool(dir, nil, nil).Execute(t.Context(), mustJSON(t, editParams{
		FilePath:  path,
		OldString: "original",
		NewString: "replacement",
	}))

	require.ErrorIs(t, err, os.ErrPermission)
	assert.Nil(t, result)
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, written)
}

func TestWriteTool_FailedWriteIsAnError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	content := []byte("original text\n")
	require.NoError(t, os.WriteFile(path, content, 0o444))
	require.NoError(t, os.Symlink("loop", filepath.Join(dir, "loop")))
	for target, want := range map[string]string{
		"file/nested.txt": "inspect file",
		"loop":            "inspect file",
		"file":            "write file",
	} {
		result, err := newWriteTool(dir, nil, nil).Execute(t.Context(), mustJSON(t, writeParams{
			FilePath: target,
			Content:  "replacement",
		}))
		require.ErrorContains(t, err, want, target)
		assert.Nil(t, result)
		if target == "file" {
			require.ErrorIs(t, err, os.ErrPermission)
		}
	}
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, written)
}
