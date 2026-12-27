package shellenv

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const activatedSnapshot = `shopt -s expand_aliases
greet ()
{
    printf 'hello %s' "$1"
}
alias shout='printf alias'
declare -x COAGENT_MARK="it's active"
declare -x COAGENT_OVERRIDE="snapshot"
`

func TestShellCommand_RunsWithTheSnapshotInTheWorkDir(t *testing.T) {
	provider := snapshotProvider(t, activatedSnapshot)
	workDir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("COAGENT_INHERITED", "from the agent")

	tests := map[string]struct {
		command string
		want    string
	}{
		"work directory":        {command: "pwd", want: workDir + "\n"},
		"exported variable":     {command: `printf '%s' "$COAGENT_MARK"`, want: "it's active"},
		"variable to a child":   {command: `sh -c 'printf "%s" "$COAGENT_MARK"'`, want: "it's active"},
		"function":              {command: "greet 'a b'", want: "hello a b"},
		"alias on a later line": {command: ":\nshout", want: "alias"},
		"agent environment":     {command: `printf '%s' "$COAGENT_INHERITED"`, want: "from the agent"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			output, err := provider.ShellCommand(t.Context(), tt.command, workDir).CombinedOutput()
			require.NoError(t, err, string(output))
			assert.Equal(t, tt.want, string(output))
		})
	}
}

func TestShellCommand_KeepsTheExitCode(t *testing.T) {
	for name, provider := range map[string]*provider{
		"with snapshot":    snapshotProvider(t, activatedSnapshot),
		"without snapshot": {},
	} {
		t.Run(name, func(t *testing.T) {
			err := provider.ShellCommand(t.Context(), "false; exit 7", t.TempDir()).Run()
			exit, ok := errors.AsType[*exec.ExitError](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, 7, exit.ExitCode())
		})
	}
}

func TestShellCommand_WithoutASnapshotRunsPlainBash(t *testing.T) {
	failing := fakeProvider(t)
	failing.captureFn = func(context.Context, string) ([]byte, error) { return nil, errors.New("boom") }

	for name, provider := range map[string]*provider{"unsupported shell": {}, "capture failed": failing} {
		t.Run(name, func(t *testing.T) {
			workDir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)

			cmd := provider.ShellCommand(t.Context(), "pwd", workDir)
			assert.Equal(t, []string{"bash", "-c", "pwd"}, cmd.Args)

			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
			assert.Equal(t, workDir+"\n", string(output))
		})
	}
}

func TestWrapExec_ProgramGetsTheActivatedEnvironment(t *testing.T) {
	provider := snapshotProvider(t, activatedSnapshot)
	workDir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	cmd, err := provider.WrapExec(
		t.Context(),
		workDir,
		[]string{"sh", "-c", `printf '%s|%s|%s|%s' "$PWD" "$COAGENT_MARK" "$COAGENT_OVERRIDE" "$1"`, "server", "a 'b"},
		[]string{"COAGENT_OVERRIDE=server"},
	)
	require.NoError(t, err)

	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, workDir+"|it's active|server|a 'b", string(output))
}

// snapshotProvider keeps its snapshots under a path that needs shell quoting.
func snapshotProvider(t *testing.T, snapshot string) *provider {
	t.Helper()

	p := fakeProvider(t)
	p.captureFn = func(context.Context, string) ([]byte, error) { return []byte(snapshot), nil }
	p.instanceID = "it's a cache"
	p.cacheDir = ""
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))

	return p
}
