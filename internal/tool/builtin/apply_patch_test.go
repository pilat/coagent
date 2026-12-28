package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyPatchTool_CreateRelativeFile(t *testing.T) {
	workDir := t.TempDir()
	tool := newApplyPatchTool(workDir, nil)
	params := marshalApplyPatchParams(t, `--- /dev/null
+++ b/nested/new.txt
@@ -0,0 +1,1 @@
+created`)

	result, err := tool.Execute(context.Background(), params)

	require.NoError(t, err)
	assert.Contains(t, result.Output, "nested/new.txt")
	content, err := os.ReadFile(filepath.Join(workDir, "nested", "new.txt"))
	require.NoError(t, err)
	assert.Equal(t, "created", string(content))
}

func TestApplyPatchTool_UpdatesExistingFile(t *testing.T) {
	for name, test := range map[string]struct {
		file   string
		before string
		patch  string
		after  string
	}{
		"replace with final newline": {
			file:   "file.txt",
			before: "before\n",
			patch: `--- a/file.txt
+++ b/file.txt
@@ -1,1 +1,1 @@
-before
+after`,
			after: "after\n",
		},
		"insert without final newline": {
			file:   "tmp/patch-bug-repro.txt",
			before: "alpha\nbeta",
			patch: `--- a/tmp/patch-bug-repro.txt
+++ b/tmp/patch-bug-repro.txt
@@ -1,2 +1,3 @@
 alpha
+inserted line
 beta`,
			after: "alpha\ninserted line\nbeta",
		},
	} {
		t.Run(name, func(t *testing.T) {
			workDir := t.TempDir()
			path := filepath.Join(workDir, test.file)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(test.before), 0o644))
			tool := newApplyPatchTool(workDir, nil)
			result, err := tool.Execute(t.Context(), marshalApplyPatchParams(t, test.patch))
			require.NoError(t, err)
			require.NotNil(t, result)
			content, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, test.after, string(content))
		})
	}
}

func TestApplyPatchTool_MultipleFilesRemainSequential(t *testing.T) {
	workDir := t.TempDir()
	tool := newApplyPatchTool(workDir, nil)
	params := marshalApplyPatchParams(t, `--- /dev/null
+++ b/one.txt
@@ -0,0 +1,1 @@
+one
--- /dev/null
+++ b/two.txt
@@ -0,0 +1,1 @@
+two`)

	_, err := tool.Execute(context.Background(), params)

	require.NoError(t, err)
	one, err := os.ReadFile(filepath.Join(workDir, "one.txt"))
	require.NoError(t, err)
	two, err := os.ReadFile(filepath.Join(workDir, "two.txt"))
	require.NoError(t, err)
	assert.Equal(t, "one", string(one))
	assert.Equal(t, "two", string(two))
}

func TestApplyPatchTool_PlansAllFilesBeforeWriting(t *testing.T) {
	workDir := t.TempDir()
	first := filepath.Join(workDir, "first.txt")
	require.NoError(t, os.WriteFile(first, []byte("before\n"), 0o644))
	tool := newApplyPatchTool(workDir, nil)
	patch := "--- a/first.txt\n+++ b/first.txt\n@@ -1,1 +1,1 @@\n-before\n+after\n" +
		"--- a/second.txt\n+++ b/second.txt\n@@ -1,1 +1,1 @@\n-missing\n+new"

	result, err := tool.Execute(context.Background(), marshalApplyPatchParams(t, patch))

	require.Error(t, err)
	assert.Nil(t, result)
	content, readErr := os.ReadFile(first)
	require.NoError(t, readErr)
	assert.Equal(t, "before\n", string(content))
}

func TestApplyPatchTool_FailedWriteRestoresEarlierFiles(t *testing.T) {
	workDir := t.TempDir()
	existing := filepath.Join(workDir, "existing.txt")
	require.NoError(t, os.WriteFile(existing, []byte("before\n"), 0o644))
	// The second file takes the name that the third needs for its folder.
	patch := "--- a/existing.txt\n+++ b/existing.txt\n@@ -1,1 +1,1 @@\n-before\n+after\n" +
		"--- /dev/null\n+++ b/created\n@@ -0,0 +1,1 @@\n+created\n" +
		"--- /dev/null\n+++ b/created/nested.txt\n@@ -0,0 +1,1 @@\n+nested"

	result, err := newApplyPatchTool(workDir, nil).Execute(t.Context(), marshalApplyPatchParams(t, patch))

	require.ErrorContains(t, err, "apply patch to created/nested.txt: write file: create parent directories")
	assert.Nil(t, result)
	for path, want := range map[string]string{
		existing:                          "before\n",
		filepath.Join(workDir, "created"): "created",
	} {
		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, want, string(content))
	}
}

func TestApplyPatchTool_RejectsEmptyAndMalformedPatch(t *testing.T) {
	tool := newApplyPatchTool(t.TempDir(), nil)

	for name, patch := range map[string]string{
		"empty":     "",
		"malformed": "not a unified patch",
	} {
		t.Run(name, func(t *testing.T) {
			params := marshalApplyPatchParams(t, patch)
			result, err := tool.Execute(context.Background(), params)

			require.Error(t, err)
			assert.Nil(t, result)
		})
	}
}

func marshalApplyPatchParams(t *testing.T, patch string) json.RawMessage {
	t.Helper()

	params, err := json.Marshal(applyPatchParams{Patch: patch})
	require.NoError(t, err, "marshal patch %q", patch)

	return params
}
