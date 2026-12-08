package builtin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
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
			result, err := (&sendFileTool{workDir: dir, projectID: 7, sessionID: 42}).Execute(t.Context(), params)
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
	result, err := (&sendFileTool{workDir: dir, access: access, projectID: 7, sessionID: 42}).Execute(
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
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	require.NoError(t, os.WriteFile(path, []byte("prefix "+secret+" suffix"), 0o600))
	params, err := json.Marshal(sendFileParams{FilePath: path})
	require.NoError(t, err)
	result, err := (&sendFileTool{workDir: dir, projectID: 7, sessionID: 42}).Execute(t.Context(), params)
	require.ErrorContains(t, err, "contains a credential")
	assert.NotContains(t, err.Error(), secret)
	assert.Nil(t, result)
	assertNoSentFiles(t)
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
				WorkDir: t.TempDir(), SessionID: 42, RootSessionID: tc.root, Loader: loader.New(), Todo: todo.New(),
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
		ProjectRoot: dir, WorkDir: dir, ProjectID: 7, ProjectRules: rules,
	})
	require.NoError(t, err)
	access, err := safefile.New(policy, dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	return access
}
