package processsupervisor

import (
	"context"
	"os/exec"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type reversingLedger struct {
	Ledger
	mu         sync.Mutex
	registered int
	delays     map[string]time.Duration
	recorded   map[int64][]string
}

func TestSupervisor_ProcessesEndedTogetherAreRecordedInStartOrder(t *testing.T) {
	tests := []struct {
		name   string
		cancel func(context.Context, *Supervisor) error
	}{
		{
			name: "leaving agent",
			cancel: func(ctx context.Context, s *Supervisor) error {
				return s.CancelAll(ctx)
			},
		},
		{
			name: "named sessions",
			cancel: func(ctx context.Context, s *Supervisor) error {
				return s.CancelSessions(ctx, []int64{1, 2}, sessionwire.ProcessIntentSessionStopped)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputRoot := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				// The clock stands still while commands run, so the counter alone orders these IDs.
				processIDs.Store(1000)
				supervisor := New(outputRoot)
				ledger := &reversingLedger{
					delays:   make(map[string]time.Duration),
					recorded: make(map[int64][]string),
				}
				started := startAlternatingSessionProcesses(t, supervisor, ledger)
				wantElapsed := ledger.longestSessionDelay(started)

				beforeCancel := time.Now()
				require.NoError(t, tt.cancel(context.WithoutCancel(t.Context()), supervisor))
				assert.Equal(t, wantElapsed, time.Since(beforeCancel), "sessions must finalize independently")
				assert.Equal(t, started, ledger.recorded)
			})
		})
	}
}

func (l *reversingLedger) RegisterProcess(_ context.Context, _ int64, process sessionwire.Process) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.registered++
	l.delays[process.ID] = time.Second - time.Duration(l.registered)*time.Millisecond

	return nil
}

func (l *reversingLedger) FinalizeProcess(
	_ context.Context,
	sessionID int64,
	id string,
	_ sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	l.mu.Lock()
	delay := l.delays[id]
	l.mu.Unlock()

	time.Sleep(delay)
	l.mu.Lock()
	defer l.mu.Unlock()

	l.recorded[sessionID] = append(l.recorded[sessionID], id)

	return sessionwire.Process{ID: id}, nil
}

func startAlternatingSessionProcesses(t *testing.T, supervisor *Supervisor, ledger Ledger) map[int64][]string {
	t.Helper()
	started := make(map[int64][]string)

	for range BackgroundProcessLimit {
		for _, sessionID := range []int64{1, 2} {
			process, err := supervisor.Session(ledger, 1, sessionID).Start(
				t.Context(),
				Spec{ToolCallID: "call", Deadline: time.Hour, Advertise: true},
				func(ctx context.Context) (*exec.Cmd, error) {
					return exec.CommandContext(ctx, "sleep", "60"), nil
				},
			)
			require.NoError(t, err)

			started[sessionID] = append(started[sessionID], process.Record().ID)
		}
	}

	return started
}

func (l *reversingLedger) longestSessionDelay(started map[int64][]string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	var longest time.Duration

	for _, ids := range started {
		var total time.Duration

		for _, id := range ids {
			total += l.delays[id]
		}

		longest = max(longest, total)
	}

	return longest
}
