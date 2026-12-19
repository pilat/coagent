package environment

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckFolder(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	svc := New(nil, nil)
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	t.Run("directory", func(t *testing.T) {
		require.NoError(t, svc.CheckFolder(t.Context(), dir))
	})
	t.Run("missing", func(t *testing.T) {
		path := filepath.Join(dir, "missing")
		err := svc.CheckFolder(t.Context(), path)
		require.EqualError(t, err, fmt.Sprintf("directory %q does not exist", path))
		require.ErrorIs(t, err, ErrFolderMissing)
	})
	t.Run("file", func(t *testing.T) {
		err := svc.CheckFolder(t.Context(), file)
		require.EqualError(t, err, fmt.Sprintf("%q is not a directory", file))
		require.ErrorIs(t, err, ErrNotFolder)
	})
	t.Run("below a file", func(t *testing.T) {
		path := filepath.Join(file, "child")
		err := svc.CheckFolder(t.Context(), path)
		require.EqualError(t, err, fmt.Sprintf("inspect directory %q: stat %s: not a directory", path, path))
		var cause *os.PathError
		require.ErrorAs(t, err, &cause)
		require.Equal(t, cause, errors.Unwrap(err))
	})
	t.Run("directory symlink", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(dir, link))
		require.NoError(t, svc.CheckFolder(t.Context(), link))
	})
}
