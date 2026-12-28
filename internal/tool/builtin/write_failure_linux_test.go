//go:build integration && linux

package builtin

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditTool_FailedWriteIsAnError(t *testing.T) {
	path, content := runningFile(t)
	require.Contains(t, string(content), "ELF")
	result, err := newEditTool(filepath.Dir(path), nil, nil).Execute(t.Context(), mustJSON(t, editParams{
		FilePath:   path,
		OldString:  "ELF",
		NewString:  "replacement",
		ReplaceAll: true,
	}))
	require.ErrorIs(t, err, syscall.ETXTBSY)
	assert.Nil(t, result)
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, written)
}

func TestWriteTool_FailedWriteIsAnError(t *testing.T) {
	path, content := runningFile(t)
	dir := filepath.Dir(path)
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
	}
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, written)
}

// Linux refuses to truncate a running executable, even for root.
func runningFile(t *testing.T) (string, []byte) {
	t.Helper()
	program, err := exec.LookPath("sleep")
	require.NoError(t, err)
	content, err := os.ReadFile(program)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, content, 0o700))
	command := exec.CommandContext(t.Context(), path, "30")
	require.NoError(t, command.Start())
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})

	return path, content
}
