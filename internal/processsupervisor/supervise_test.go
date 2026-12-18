package processsupervisor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_ForegroundCompletion(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	service := newTestService(t, store, nil)

	record, err := service.Start(ctx, testSpec(2),
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sh", "-c",
				"echo hello; echo oops >&2"), nil
		})
	require.NoError(t, err)
	assert.NotEmpty(t, record.ID)
	assert.Contains(t, record.OutputPath, filepath.Join("project-1", "2"))

	waitState(t, store, record.ID, sessionwire.ProcessStateCompleted, 10*time.Second)
	inputs, err := processInputs(ctx, store, 2)
	require.NoError(t, err)
	require.Len(t, inputs, 1)
	assert.Equal(t, sessionwire.InputSourceProcess, inputs[0].Source)
	assert.Equal(t, record.ID, inputs[0].Attributes["process_id"])
	assert.Contains(t, inputs[0].RawContent, "hello")
	assert.Contains(t, inputs[0].RawContent, "oops")

	final, err := store.GetProcess(ctx, record.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateCompleted, final.State)

	data, err := os.ReadFile(record.OutputPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "hello")

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 10*time.Second, 20*time.Millisecond)
}

func TestService_DeadlineKillsGroup(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)

	spec := testSpec(2)
	spec.Deadline = 300 * time.Millisecond

	record, err := service.Start(ctx, spec,
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
	require.NoError(t, err)

	final := waitState(t, store, record.ID, sessionwire.ProcessStateTimedOut, 15*time.Second)
	assert.Nil(t, final.ExitCode, "a group-killed deadline has no meaningful exit code")

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 10*time.Second, 20*time.Millisecond)
}

func TestClassifyExitMapsWriterFailureToTypedCaptureOutcome(t *testing.T) {
	t.Parallel()

	state, exitCode := classifyExit(errors.New("write output: disk full"))
	assert.Equal(t, sessionwire.ProcessStateOutputDrainTimeout, state)
	assert.Nil(t, exitCode)
}
