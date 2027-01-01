package pipelinestore

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

type scheduleModel struct {
	minute   int
	consumed int
	count    int
	lastRun  int64
	state    controllerapi.RunState
	note     string
}

func TestScheduleProtocolModel(t *testing.T) {
	t.Parallel()
	for seed := range uint64(4) {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			t.Parallel()
			f, saved := scheduledFixture(t, "* * * * *")
			model := scheduleModel{consumed: -1}
			clock := func() time.Time {
				return scheduleMinute().Add(time.Duration(model.minute)*time.Minute + 20*time.Second)
			}
			f.store.now = clock
			trace := []string{
				"fire", "fire", "advance", "fire", "restart", "failed", "again",
				"advance", "fire", "stopped", "advance", "fire", "done", "backward", "fire",
			}
			choices := []string{"fire", "advance", "backward", "restart", "done", "failed", "stopped", "again"}
			pick := rand.New(rand.NewPCG(seed, 1))
			for range 15 {
				trace = append(trace, choices[pick.IntN(len(choices))])
			}

			for step, command := range trace {
				t.Logf("step %d: %s at minute %d", step, command, model.minute)
				model.apply(t, f, command)
				f.store.now = clock
				model.check(t, f, saved.ID)
			}
		})
	}
}

func (m *scheduleModel) apply(t *testing.T, f *fixture, command string) {
	t.Helper()
	switch command {
	case "fire":
		now := scheduleMinute().Add(time.Duration(m.minute)*time.Minute + 20*time.Second)
		starts := m.fire()
		fired := f.fire(now)
		if !starts {
			require.Empty(t, fired)
			return
		}
		require.Len(t, fired, 1)
		m.lastRun = fired[0].RunID
	case "advance":
		m.minute += 2
	case "backward":
		m.minute--
	case "restart":
		f.open()
	case "again":
		if m.lastRun != 0 && m.state != controllerapi.RunRunning {
			progress, err := f.store.RunAgain(t.Context(), m.lastRun, "A")
			require.NoError(t, err)
			require.Equal(t, m.lastRun, progress.RunID)
			m.state = controllerapi.RunRunning
		}
	case "stopped":
		if m.state == controllerapi.RunRunning {
			_, err := f.store.StopRun(t.Context(), m.lastRun)
			require.NoError(t, err)
			m.state = controllerapi.RunStopped
		}
	case "done", "failed":
		if m.state == controllerapi.RunRunning {
			end := controllerapi.BlockDone
			m.state = controllerapi.RunSucceeded
			if command == "failed" {
				end = controllerapi.BlockFailed
				m.state = controllerapi.RunFailed
			}
			f.end(m.lastRun, "A", end, "")
		}
	}
}

func (m *scheduleModel) fire() bool {
	if m.minute <= m.consumed {
		return false
	}
	m.consumed = m.minute
	if m.state == controllerapi.RunRunning {
		at := scheduleMinute().Add(time.Duration(m.minute) * time.Minute)
		m.note = fmt.Sprintf("skipped %s (UTC): run #%d was still running", at.Format("2 Jan 15:04"), m.lastRun)
		return false
	}
	m.count++
	m.state = controllerapi.RunRunning
	m.note = ""
	return true
}

func (m *scheduleModel) check(t *testing.T, f *fixture, pipelineID int64) {
	t.Helper()
	var consumed time.Time
	var lastRun int64
	var note string
	err := f.db.QueryRowContext(t.Context(),
		`SELECT last_fired_at, COALESCE(last_run_id, 0), note FROM pipeline_schedules WHERE pipeline_id = ?`,
		pipelineID).Scan(&consumed, &lastRun, &note)
	require.NoError(t, err)
	want := scheduleMinute().Add(time.Duration(m.consumed) * time.Minute)
	require.True(t, want.Equal(consumed), "consumed minute: want %s, got %s", want, consumed)
	require.Equal(t, m.lastRun, lastRun)
	require.Equal(t, m.note, note)
	require.Equal(t, m.count, f.count(`SELECT COUNT(*) FROM runs`))
	listed, err := f.store.Pipeline(t.Context(), pipelineID)
	require.NoError(t, err)
	require.Len(t, listed.Schedules, 1)
	require.Equal(t, m.lastRun, listed.Schedules[0].LastRunID)
	require.Equal(t, m.note, listed.Schedules[0].Note)
	if m.lastRun != 0 {
		require.Equal(t, m.state, f.run(m.lastRun).Run.State)
	}
}
