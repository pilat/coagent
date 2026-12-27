package processsupervisor

import (
	"context"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_TreeFenceRejectsStart(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	service := newTestService(t, store, testFence(func(context.Context, int64) (func(), error) {
		return nil, ErrClosed
	}))

	var command *exec.Cmd
	_, err := service.Start(ctx, testSpec(2),
		func(ctx context.Context) (*exec.Cmd, error) {
			command = exec.CommandContext(ctx, "sleep", "30")
			return command, nil
		})
	require.ErrorIs(t, err, ErrClosed)
	require.NotNil(t, command.ProcessState)
	require.Error(t, command.Process.Signal(syscall.Signal(0)))
	running, loadErr := store.ListRunning(ctx)
	require.NoError(t, loadErr)
	assert.Empty(t, running)
	entries, readErr := filepath.Glob(filepath.Join(service.outputRoot, "project-1", "2", "*"))
	require.NoError(t, readErr)
	assert.Empty(t, entries)
	assert.Equal(t, 0, func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }())
}

func TestService_GuardianExecFailureStartsNoCommand(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	marker := filepath.Join(t.TempDir(), "started")
	t.Setenv("COAGENT_TEST_GUARDIAN_EXEC_FAILURE", "1")
	service := newService(store, t.TempDir())

	_, err := service.Start(ctx, testSpec(2), func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sh", "-c", "touch "+marker), nil
	})
	require.Error(t, err)
	assert.NoFileExists(t, marker)

	running, err := store.ListRunning(ctx)
	require.NoError(t, err)
	assert.Empty(t, running)
}
