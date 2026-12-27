package processsupervisor

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type groupRecovery struct {
	previews map[string]sessionwire.OutputPreview
	err      error
}

func TestRecoverProcesses_JoinsGroupsTogether(t *testing.T) {
	for _, outcome := range []string{"released_together", "one_grace", "row_order"} {
		t.Run(outcome, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				rows := []sessionwire.Process{
					{ID: "first", OutputPath: filepath.Join(dir, "first.output")},
					{ID: "second", OutputPath: filepath.Join(dir, "second.output")},
				}
				guards := make([]*os.File, len(rows))
				for i, row := range rows {
					require.NoError(t, os.WriteFile(row.OutputPath, []byte(row.ID+" output\n"), 0o600))
					guards[i] = holdRecoveryGuard(t, row.OutputPath+".guard")
				}
				result := make(chan groupRecovery, 1)
				started := time.Now()
				go func() {
					previews, err := New(dir).RecoverProcesses(t.Context(), rows)
					result <- groupRecovery{previews: previews, err: err}
				}()
				synctest.Wait()
				select {
				case <-result:
					t.Fatal("recovery returned while both guards were held")
				default:
				}
				switch outcome {
				case "released_together":
					advanceRecoveryClock(joinGrace - 20*time.Millisecond)
					for _, guard := range guards {
						require.NoError(t, syscall.Flock(int(guard.Fd()), syscall.LOCK_UN))
					}
					joined := <-result
					require.NoError(t, joined.err)
					assert.LessOrEqual(t, time.Since(started), joinGrace)
					assert.Equal(t, map[string]sessionwire.OutputPreview{
						"first":  {Text: "first output", Status: sessionwire.PreviewText},
						"second": {Text: "second output", Status: sessionwire.PreviewText},
					}, joined.previews)
				case "one_grace":
					advanceRecoveryClock(joinGrace / 2)
					require.NoError(t, syscall.Flock(int(guards[0].Fd()), syscall.LOCK_UN))
					joined := <-result
					require.ErrorIs(t, joined.err, context.DeadlineExceeded)
					require.EqualError(t, joined.err, "join old process group second: context deadline exceeded")
					assert.LessOrEqual(t, time.Since(started), joinGrace+20*time.Millisecond)
					assert.Nil(t, joined.previews)
				case "row_order":
					joined := <-result
					require.ErrorIs(t, joined.err, context.DeadlineExceeded)
					require.EqualError(t, joined.err, "join old process group first: context deadline exceeded")
					assert.LessOrEqual(t, time.Since(started), joinGrace+20*time.Millisecond)
					assert.Nil(t, joined.previews)
				}
			})
		})
	}
}

func holdRecoveryGuard(t *testing.T, path string) *os.File {
	t.Helper()
	guard, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	require.NoError(t, err)
	require.NoError(t, syscall.Flock(int(guard.Fd()), syscall.LOCK_EX))
	t.Cleanup(func() {
		_ = syscall.Flock(int(guard.Fd()), syscall.LOCK_UN)
		_ = guard.Close()
	})
	return guard
}

func advanceRecoveryClock(duration time.Duration) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	<-timer.C
}
