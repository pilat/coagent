package sessionwire

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestReadSkillFiles_SkipsAPipeWithoutHanging(t *testing.T) {
	directory := t.TempDir()
	require.NoError(t, unix.Mkfifo(filepath.Join(directory, "a-pipe.md"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(directory, "b-folder"), 0o700))
	require.NoError(t, unix.Mkfifo(filepath.Join(directory, "b-folder", SkillFileName), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "c-valid.md"), []byte("valid"), 0o600))
	type result struct {
		files []SourceFile
		err   error
	}
	done := make(chan result, 1)
	go func() {
		files, err := ReadSkillFiles(os.DirFS(directory), ".")
		done <- result{files: files, err: err}
	}()
	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.Len(t, got.files, 1)
		assert.Equal(t, "c-valid", got.files[0].Name)
		assert.Equal(t, []byte("valid"), got.files[0].Content)
	case <-time.After(3 * time.Second):
		t.Fatal("reading source files blocked on a pipe")
	}
}
