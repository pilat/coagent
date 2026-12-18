package processsupervisor

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_RestartSweepDoesNotDuplicateJoinedShutdown(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	outputDir := t.TempDir()

	first := newService(store, outputDir)
	spec := testSpec(2)

	record, err := first.Start(ctx, spec,
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
	require.NoError(t, err)

	err = first.CancelAll(ctx)
	require.NoError(t, err)
	first.mu.Lock()
	assert.Zero(t, first.live[record.SessionID])
	assert.Zero(t, first.background[record.SessionID])
	assert.Zero(t, first.candidates[record.SessionID])
	assert.NotContains(t, first.tracked, record.ID)
	first.mu.Unlock()

	second := newService(store, outputDir)

	count, err := second.InterruptNonterminal(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	final, err := store.GetProcess(ctx, record.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateInterrupted, final.State)
	assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)

	// Partial output is preserved.
	data, err := os.ReadFile(record.OutputPath)
	require.NoError(t, err, "a partial output file survives the restart sweep")

	_ = data
}
