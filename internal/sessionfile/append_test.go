package sessionfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppendInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Run("three parts", func(t *testing.T) {
		file, err := SaveInput(7, 42, "report.txt", []byte("first"))
		require.NoError(t, err)
		require.NoError(t, AppendInput(7, file.Path, 5, []byte("second")))
		require.NoError(t, AppendInput(7, file.Path, 11, []byte("third")))
		content, err := os.ReadFile(file.Path)
		require.NoError(t, err)
		assert.Equal(t, "firstsecondthird", string(content))
	})
	t.Run("outside path", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "outside")
		require.NoError(t, os.WriteFile(path, []byte("outside"), 0o600))
		require.Error(t, AppendInput(7, path, 7, []byte("changed")))
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "outside", string(content))
	})
	t.Run("link out", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "outside")
		require.NoError(t, os.WriteFile(path, []byte("outside"), 0o600))
		file, err := SaveInput(7, 42, "report.txt", nil)
		require.NoError(t, err)
		require.NoError(t, os.Remove(file.Path))
		require.NoError(t, os.Symlink(path, file.Path))
		require.Error(t, AppendInput(7, file.Path, 7, []byte("changed")))
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "outside", string(content))
		assert.NoDirExists(t, filepath.Dir(file.Path))
	})
	t.Run("failed part removes its directory", func(t *testing.T) {
		file, err := SaveInput(7, 42, "report.txt", []byte("first"))
		require.NoError(t, err)
		require.Error(t, AppendInput(7, file.Path, 4, []byte("second")))
		assert.NoDirExists(t, filepath.Dir(file.Path))
	})
}
