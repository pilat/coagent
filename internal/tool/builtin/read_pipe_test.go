//go:build linux

package builtin

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/todo"
)

func TestBuildStack_ReadRefusesAPipeWithoutHanging(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	stack, err := BuildStack(t.Context(), StackConfig{
		Tree:   stackTree(dir),
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })
	done := make(chan error, 1)
	go func() {
		_, readErr := stack.Registry.Get("read").Execute(t.Context(), mustJSON(t, readParams{FilePath: "pipe"}))
		done <- readErr
	}()
	select {
	case err := <-done:
		require.ErrorContains(t, err, "not a regular file")
	case <-time.After(3 * time.Second):
		t.Fatal("read hung on a pipe without a writer through BuildStack")
	}
}
