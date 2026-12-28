package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplaceFile(t *testing.T) {
	t.Run("creates parents and replaces content", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "file.txt")
		require.NoError(t, replaceFile(path, []byte("first"), true))
		require.NoError(t, replaceFile(path, []byte("second"), false))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "second", string(content))
	})

	t.Run("does not create parents when disabled for the call", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "missing")
		path := filepath.Join(parent, "file.txt")

		err := replaceFile(path, []byte("content"), false)
		require.Error(t, err)
		assert.NoDirExists(t, parent)
	})

	t.Run("keeps the mode of an existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "private.sh")
		require.NoError(t, os.WriteFile(path, []byte("before"), 0o700))
		require.NoError(t, replaceFile(path, []byte("after"), true))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	})
}
