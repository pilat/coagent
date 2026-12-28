//go:build unix

package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/tool"
)

// A FIFO open cannot be canceled; fail on a deadline instead of wedging the package.

func TestFileTools_RefuseWhatIsNotARegularFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	folder := filepath.Join(dir, "folder")
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	require.NoError(t, os.Mkdir(folder, 0o700))
	require.NoError(t, os.Symlink("pipe", filepath.Join(dir, "pipe-link")))
	require.NoError(t, os.Symlink("folder", filepath.Join(dir, "folder-link")))

	patch := newApplyPatchTool(dir, nil)
	update := func(target string) json.RawMessage {
		return marshalApplyPatchParams(t, "--- a/"+target+"\n+++ b/"+target+"\n@@ -1 +1 @@\n-old\n+new\n")
	}
	create := func(target string) json.RawMessage {
		return marshalApplyPatchParams(t, "--- /dev/null\n+++ b/"+target+"\n@@ -0,0 +1 @@\n+new\n")
	}
	execute := func(candidate tool.Tool, params json.RawMessage) error {
		_, err := candidate.Execute(t.Context(), params)

		return err
	}

	for name, call := range map[string]func(target string) error{
		"read": func(target string) error {
			return execute(newReadTool(dir, nil), mustJSON(t, readParams{FilePath: target}))
		},
		"tail": func(target string) error {
			return execute(newTailTool(dir, nil), mustJSON(t, tailParams{FilePath: target}))
		},
		"send_file": func(target string) error {
			return execute(newSendFileTool(dir, 7, 42, fakeSentFileChecker{}), mustJSON(t, sendFileParams{FilePath: target}))
		},
		"edit": func(target string) error {
			return execute(newEditTool(dir, nil, nil),
				mustJSON(t, editParams{FilePath: target, OldString: "old", NewString: "new"}))
		},
		"write": func(target string) error {
			return execute(newWriteTool(dir, nil, nil), mustJSON(t, writeParams{FilePath: target, Content: "new"}))
		},
		"apply_patch update": func(target string) error { return execute(patch, update(target)) },
		"apply_patch create": func(target string) error { return execute(patch, create(target)) },
		"hook projection": func(target string) error {
			_, err := patch.HookCalls(t.Context(), update(target))

			return err
		},
	} {
		for _, target := range []string{"pipe", "pipe-link", "folder", "folder-link"} {
			t.Run(name+" "+target, func(t *testing.T) {
				done := make(chan error, 1)
				go func() { done <- call(target) }()

				select {
				case err := <-done:
					want := "not a regular file"
					if name == "write" && strings.HasPrefix(target, "folder") {
						want = "path is a directory, not a file"
					}
					require.ErrorContains(t, err, want)
				case <-time.After(5 * time.Second):
					t.Fatal("hung on a pipe without a writer")
				}
			})
		}
	}

	assertNoSentFiles(t)
	info, err := os.Lstat(pipe)
	require.NoError(t, err)
	assert.Equal(t, os.ModeNamedPipe, info.Mode().Type())
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestLsTool_RefusesAPipeWithoutHanging(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	done := make(chan error, 1)
	go func() {
		_, err := newLsTool(dir).Execute(t.Context(), mustJSON(t, LsParams{Path: "pipe"}))
		done <- err
	}()
	select {
	case err := <-done:
		require.ErrorContains(t, err, "not a directory")
	case <-time.After(3 * time.Second):
		t.Fatal("ls hung on a pipe without a writer")
	}
}

func TestGrepTool_FIFOPathRejectedPromptly(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))

	params, _ := json.Marshal(grepParams{Pattern: "x", Path: fifo})

	done := make(chan error, 1)
	go func() {
		_, err := newGrepTool(dir).Execute(context.Background(), params)
		done <- err
	}()

	select {
	case err := <-done:
		require.Error(t, err, "grep on a FIFO path must return an error")
	case <-time.After(5 * time.Second):
		t.Fatal("grep hung opening a writer-less FIFO")
	}
}

// A FIFO discovered via glob must be skipped, not hang the whole search.
func TestGrepTool_FIFOInDirSkipped(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))

	params, _ := json.Marshal(grepParams{Pattern: "x", Path: dir})

	done := make(chan struct{})
	go func() {
		_, _ = newGrepTool(dir).Execute(context.Background(), params)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("grep hung on a FIFO found via glob")
	}
}
