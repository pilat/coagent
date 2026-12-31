package environment

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

const commandProbeHold = "COMMAND_PROBE_HOLD"

type commandRun struct {
	stdout, stderr bytes.Buffer
	status         int
	err            error
	done           chan struct{}
}

func TestRunCommand_ReturnsStatusAndStreams(t *testing.T) {
	f := newBoxFixture(t)
	for _, tc := range []struct {
		name, script, stdout, stderr string
		status                       int
	}{
		{
			name: "success", script: `printf '%s' "$COAGENT_INPUT"; pwd >&2`,
			stdout: "the input", stderr: f.folder + "\n",
		},
		{name: "failure", script: `printf out; printf err >&2; exit 7`, stdout: "out", stderr: "err", status: 7},
		{name: "no output", script: `exit 125`, status: 125},
		{name: "binary", script: `printf '\000a\000'`, stdout: "\x00a\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := f.command(t.Context(), f.tree(), Command{
				Script: tc.script, Environment: map[string]string{"COAGENT_INPUT": "the input"},
			})
			run.wait(t)
			require.NoError(t, run.err)
			assert.Equal(t, tc.status, run.status)
			assert.Equal(t, tc.stdout, run.stdout.String())
			assert.Equal(t, tc.stderr, run.stderr.String())
		})
	}
	assert.Equal(t, 0, f.box.inside)
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
}

func TestRunCommand_ArgumentsHoldNoData(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "forbidden-token", commandToken())
	tree := f.tree()
	tree.VirtualKeys = map[string]string{"EXAMPLE_CRED": "coagent-virtual-example"}
	run := f.command(t.Context(), tree, Command{
		Script:      `test "$EXAMPLE_CRED" = coagent-virtual-example # script-canary`,
		Environment: map[string]string{"COAGENT_CANARY": "value-canary"},
	})
	run.wait(t)
	require.NoError(t, run.err)
	require.Equal(t, 0, run.status)
	var entered []string
	for _, call := range f.calls(t, "exec") {
		if call[1] == "--interactive" {
			entered = call
		}
	}
	require.NotEmpty(t, entered)
	relay := entered[len(entered)-1]
	mark, found := strings.CutPrefix(entered[4], "--env="+treeMark+"=")
	require.True(t, found)
	expected := f.box.entryCommand(CommandMode, mark, relay, tree.VirtualKeys)
	assert.Equal(t, expected, entered)
	assert.Equal(
		t,
		[]string{"/run/coagent/coagent", CommandMode, "/run/coagent/egress.sock", relay},
		entered[len(entered)-4:],
	)
	calls, err := os.ReadFile(filepath.Join(f.state, "calls"))
	require.NoError(t, err)
	for _, hidden := range []string{"script-canary", "COAGENT_CANARY", "value-canary", commandToken(), "agent.sock"} {
		assert.NotContains(t, string(calls), hidden)
	}
	checks, err := os.ReadFile(filepath.Join(f.state, "environment-checks"))
	require.NoError(t, err)
	for line := range strings.Lines(string(checks)) {
		var result struct{ Exposed bool }
		require.NoError(t, json.Unmarshal([]byte(line), &result))
		assert.False(t, result.Exposed)
	}
}

func TestRunCommand_CancelEndsTheTreeAndNothingElse(t *testing.T) {
	f := newBoxFixture(t)
	neighbour := f.start(t, "sleep 300")
	boxStarted(t, neighbour)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	child := filepath.Join(f.folder, "child")
	run := f.command(ctx, f.tree(), Command{
		Script: "printf before; setsid sh -c 'echo $$ > child.new; mv child.new child; exec sleep 300' & wait",
	})
	require.Eventually(t, func() bool {
		_, err := os.Stat(child)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	f.marker(t, "fail-end", "1")
	cancel()
	f.waitCall(t, "exec", "end_tree")
	select {
	case <-run.done:
		t.Fatal("the call returned after a failed search for its processes")
	default:
	}
	run.wait(t)
	require.ErrorIs(t, run.err, context.Canceled)
	assert.Equal(t, "before", run.stdout.String())
	commandGone(t, child)
	select {
	case <-neighbour.Done():
		t.Fatal("ending a command ended an agent")
	default:
	}
	assert.Zero(t, f.count(t, "stop"))
}

func TestRunCommand_EndsWhatItLeftBehind(t *testing.T) {
	f := newBoxFixture(t)
	neighbour := f.start(t, "sleep 300")
	boxStarted(t, neighbour)
	run := f.command(t.Context(), f.tree(), Command{
		Script: "setsid sleep 300 >/dev/null 2>&1 & echo $! > child",
	})
	run.wait(t)
	require.NoError(t, run.err)
	commandGone(t, filepath.Join(f.folder, "child"))
}

func TestRunCommand_CancelEndsThePreparation(t *testing.T) {
	f := newBoxFixture(t)
	held := f.marker(t, "hold-create", "")
	t.Cleanup(func() { _ = os.Remove(held) })
	ctx, cancel := context.WithCancel(t.Context())
	run := f.command(ctx, f.tree(), Command{Script: "touch ran"})
	f.waitCall(t, "create", "")
	cancel()
	run.wait(t)
	require.ErrorIs(t, run.err, context.Canceled)
	assert.NoFileExists(t, filepath.Join(f.folder, "ran"))
}

func TestRunCommand_AnEndThatWasNotItsOwnIsAnError(t *testing.T) {
	f := newBoxFixture(t)
	t.Cleanup(func() { assert.NoError(t, f.box.docker.stop(t.Context(), f.box.containerID)) })
	run := f.command(t.Context(), f.tree(), Command{
		Script: "setsid sleep 300 >/dev/null 2>&1 & echo $! > child; printf part; echo last words >&2; kill -9 $PPID",
	})
	run.wait(t)
	require.ErrorContains(t, run.err, "command process: exit status 137: last words")
	assert.Equal(t, "part", run.stdout.String())
	assert.Equal(t, "last words\n", run.stderr.String())
	commandGone(t, filepath.Join(f.folder, "child"))
}

func TestRunCommand_DockerFailures(t *testing.T) {
	t.Run("engine", func(t *testing.T) {
		f := newBoxFixture(t)
		f.marker(t, "fail-ps", "engine is away")
		run := f.command(t.Context(), f.tree(), Command{Script: "touch ran"})
		run.wait(t)
		require.ErrorContains(t, run.err, "sessions run in Docker, and it cannot be used")
		require.ErrorContains(t, run.err, "engine is away")
	})
	t.Run("container", func(t *testing.T) {
		f := newBoxFixture(t)
		held := f.marker(t, "hold-exec", "")
		run := f.command(t.Context(), f.tree(), Command{Script: "touch ran"})
		f.waitCall(t, "exec", CommandMode)
		f.docker(t, "stop", "-t", "0", f.box.name)
		require.NoError(t, os.Remove(held))
		run.wait(t)
		require.ErrorContains(t, run.err, "command ended before readiness")
		require.ErrorContains(t, run.err, "container is not running")
		assert.NoFileExists(t, filepath.Join(f.folder, "ran"))
	})
	t.Run("another generation", func(t *testing.T) {
		f := newBoxFixture(t)
		held := f.marker(t, "hold-exec", "")
		run := f.command(t.Context(), f.tree(), Command{Script: "touch ran"})
		f.waitCall(t, "exec", CommandMode)
		f.docker(t, "stop", "-t", "0", f.box.name)
		f.docker(t, "start", f.box.name)
		require.NoError(t, os.Remove(held))
		run.wait(t)
		require.ErrorContains(t, run.err, "box changed before its command was admitted")
		assert.NoFileExists(t, filepath.Join(f.folder, "ran"))
	})
}

func TestRunCommand_RefusalsReachNoContainer(t *testing.T) {
	f := newBoxFixture(t)
	before := f.count(t, "create")
	var output bytes.Buffer
	_, err := f.service.RunCommand(t.Context(), f.tree(), commandToken(), Command{Program: "sh"}, &output, &output)
	require.ErrorContains(t, err, "is not one of")
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	run := f.command(t.Context(), f.tree(), Command{Script: "true"})
	run.wait(t)
	require.ErrorIs(t, run.err, ErrFolderMissing)
	assert.Equal(t, before, f.count(t, "create"))
}

func TestRunCommand_AFrozenEntryFreesTheTurn(t *testing.T) {
	f := newBoxFixture(t)
	neighbour := f.start(t, "sleep 300")
	boxStarted(t, neighbour)
	f.box.entryTimeout = 300 * time.Millisecond
	tree := f.tree()
	tree.VirtualKeys = map[string]string{commandProbeHold: "1"}
	run := f.command(t.Context(), tree, Command{Script: "touch ran # " + strings.Repeat("x", 1<<20)})
	run.wait(t)
	require.ErrorContains(t, run.err, "send command input")
	assert.NoFileExists(t, filepath.Join(f.folder, "ran"))
	f.box.entryTimeout = dockerTimeout
	next := f.start(t, "sleep 300")
	boxStarted(t, next)
}

func TestRunCommand_DoesNotWorkInAReplacedFolder(t *testing.T) {
	f := newBoxFixture(t)
	neighbour := f.start(t, "sleep 300")
	boxStarted(t, neighbour)
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	require.NoError(t, os.Mkdir(f.folder, 0o700))
	run := f.command(t.Context(), f.tree(), Command{Script: "touch ran"})
	run.wait(t)
	require.ErrorContains(t, run.err, "the project's folder was replaced")
	neighbour.Kill()
	boxDone(t, neighbour)
	run = f.command(t.Context(), f.tree(), Command{Script: "touch ran"})
	run.wait(t)
	require.NoError(t, run.err)
	assert.FileExists(t, filepath.Join(f.folder, "ran"))
}

func commandToken() string { return strings.Repeat("k", commandTokenLength) }

func (f *boxFixture) command(ctx context.Context, tree sessionwire.Tree, command Command) *commandRun {
	run := &commandRun{done: make(chan struct{})}
	command.Program = "bash"
	go func() {
		defer close(run.done)
		run.status, run.err = f.service.RunCommand(ctx, tree, commandToken(), command, &run.stdout, &run.stderr)
	}()
	return run
}

func (r *commandRun) wait(t *testing.T) {
	t.Helper()
	select {
	case <-r.done:
	case <-time.After(20 * time.Second):
		t.Fatal("command did not return")
	}
}

func commandGone(t *testing.T, pidFile string) {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	status, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(string(data)), "status"))
	assert.True(t, os.IsNotExist(err) || strings.Contains(string(status), "State:\tZ"), "a process survived the call")
}
