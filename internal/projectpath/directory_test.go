package projectpath

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequireDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	t.Run("directory", func(t *testing.T) {
		require.NoError(t, RequireDirectory(dir))
	})
	t.Run("missing", func(t *testing.T) {
		path := filepath.Join(dir, "missing")
		require.EqualError(t, RequireDirectory(path), fmt.Sprintf("directory %q does not exist", path))
	})
	t.Run("file", func(t *testing.T) {
		require.EqualError(t, RequireDirectory(file), fmt.Sprintf("%q is not a directory", file))
	})
	t.Run("below a file", func(t *testing.T) {
		require.Error(t, RequireDirectory(filepath.Join(file, "child")))
	})
}
