package builtin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/bashsandbox"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/tool"
)

func TestBashTextsNameTheInTurnWaitLimit(t *testing.T) {
	seconds := int(tool.InTurnWaitLimit / time.Second)
	millis := tool.InTurnWaitLimit.Milliseconds()
	description := bashDescription + backgroundDescriptionSuffix

	assert.Contains(t, description, fmt.Sprintf("stays in the foreground for %d seconds", seconds))
	assert.Contains(t, description, fmt.Sprintf("without the %d-second wait", seconds))
	assert.Contains(t, description, fmt.Sprintf("a deadline below %d expires in the foreground", millis))
	assert.Contains(t, string((&bashTool{}).Parameters()), fmt.Sprintf("below %d expires in the foreground", millis))
	assert.Contains(t, (&bashTool{}).backgroundedResult(backgroundprocess.Process{}, true).Output,
		fmt.Sprintf("still running after %d seconds", seconds))
}

func TestBashPolicy_DirectProjectCat(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a b.go"), []byte("package a\n"), 0o600))
	access, err := safefile.New(sandboxpolicy.Policy{}, root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	for _, command := range []string{`cat a.go`, `cat 'a b.go'`, `"cat" a.go`, `ca't' a.go`, "cat a.go # note"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			targets, rejected := directProjectCatTargets(command, access)
			require.True(t, rejected)
			require.NotEmpty(t, targets)
		})
	}

	for _, command := range []string{`cat`, `cat -`, `cat -- a.go`, `cat "$FILE"`, `cat a.go > out`, `cat a.go | wc -l`, `(cat a.go)`, `cat a.go &`, `cat a.go;`, "cat a.go\necho x", `cat missing`} {
		t.Run("pass_"+command, func(t *testing.T) {
			t.Parallel()
			_, rejected := directProjectCatTargets(command, access)
			assert.False(t, rejected)
		})
	}
}

func TestBashTool_DirectCatPolicyRunsBeforeProcessAdmission(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600))
	access, err := safefile.New(sandboxpolicy.Policy{}, root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })
	runner := &bashRunnerStub{}
	bash := newBashToolWithAccess(root, runner, nil, "project-1", 1, 1, access, nil)

	params, _ := json.Marshal(bashParams{Command: "cat a.go"})
	result, err := bash.Execute(context.Background(), params)
	require.NoError(t, err)
	assert.True(t, result.IsError)
	canonicalPath, err := filepath.EvalSymlinks(filepath.Join(root, "a.go"))
	require.NoError(t, err)
	assert.Contains(t, result.Output, `read {"file_path":"`+canonicalPath+`"}`)
	assert.Empty(t, runner.command, "policy rejection must happen before shell construction")

	params, _ = json.Marshal(bashParams{Command: "cat a.go", WorkDir: root, Timeout: 5000})
	result, err = bash.Execute(context.Background(), params)
	require.NoError(t, err)
	assert.Equal(t, "package a", result.Output)
}

type bashRunnerStub struct {
	command string
	workDir string
	args    []string
	err     error
	roots   []string
}

func TestBackgroundToolDescriptionsPreventPollingAndDuplicateVerification(t *testing.T) {
	description := bashDescription + backgroundDescriptionSuffix
	assert.Contains(t, strings.ToLower(description), "do not poll")
	assert.Contains(t, description, "end the response")
	assert.Contains(t, description, "Overlapping builds, test suites, or verification commands")
	assert.Contains(t, tailDescription, "deliberate output inspection")
	assert.Contains(t, tailDescription, "final results arrive automatically")
}

func (r *bashRunnerStub) Command(ctx context.Context, request procexec.Request) (*exec.Cmd, error) {
	r.command = request.Args[1]
	r.workDir = request.WorkDir
	r.args = append([]string(nil), request.Args[2:]...)
	if r.err != nil {
		return nil, r.err
	}

	cmd := exec.CommandContext(ctx, request.Path, request.Args...)
	cmd.Dir = request.WorkDir

	return cmd, nil
}

func (r *bashRunnerStub) BashCommand(ctx context.Context, command, workDir string, args ...string) (*exec.Cmd, error) {
	return r.Command(
		ctx,
		procexec.Request{Path: "bash", Args: append([]string{"-c", command}, args...), WorkDir: workDir},
	)
}

// ShellCommand mirrors Command: the bash tool calls this path, and tests assert
// on the recorded command/workDir.
func (r *bashRunnerStub) ShellCommand(ctx context.Context, command, workDir string) (*exec.Cmd, error) {
	return r.BashCommand(ctx, command, workDir)
}

func (r *bashRunnerStub) WritableRoots() []string          { return r.roots }
func (r *bashRunnerStub) ProjectRoot() string              { return "" }
func (r *bashRunnerStub) PolicyKey() string                { return "stub" }
func (r *bashRunnerStub) ReadScope() bashsandbox.ReadScope { return bashsandbox.HostReadable }
func (r *bashRunnerStub) AllowsRead(string) bool           { return true }

// newTestProcessService builds a real background-process service over a
// migrated temp SQLite database. It returns the service and a cleanup.
func newTestProcessService(t *testing.T) (backgroundprocess.Service, int64) {
	t.Helper()

	service, _ := newTestProcessServiceAt(t, t.TempDir())

	return service, 1
}

func newTestProcessServiceAt(t *testing.T, outputDir string) (backgroundprocess.Service, *sql.DB) {
	t.Helper()

	ctx := context.Background()

	db, err := migrate.OpenDB(ctx, filepath.Join(t.TempDir(), "bg.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx,
		`INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (id, project_id, model, agent_type)
		VALUES (1, 1, 'm', 'build')`)
	require.NoError(t, err)

	service := backgroundprocess.NewService(
		backgroundprocess.NewStore(db, sessionstore.NewStore(db)),
		backgroundprocess.Options{OutputDir: outputDir},
	)
	t.Cleanup(func() {
		_, _ = service.CancelAll(context.Background(), backgroundprocess.IntentSessionKilled)
	})

	return service, db
}

func newTestBashTool(t *testing.T) (*bashTool, backgroundprocess.Service) {
	t.Helper()

	service, sessionID := newTestProcessService(t)

	return newBashToolWithAccess(
		t.TempDir(),
		&bashRunnerStub{},
		service,
		"project-1",
		sessionID,
		sessionID,
		nil,
		nil,
	), service
}

// newTestBashToolRunner builds a bash tool over a caller-supplied sandbox
// runner and a real process service.
func newTestBashToolRunner(t *testing.T, workDir string, runner bashsandbox.Runner) *bashTool {
	t.Helper()

	service, sessionID := newTestProcessService(t)

	return newBashToolWithAccess(workDir, runner, service, "project-1", sessionID, sessionID, nil, nil)
}

func TestBashTool_Execute(t *testing.T) {
	ctx := tool.WithCallID(context.Background(), "call_test")
	bash, _ := newTestBashTool(t)

	t.Run("simple command", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "echo hello"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Contains(t, result.Output, "hello")
		assert.Equal(t, 0, result.Metadata["exitCode"])
		assert.False(t, result.IsError)
	})

	t.Run("command with pipes", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "echo 'hello world' | grep hello"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Contains(t, result.Output, "hello world")
	})

	t.Run("combined stream carries stderr", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "echo error >&2"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Contains(t, result.Output, "error")
	})

	t.Run("failing command is a typed error", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "exit 1"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.True(t, result.IsError, "foreground nonzero exit must set IsError")
		assert.Equal(t, 1, result.Metadata[metaKeyExitCode])
	})

	t.Run("custom working directory", func(t *testing.T) {
		subDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(subDir, "test.txt"), []byte("content"), 0o644))

		params, _ := json.Marshal(bashParams{Command: "ls", WorkDir: subDir})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Contains(t, result.Output, "test.txt")
	})

	t.Run("short deadline times out in foreground as an error", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "sleep 5", Timeout: 100})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.True(t, result.IsError)
		assert.Equal(t, true, result.Metadata[metaKeyTimedOut])
		assert.Contains(t, result.Output, "timed out")
	})

	t.Run("short deadline ignores explicit background request", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "sleep 5", Timeout: 100, Background: true})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.True(t, result.IsError)
		assert.Equal(t, true, result.Metadata[metaKeyTimedOut])
		assert.NotContains(t, result.Output, "runs in the background")
	})

	t.Run("empty command", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: ""})
		_, err := bash.Execute(ctx, params)
		require.Error(t, err)
	})

	t.Run("no output", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "true"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Equal(t, "(no output)", result.Output)
	})

	t.Run("environment variables", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "echo $HOME"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.NotEqual(t, "$HOME", result.Output)
		assert.NotEmpty(t, result.Output)
	})

	t.Run("candidate file removed on inline completion", func(t *testing.T) {
		params, _ := json.Marshal(bashParams{Command: "echo ephemeral"})
		result, err := bash.Execute(ctx, params)
		require.NoError(t, err)

		assert.Contains(t, result.Output, "ephemeral")
		assert.NotContains(t, result.Output, "Output file:", "an inline result never advertises a path")
	})
}

func TestBashTool_ImmediateBackground(t *testing.T) {
	ctx := tool.WithCallID(context.Background(), "call_test")
	bash, _ := newTestBashTool(t)

	params, _ := json.Marshal(bashParams{Command: "sleep 30", Background: true})
	result, err := bash.Execute(ctx, params)
	require.NoError(t, err)

	assert.Contains(t, result.Output, "do not poll")
	assert.Contains(t, result.Output, "end the response")
	assert.Contains(t, result.Output, "deliberate output inspection")
	assert.Contains(t, result.Output, "overlapping command")
	assert.Contains(t, result.Output, "Background execution was requested")
	assert.Contains(t, result.Output, "Background process ID (not an operating-system PID): bgp_")
	assert.Contains(t, result.Output, "cancel_process using this background process ID")
	assert.Contains(t, result.Output, "Output file:")

	processID, _ := result.Metadata[metaKeyProcessID].(string)
	require.NotEmpty(t, processID)
}

func TestBashTool_AutomaticPromotion(t *testing.T) {
	ctx := tool.WithCallID(context.Background(), "call_test")
	bash, _ := newTestBashTool(t)

	start := time.Now()

	params, _ := json.Marshal(bashParams{Command: "sleep 30"})
	result, err := bash.Execute(ctx, params)
	require.NoError(t, err)

	assert.GreaterOrEqual(t, time.Since(start), 9*time.Second, "promotion waits the grace period")
	assert.Contains(t, result.Output, "do not poll")
	assert.Contains(t, strings.ToLower(result.Output), "do not poll")
	assert.Contains(t, result.Output, "end the response")
	assert.Contains(t, result.Output, "still running after 10 seconds")
	assert.Contains(t, result.Output, "moved to the background")

	processID, _ := result.Metadata[metaKeyProcessID].(string)
	require.NotEmpty(t, processID)

	// Cleanup: the service owns the process; cancel via tree intent.
	_, _ = bash.process.CancelTree(context.Background(), 1, backgroundprocess.IntentSessionKilled)
}

func TestBashTool_CancelForeground(t *testing.T) {
	for _, timeout := range []int{0, 9000} {
		t.Run(fmt.Sprintf("timeout_%d", timeout), func(t *testing.T) {
			bash, service := newTestBashTool(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			params, err := json.Marshal(bashParams{Command: "sleep 30", Timeout: timeout})
			require.NoError(t, err)
			done := make(chan tool.Report, 1)
			go func() {
				done <- tool.Schedule(ctx, []tool.Call{{Tool: bash, Name: "bash", ID: "cancel-foreground", Arguments: params}})
			}()
			var process backgroundprocess.Process
			require.Eventually(t, func() bool {
				running, loadErr := service.Store().ListRunning(ctx)
				if loadErr != nil || len(running) != 1 {
					return false
				}
				process = running[0]
				return true
			}, time.Second, 10*time.Millisecond)
			cancel()
			select {
			case report := <-done:
				require.Len(t, report.Results, 1)
				assert.Equal(t, tool.OutcomeCancelled, report.Results[0].Outcome)
				assert.Nil(t, report.Results[0].Result)
				require.ErrorIs(t, report.Results[0].Err, context.Canceled)
			case <-time.After(time.Second):
				t.Fatal("foreground bash did not return promptly after cancellation")
			}
			final, err := service.Store().GetProcess(context.Background(), process.ID)
			require.NoError(t, err)
			assert.Equal(t, backgroundprocess.StateCancelled, final.State)
			assert.Equal(t, backgroundprocess.IntentSessionStopped, final.HostIntent)
			assert.Nil(t, final.AdvertisedAt)
			_, err = os.Stat(process.OutputPath)
			assert.True(t, os.IsNotExist(err), "candidate output removed")
			result, err := bash.Execute(tool.WithCallID(context.Background(), "next-candidate"),
				json.RawMessage(`{"command":"printf next"}`))
			require.NoError(t, err)
			assert.Equal(t, "next", result.Output, "foreground candidate slot released")
		})
	}
}

func TestBashTool_ProcessSlotLimitRedirectsToBackgroundWait(t *testing.T) {
	bash, _ := newTestBashTool(t)
	params, _ := json.Marshal(bashParams{Command: "sleep 30", Background: true})

	for i := range backgroundprocess.BackgroundProcessLimit {
		ctx := tool.WithCallID(context.Background(), fmt.Sprintf("slot-%d", i))
		_, err := bash.Execute(ctx, params)
		require.NoError(t, err)
	}

	ctx := tool.WithCallID(context.Background(), "slot-overflow")
	_, err := bash.Execute(ctx, params)
	require.ErrorIs(t, err, backgroundprocess.ErrSlotLimit)
	require.ErrorContains(t, err, "do not retry with another command")
	require.ErrorContains(t, err, "cancel_process and its bgp_... ID")
	require.ErrorContains(t, err, "end the response")
}

func TestBashTool_ForegroundRunsAtBackgroundCapacity(t *testing.T) {
	bash, _ := newTestBashTool(t)
	background, _ := json.Marshal(bashParams{Command: "sleep 30", Background: true})

	for i := range backgroundprocess.BackgroundProcessLimit {
		ctx := tool.WithCallID(context.Background(), fmt.Sprintf("background-%d", i))
		_, err := bash.Execute(ctx, background)
		require.NoError(t, err)
	}

	foreground, _ := json.Marshal(bashParams{Command: "printf foreground", Timeout: 5000})
	result, err := bash.Execute(tool.WithCallID(context.Background(), "foreground"), foreground)
	require.NoError(t, err)
	assert.Equal(t, "foreground", result.Output)
}

func TestBashTool_FailedAutomaticPromotionWaitsForForegroundResult(t *testing.T) {
	bash, _ := newTestBashTool(t)
	background, _ := json.Marshal(bashParams{Command: "sleep 30", Background: true})
	for i := range backgroundprocess.BackgroundProcessLimit {
		ctx := tool.WithCallID(context.Background(), fmt.Sprintf("occupied-%d", i))
		_, err := bash.Execute(ctx, background)
		require.NoError(t, err)
	}

	command, _ := json.Marshal(bashParams{Command: "sleep 11; printf completed-inline", Timeout: 15000})
	result, err := bash.Execute(tool.WithCallID(context.Background(), "candidate"), command)
	require.NoError(t, err)
	assert.Equal(t, "completed-inline", result.Output)
	assert.NotContains(t, result.Output, "Background process ID")
}

func TestBashTool_Metadata(t *testing.T) {
	bash, _ := newTestBashTool(t)

	if bash.ID() != "bash" {
		t.Errorf("ID should be 'bash', got %s", bash.ID())
	}

	desc := bash.Description()
	if !strings.Contains(desc, "bash") {
		t.Error("Description should mention bash")
	}

	params := bash.Parameters()
	var schema map[string]any
	if err := json.Unmarshal(params, &schema); err != nil {
		t.Fatalf("Parameters should be valid JSON: %v", err)
	}
}

func TestBashTool_DelegatesCommandConstruction(t *testing.T) {
	ctx := tool.WithCallID(context.Background(), "call_test")
	service, sessionID := newTestProcessService(t)
	runner := &bashRunnerStub{}
	workDir := t.TempDir()
	bash := newBashToolWithAccess(workDir, runner, service, "project-1", sessionID, sessionID, nil, nil)

	params, err := json.Marshal(bashParams{Command: "printf delegated"})
	require.NoError(t, err)

	result, err := bash.Execute(ctx, params)
	require.NoError(t, err)
	assert.Equal(t, "delegated", result.Output)
	assert.Equal(t, "printf delegated", runner.command)
}

func TestBashTool_CommandConstructionError(t *testing.T) {
	service, sessionID := newTestProcessService(t)
	runnerErr := errors.New("sandbox unavailable")
	bash := newBashToolWithAccess(
		t.TempDir(),
		&bashRunnerStub{err: runnerErr},
		service,
		"project-1",
		sessionID,
		sessionID,
		nil,
		nil,
	)

	params, err := json.Marshal(bashParams{Command: "true"})
	require.NoError(t, err)

	result, err := bash.Execute(context.Background(), params)
	require.ErrorIs(t, err, runnerErr)
	assert.Nil(t, result)
}

func TestProcessDeadlineResolution(t *testing.T) {
	tests := []struct {
		name string
		ms   int
		want time.Duration
	}{
		{name: "omitted selects the default", ms: 0, want: defaultProcessDeadline},
		{name: "negative selects the default", ms: -1, want: defaultProcessDeadline},
		{name: "in-range is honoured", ms: 45000, want: 45 * time.Second},
		{name: "exactly the cap is honoured", ms: int(maxProcessDeadline / time.Millisecond), want: maxProcessDeadline},
		{name: "over the cap is clamped", ms: int(maxProcessDeadline/time.Millisecond) + 1, want: maxProcessDeadline},
		{name: "overflow clamps instead of wrapping negative", ms: 10_000_000_000_000, want: maxProcessDeadline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, processDeadline(tt.ms))
		})
	}
}

var (
	_           = sql.ErrNoRows
	_ tool.Tool = (*bashTool)(nil)
)
