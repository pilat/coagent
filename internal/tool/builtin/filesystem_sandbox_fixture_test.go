//go:build linux

package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

type nativeToolSandbox struct {
	stack      *Stack
	workDir    string
	configured string
	denied     string
}

func newNativeToolSandbox(t *testing.T) nativeToolSandbox {
	t.Helper()
	t.Setenv("HOME", t.TempDir())

	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not installed")
	}

	base, err := os.MkdirTemp(".", ".coagent-tool-sandbox-test-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(base)) })
	base, err = filepath.Abs(base)
	require.NoError(t, err)

	require.False(t, testPathWithin(base, os.TempDir()), "denied fixture is under implicit temp root")
	if cacheDir, err := os.UserCacheDir(); err == nil {
		require.False(t, testPathWithin(base, cacheDir), "denied fixture is under implicit cache root")
	}

	workDir := filepath.Join(base, "workspace")
	configured := filepath.Join(base, "configured")
	denied := filepath.Join(base, "denied")
	require.NoError(t, os.Mkdir(workDir, 0o755))
	require.NoError(t, os.Mkdir(configured, 0o755))
	require.NoError(t, os.Mkdir(denied, 0o755))

	for name, path := range map[string]string{
		"workspace":       workDir,
		"configured root": configured,
		"denied fixture":  denied,
	} {
		require.False(t, testPathWithin(path, os.TempDir()), name+" is under implicit temp root")
		if cacheDir, err := os.UserCacheDir(); err == nil {
			require.False(t, testPathWithin(path, cacheDir), name+" is under implicit cache root")
		}
	}

	unified := &config.UnifiedConfig{}
	unified.Sandbox.Enabled = true
	unified.Sandbox.Rules = []sandboxpolicy.Rule{{
		Allow: configured,
		Mode:  sandboxpolicy.ModeReadWrite,
	}}
	stack, err := BuildStack(context.Background(), StackConfig{
		Tree:   configuredStackTree(t, workDir, "", unified),
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })

	return nativeToolSandbox{
		stack:      stack,
		workDir:    workDir,
		configured: configured,
		denied:     denied,
	}
}

func executeToolMutation(t *testing.T, impl tool.Tool, path string) error {
	t.Helper()

	switch impl.ID() {
	case "write":
		_, err := impl.Execute(context.Background(), marshalToolParams(t, writeParams{
			FilePath: path,
			Content:  "after",
		}))
		return err
	case "edit":
		_, err := impl.Execute(context.Background(), marshalToolParams(t, editParams{
			FilePath:  path,
			OldString: "before",
			NewString: "after",
		}))
		return err
	case "apply_patch":
		patch := fmt.Sprintf("--- %s\n+++ %s\n@@ -1,1 +1,1 @@\n-before\n+after", path, path)
		_, err := impl.Execute(context.Background(), marshalApplyPatchParams(t, patch))
		return err
	default:
		t.Fatalf("unsupported mutation tool %q", impl.ID())
		return nil
	}
}

func executeToolCreation(t *testing.T, impl tool.Tool, path string) error {
	t.Helper()

	if impl.ID() == "write" {
		_, err := impl.Execute(context.Background(), marshalToolParams(t, writeParams{
			FilePath: path,
			Content:  "created",
		}))
		return err
	}

	patch := fmt.Sprintf("--- /dev/null\n+++ %s\n@@ -0,0 +1,1 @@\n+created", path)
	_, err := impl.Execute(context.Background(), marshalApplyPatchParams(t, patch))

	return err
}

func marshalToolParams(t *testing.T, params any) json.RawMessage {
	t.Helper()

	data, err := json.Marshal(params)
	require.NoError(t, err)

	return data
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func assertTestFileContent(t *testing.T, path, want string) {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, want, string(content))
}

func testPathWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func assertProcessOutputReadable(t *testing.T, stack *Stack, path, workDir string) {
	t.Helper()
	for _, toolID := range []string{"read", "tail"} {
		result, err := stack.Registry.Get(toolID).Execute(t.Context(), marshalToolParams(t, readParams{FilePath: path}))
		require.NoError(t, err, toolID)
		assert.Contains(t, result.Output, "process-output", toolID)
	}
	cmd, err := stack.runner.BashCommand(t.Context(), "cat "+quoteShell(path), workDir)
	require.NoError(t, err)
	output, err := cmd.CombinedOutput()
	procexec.CloseExtraFiles(cmd)
	require.NoError(t, err, string(output))
	assert.Contains(t, string(output), "process-output")

	_, err = stack.access.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600)
	require.Error(t, err)
	cmd, err = stack.runner.BashCommand(t.Context(), "printf changed > "+quoteShell(path), workDir)
	require.NoError(t, err)
	output, err = cmd.CombinedOutput()
	procexec.CloseExtraFiles(cmd)
	require.Error(t, err, string(output))
	assertTestFileContent(t, path, "process-output\n")
}
