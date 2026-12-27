package builtin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fileMutationCall struct {
	ctx           context.Context
	path          string
	content       []byte
	createParents bool
}

type recordingFileMutator struct {
	calls []fileMutationCall
	err   error
}

type mutationContextKey struct{}

func (m *recordingFileMutator) WriteFile(
	ctx context.Context,
	path string,
	content []byte,
	createParents bool,
) error {
	m.calls = append(m.calls, fileMutationCall{
		ctx:           ctx,
		path:          path,
		content:       append([]byte(nil), content...),
		createParents: createParents,
	})

	return m.err
}

func TestDirectFileMutator(t *testing.T) {
	mutator := directFileMutator{}

	t.Run("creates parents and replaces content", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "file.txt")
		require.NoError(t, mutator.WriteFile(context.Background(), path, []byte("first"), true))
		require.NoError(t, mutator.WriteFile(context.Background(), path, []byte("second"), false))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "second", string(content))
	})

	t.Run("does not create parents when disabled for the call", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "missing")
		path := filepath.Join(parent, "file.txt")

		err := mutator.WriteFile(context.Background(), path, []byte("content"), false)
		require.Error(t, err)
		assert.NoDirExists(t, parent)
	})

	t.Run("keeps the mode of an existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "private.sh")
		require.NoError(t, os.WriteFile(path, []byte("before"), 0o700))
		require.NoError(t, mutator.WriteFile(context.Background(), path, []byte("after"), true))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	})
}
