package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

func TestSendFile(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		content   string
		size      int64
		wantError string
	}{
		{name: "accepted", path: "report.txt", content: "the report"},
		{name: "relative", path: "./report.txt", content: "relative bytes"},
		{name: "stored name", path: "report[1].txt", content: "same bytes"},
		{name: "over the bound", path: "report.zip", size: 63_100_000, wantError: "63.1MB and send_file takes at most 50MB"},
		{name: "empty", path: "report.txt", wantError: "report.txt is empty"},
		{name: "directory", path: ".", wantError: "requires a regular file"},
		{name: "missing", path: "missing", wantError: "open file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			dir := t.TempDir()
			path := filepath.Join(dir, tc.path)
			if tc.name != "directory" && tc.name != "missing" {
				require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))

				if tc.size != 0 {
					require.NoError(t, os.Truncate(path, tc.size))
				}
			}

			params, err := json.Marshal(sendFileParams{FilePath: path})
			if tc.name == "relative" {
				params, err = json.Marshal(sendFileParams{FilePath: tc.path})
			}

			require.NoError(t, err)
			result, err := newSendFileTool(dir, nil, 7, 42, fakeSentFileChecker{}).Execute(t.Context(), params)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				assert.Nil(t, result)
				assertNoSentFiles(t)

				return
			}

			require.NoError(t, err)
			require.Len(t, result.SentFiles, 1)
			file := result.SentFiles[0]
			stored, err := os.ReadFile(file.Path)
			require.NoError(t, err)
			assert.Equal(t, tc.content, string(stored))
			assert.Equal(t, int64(len(tc.content)), file.Size)
			assert.Contains(t, result.Output, "Sent "+filepath.Base(file.Path)+" (")
			assert.Contains(t, file.Text, "📎 "+filepath.Base(file.Path)+" (")
			assert.Contains(t, file.Text, " → "+file.Path)
			assert.NotContains(t, filepath.Base(file.Path), "[")
			require.NoError(t, os.WriteFile(path, []byte("changed"), 0o600))
			stored, err = os.ReadFile(file.Path)
			require.NoError(t, err)
			assert.Equal(t, tc.content, string(stored))
		})
	}
}

func TestSendFile_ObeysThePolicy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "private.txt")
	require.NoError(t, os.WriteFile(path, []byte("private"), 0o600))
	access := sentFileAccess(t, dir, []sandboxpolicy.Rule{{Deny: path}})
	params, err := json.Marshal(sendFileParams{FilePath: path})
	require.NoError(t, err)
	result, err := newSendFileTool(dir, access, 7, 42, fakeSentFileChecker{}).Execute(
		t.Context(),
		params,
	)
	require.Error(t, err)
	assert.Nil(t, result)
	assertNoSentFiles(t)
}

func TestSendFile_RefusesARegisteredSecret(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	secret := "registered-credential-for-send-file-test"
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	require.NoError(t, os.WriteFile(path, []byte("prefix "+secret+" suffix"), 0o600))
	params, err := json.Marshal(sendFileParams{FilePath: path})
	require.NoError(t, err)
	result, err := newSendFileTool(dir, nil, 7, 42, fakeSentFileChecker{found: true}).Execute(t.Context(), params)
	require.ErrorContains(t, err, "contains a credential")
	assert.NotContains(t, err.Error(), secret)
	assert.Nil(t, result)
	assertNoSentFiles(t)
}

type fakeSentFileChecker struct {
	found   bool
	err     error
	inspect func(ctx context.Context, sessionID int64, content []byte)
}

func (c fakeSentFileChecker) SentFileHasSecret(ctx context.Context, sessionID int64, content []byte) (bool, error) {
	if c.inspect != nil {
		c.inspect(ctx, sessionID, content)
	}

	return c.found, c.err
}

func TestSendFile_ChecksUnlockedBytesBeforeKeepingTheCopy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	require.NoError(t, os.WriteFile(path, []byte("original report"), 0o600))
	checker := fakeSentFileChecker{inspect: func(_ context.Context, sessionID int64, content []byte) {
		assert.Equal(t, int64(42), sessionID)
		assert.Equal(t, "original report", string(content))
		assertNoSentFiles(t)
		entry, key := fileLocks.acquire(path)
		unlocked := entry.rw.TryLock()
		if unlocked {
			entry.rw.Unlock()
		}

		fileLocks.release(key)
		assert.True(t, unlocked, "the protocol check must run after releasing the read lock")
		require.NoError(t, os.WriteFile(path, []byte("later report"), 0o600))
	}}
	result, err := newSendFileTool(
		dir,
		nil,
		7,
		42,
		checker,
	).Execute(t.Context(), mustJSON(t, sendFileParams{FilePath: path}))
	require.NoError(t, err)
	require.Len(t, result.SentFiles, 1)
	content, err := os.ReadFile(result.SentFiles[0].Path)
	require.NoError(t, err)
	assert.Equal(t, "original report", string(content))
}

func TestSendFile_CheckFailureLeavesNoCopy(t *testing.T) {
	for _, failure := range []error{context.Canceled, context.DeadlineExceeded, errors.New("checker refused")} {
		t.Run(failure.Error(), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			dir := t.TempDir()
			path := filepath.Join(dir, "report.txt")
			require.NoError(t, os.WriteFile(path, []byte("the report"), 0o600))
			result, err := newSendFileTool(dir, nil, 7, 42, fakeSentFileChecker{err: failure}).Execute(
				t.Context(), mustJSON(t, sendFileParams{FilePath: path}),
			)
			require.ErrorIs(t, err, failure)
			assert.Equal(t, "check sent file: "+failure.Error(), err.Error())
			assert.Nil(t, result)
			assertNoSentFiles(t)
		})
	}
}

func TestBuildStack_OnlyRootsSendFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		root int64
		want bool
	}{
		{name: "implicit root", want: true},
		{name: "explicit root", root: 42, want: true},
		{name: "child", root: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stack, err := BuildStack(t.Context(), StackConfig{
				Tree:          disabledStackTree(t.TempDir()),
				SessionID:     42,
				RootSessionID: tc.root,
				Loader:        loader.New(),
				Todo:          todo.New(),
			})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, stack.Close()) })
			assert.Equal(t, tc.want, stack.Registry.Get("send_file") != nil)
		})
	}
}

func TestBatchToolPropagatesSentFiles(t *testing.T) {
	t.Parallel()

	for _, failingSibling := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failing sibling"}[failingSibling], func(t *testing.T) {
			t.Parallel()

			first := tool.SentFile{Path: "/copy/one", Size: 1, Text: "one"}
			second := tool.SentFile{Path: "/copy/two", Size: 2, Text: "two"}
			registry := tool.NewRegistry()
			registry.Register(
				&scriptedTool{
					id:     "first",
					result: &tool.Result{Output: "Sent one.", SentFiles: []tool.SentFile{first}},
				},
			)
			registry.Register(
				&scriptedTool{
					id:     "second",
					result: &tool.Result{Output: "Sent two.", SentFiles: []tool.SentFile{second}},
				},
			)
			calls := batchCalls("first", "second")
			if failingSibling {
				registry.Register(&scriptedTool{id: "broken", err: errors.New("failed sibling")})
				calls = batchCalls("first", "second", "broken")
			}

			result, err := NewBatchTool(registry).Execute(t.Context(), json.RawMessage(calls))
			require.NoError(t, err)
			assert.Equal(t, []tool.SentFile{first, second}, result.SentFiles)
			assert.Equal(t, failingSibling, result.IsError)
		})
	}
}

func assertNoSentFiles(t *testing.T) {
	t.Helper()
	project, err := coagenthome.ProcessProjectDir(7)
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(project, coagenthome.SentFilesDirName))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func sentFileAccess(t *testing.T, dir string, rules []sandboxpolicy.Rule) *safefile.Access {
	t.Helper()
	policy, err := sandboxpolicy.Compile(sandboxpolicy.Request{
		ProjectRoot:  dir,
		WorkDir:      dir,
		ProjectID:    7,
		ProjectRules: rules,
	})
	require.NoError(t, err)
	access, err := safefile.New(policy, dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	return access
}
