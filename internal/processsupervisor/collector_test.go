package processsupervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCollector_DiscardAfterCap(t *testing.T) {
	dir := t.TempDir()

	file, err := os.OpenFile(
		filepath.Join(dir, "out.output"),
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	require.NoError(t, err)

	collector := newCollector(file, 16, func() {})

	_, err = collector.Write([]byte("0123456789"))
	require.NoError(t, err)

	// Crossing the cap does not error and keeps consuming.
	n, err := collector.Write([]byte("ABCDEFGHIJ"))
	require.NoError(t, err)
	assert.Equal(t, 10, n)

	assert.True(t, collector.overflowed())

	require.NoError(t, collector.Close())

	data, err := os.ReadFile(filepath.Join(dir, "out.output"))
	require.NoError(t, err)
	// Writes past the cap are discarded; the first write kept its partial fit.
	assert.Equal(t, "0123456789ABCDEF"+overflowMarker, string(data))
}

func TestService_OutputLimitKillsGroupAndKeepsDraining(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	service := newTestService(t, store, nil)

	record, err := service.Start(ctx, testSpec(2),
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "yes", "0123456789abcdef"), nil
		})
	require.NoError(t, err)

	final := waitState(t, store, record.ID, sessionwire.ProcessStateOutputLimitExceeded, 60*time.Second)
	assert.NotNil(t, final.FinishedAt)

	data, err := os.ReadFile(record.OutputPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), overflowMarker)
	assert.LessOrEqual(t, len(data), int(sessionwire.MaxProcessOutputBytes)+len(overflowMarker))

	assert.Eventually(t, func() bool {
		return func() int { service.mu.Lock(); defer service.mu.Unlock(); return service.live[2] }() == 0
	}, 10*time.Second, 20*time.Millisecond)
}
