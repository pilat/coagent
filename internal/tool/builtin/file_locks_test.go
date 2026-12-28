package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// discardedReads records nothing, so concurrent reads may share it.
type discardedReads struct{}

func (discardedReads) LookupRead(context.Context, string) (ReadRecord, bool, error) {
	return ReadRecord{}, false, nil
}

func (discardedReads) RecordRead(context.Context, string, ReadRecord) error { return nil }

// Concurrent whole-file rewrites must preserve every edit without leaving a torn tail.
func TestConcurrentEditsKeepEveryEdit(t *testing.T) {
	t.Parallel()

	const lines = 32

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "target.txt")
	padding := strings.Repeat("filler line to make the file worth writing\n", 1000)

	var before, after strings.Builder
	for i := range lines {
		// Every edit changes the length, so a longer version leaves a tail past a shorter one.
		fmt.Fprintf(&before, "line %d\n%s", i, padding)
		fmt.Fprintf(&after, "edited %d%s\n%s", i, strings.Repeat("!", i*100), padding)
	}

	require.NoError(t, os.WriteFile(testFile, []byte(before.String()), 0o644))

	editTool := newEditTool(tmpDir, nil, nil)

	var wg sync.WaitGroup

	errs := make([]error, lines)

	for i := range lines {
		wg.Go(func() {
			params, _ := json.Marshal(editParams{
				FilePath:  testFile,
				OldString: fmt.Sprintf("line %d\n", i),
				NewString: fmt.Sprintf("edited %d%s\n", i, strings.Repeat("!", i*100)),
			})

			_, errs[i] = editTool.Execute(context.Background(), params)
		})
	}

	wg.Wait()

	for i, err := range errs {
		require.NoErrorf(t, err, "edit %d", i)
	}

	content, err := os.ReadFile(testFile)
	require.NoError(t, err)

	if after.String() != string(content) {
		t.Error("an edit was lost or left a tail behind")
	}
}

// TestReadsBesideEditsSeeWholeFilesAndFinish covers reads issued beside mutations: a
// write truncates first, and a waiting writer must not block a read against itself.
func TestReadsBesideEditsSeeWholeFilesAndFinish(t *testing.T) {
	t.Parallel()

	const rounds = 300

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "target.txt")
	require.NoError(t, os.WriteFile(testFile, []byte(strings.Repeat("payload line\n", 1000)+"0\nEND\n"), 0o644))

	editTool := newEditTool(tmpDir, nil, discardedReads{})
	readTool := newReadTool(tmpDir, discardedReads{})

	var wg sync.WaitGroup

	wg.Go(func() {
		for i := range rounds {
			params, _ := json.Marshal(editParams{
				FilePath:  testFile,
				OldString: fmt.Sprintf("line\n%d\nEND", i),
				NewString: fmt.Sprintf("line\n%d\nEND", i+1),
			})

			_, err := editTool.Execute(context.Background(), params)
			assert.NoError(t, err)
		}
	})

	for range 4 {
		wg.Go(func() {
			for range rounds {
				params, _ := json.Marshal(readParams{FilePath: testFile})

				result, err := readTool.Execute(context.Background(), params)
				if assert.NoError(t, err) {
					assert.Contains(t, result.Output, "END", "a read saw a truncated file")
				}
			}
		})
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("reads and edits of one file blocked each other")
	}
}

func TestPathLocksReleaseEntries(t *testing.T) {
	t.Parallel()

	locks := &pathLocks{entries: make(map[string]*pathLockEntry)}

	first, key := locks.acquire("/tmp/a/../a/file.txt")
	second, sameKey := locks.acquire("/tmp/a/file.txt")

	assert.Equal(t, "/tmp/a/file.txt", key)
	assert.Equal(t, key, sameKey)
	assert.Same(t, first, second, "cleaned paths must share one lock")
	assert.Equal(t, 2, first.refs)

	locks.release(key)
	locks.release(key)

	assert.Empty(t, locks.entries, "released paths must not accumulate")
}
