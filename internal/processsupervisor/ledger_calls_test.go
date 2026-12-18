package processsupervisor

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type heldLedger struct {
	Ledger
	advertise func(context.Context, int64, string) (bool, error)
	finalize  func(context.Context, int64, string, sessionwire.ProcessEnd) (sessionwire.Process, error)
}

func TestLedgerCalls_DoNotBlockOtherSessions(t *testing.T) {
	for _, method := range []string{"finalize", "advertise"} {
		t.Run(method, func(t *testing.T) {
			supervisor, ledger := supervisorWithLedger(t)
			other := supervisor.Session(ledger, 1, 4)
			_, err := other.Start(t.Context(), Spec{ToolCallID: "other", Deadline: time.Minute}, sleepingCommand)
			require.NoError(t, err)
			entered, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			t.Cleanup(unblock)
			held := &heldLedger{Ledger: ledger}
			if method == "finalize" {
				held.finalize = func(ctx context.Context, owner int64, id string, end sessionwire.ProcessEnd) (sessionwire.Process, error) {
					close(entered)
					<-release
					return ledger.FinalizeProcess(ctx, owner, id, end)
				}
			} else {
				held.advertise = func(ctx context.Context, owner int64, id string) (bool, error) {
					close(entered)
					<-release
					return ledger.AdvertiseProcess(ctx, owner, id)
				}
			}
			view := supervisor.Session(held, 1, 2)
			command := sleepingCommand
			if method == "finalize" {
				command = func(ctx context.Context) (*exec.Cmd, error) { return exec.CommandContext(ctx, "true"), nil }
			}
			process, err := view.Start(t.Context(), Spec{ToolCallID: "held", Deadline: time.Minute}, command)
			require.NoError(t, err)
			promotion := make(chan error, 1)
			if method == "advertise" {
				go func() {
					_, err := view.Advertise(t.Context(), process)
					promotion <- err
				}()
			}
			<-entered
			started, cancelled := make(chan error, 1), make(chan error, 1)
			go func() {
				_, err := supervisor.Session(ledger, 1, 3).
					Start(t.Context(), Spec{ToolCallID: "independent", Deadline: time.Minute}, sleepingCommand)
				started <- err
			}()
			go func() {
				cancelled <- supervisor.CancelSessions(t.Context(), []int64{4}, sessionwire.ProcessIntentSessionStopped)
			}()
			checkLedgerIndependent(t, started, "another session's Start")
			checkLedgerIndependent(t, cancelled, "another session's CancelSessions")
			unblock()
			if method == "advertise" {
				require.NoError(t, <-promotion)
			}
		})
	}
}

func TestAdvertise_ReservesCapacityWhileLedgerIsBlocked(t *testing.T) {
	supervisor, ledger := supervisorWithLedger(t)
	view := supervisor.Session(ledger, 1, 2)
	for range BackgroundProcessLimit - 1 {
		_, err := view.Start(
			t.Context(),
			Spec{ToolCallID: "background", Deadline: time.Minute, Advertise: true},
			sleepingCommand,
		)
		require.NoError(t, err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	held := &heldLedger{Ledger: ledger, advertise: func(ctx context.Context, owner int64, id string) (bool, error) {
		close(entered)
		<-release
		return ledger.AdvertiseProcess(ctx, owner, id)
	}}
	candidateView := supervisor.Session(held, 1, 2)
	candidate, err := candidateView.Start(
		t.Context(),
		Spec{ToolCallID: "candidate", Deadline: time.Minute},
		sleepingCommand,
	)
	require.NoError(t, err)
	promoted := make(chan error, 1)
	go func() {
		_, err := candidateView.Advertise(t.Context(), candidate)
		promoted <- err
	}()
	<-entered
	started := make(chan error, 1)
	go func() {
		_, err := view.Start(
			t.Context(),
			Spec{ToolCallID: "fifth", Deadline: time.Minute, Advertise: true},
			sleepingCommand,
		)
		started <- err
	}()
	select {
	case err := <-started:
		require.ErrorIs(t, err, ErrSlotLimit)
	case <-time.After(2 * time.Second):
		t.Error("background Start blocked behind promotion instead of refusing the reserved fourth slot")
	}
	unblock()
	require.NoError(t, <-promoted)
	require.NoError(t, supervisor.CancelAll(t.Context()))
	assertNoProcessSlots(t, supervisor, 2)
}

func TestAdvertise_LedgerOutcomesReleaseEverySlot(t *testing.T) {
	for _, outcome := range []string{"not advertised", "error", "ended", "shutdown"} {
		t.Run(outcome, func(t *testing.T) {
			supervisor, ledger := supervisorWithLedger(t)
			entered, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			t.Cleanup(unblock)
			injected := errors.New("advertisement unavailable")
			held := &heldLedger{
				Ledger: ledger,
				advertise: func(ctx context.Context, owner int64, id string) (bool, error) {
					advertised, err := false, error(nil)
					switch outcome {
					case "error":
						err = injected
					case "ended", "shutdown":
						advertised, err = ledger.AdvertiseProcess(ctx, owner, id)
					}
					close(entered)
					<-release
					return advertised, err
				},
			}
			view := supervisor.Session(held, 1, 2)
			process, err := view.Start(
				t.Context(),
				Spec{ToolCallID: "candidate", Deadline: time.Minute},
				sleepingCommand,
			)
			require.NoError(t, err)
			promoted := make(chan bool, 1)
			promotionErr := make(chan error, 1)
			go func() {
				advertised, err := view.Advertise(t.Context(), process)
				promoted <- advertised
				promotionErr <- err
			}()
			<-entered
			ended := make(chan error, 1)
			switch outcome {
			case "shutdown":
				go func() { ended <- supervisor.CancelAll(t.Context()) }()
			case "ended":
				require.NoError(t, process.cmd.Process.Kill())
				go func() { ended <- joinProcess(t.Context(), process) }()
			}
			if outcome == "ended" || outcome == "shutdown" {
				checkLedgerIndependent(t, ended, "process join during promotion")
			}
			unblock()
			assert.Equal(t, outcome == "ended" || outcome == "shutdown", <-promoted)
			if outcome == "error" {
				require.ErrorIs(t, <-promotionErr, injected)
			} else {
				require.NoError(t, <-promotionErr)
			}
			require.NoError(t, supervisor.CancelAll(t.Context()))
			assertNoProcessSlots(t, supervisor, 2)
		})
	}
}

func (l *heldLedger) AdvertiseProcess(ctx context.Context, owner int64, id string) (bool, error) {
	if l.advertise != nil {
		return l.advertise(ctx, owner, id)
	}
	return l.Ledger.AdvertiseProcess(ctx, owner, id)
}

func (l *heldLedger) FinalizeProcess(
	ctx context.Context,
	owner int64,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	if l.finalize != nil {
		return l.finalize(ctx, owner, id, end)
	}
	return l.Ledger.FinalizeProcess(ctx, owner, id, end)
}

func supervisorWithLedger(t *testing.T) (*Supervisor, Ledger) {
	t.Helper()
	ledger := &testLedger{store: newTestStore(t)}
	supervisor := New(t.TempDir())
	t.Cleanup(func() { require.NoError(t, supervisor.CancelAll(context.Background())) })
	return supervisor, ledger
}

func sleepingCommand(ctx context.Context) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, "sleep", "30"), nil
}

func checkLedgerIndependent(t *testing.T, done <-chan error, operation string) {
	t.Helper()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Errorf("%s blocked behind an unrelated ledger call", operation)
	}
}

func assertNoProcessSlots(t *testing.T, supervisor *Supervisor, owner int64) {
	t.Helper()
	supervisor.mu.Lock()
	defer supervisor.mu.Unlock()
	assert.Zero(t, supervisor.live[owner])
	assert.Zero(t, supervisor.background[owner])
	assert.Zero(t, supervisor.candidates[owner])
	for _, process := range supervisor.tracked {
		assert.NotEqual(t, owner, process.record.SessionID)
	}
}
