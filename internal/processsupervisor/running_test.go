package processsupervisor

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestService_RunningListsOwnBackgroundProcesses(t *testing.T) {
	store := newTestStore(t)
	service := newTestService(t, store, nil)
	t.Cleanup(func() {
		err := service.CancelAll(context.Background())
		require.NoError(t, err)
	})
	start := func(sessionID int64, command string, advertised bool) sessionwire.Process {
		t.Helper()
		spec := testSpec(sessionID)
		spec.Command, spec.Advertise = command, advertised
		record, err := service.Start(t.Context(), spec, func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sleep", "30"), nil
		})
		require.NoError(t, err)
		return record
	}
	first := start(2, "sleep 30 # first", true)
	second := start(2, "sleep 30 # second", true)
	start(3, "foreign", true)
	start(2, "candidate", false)
	ended := start(2, "ended", true)
	_, err := service.CancelProcess(t.Context(), ended.SessionID, ended.ID, sessionwire.ProcessIntentAgentCancelled)
	require.NoError(t, err)
	unknown := runningRecord(t, store, 2)
	processes, err := service.Running(t.Context(), 2)
	require.NoError(t, err)
	require.Len(t, processes, 3)
	assert.Equal(
		t,
		[]string{first.ID, second.ID, unknown.ID},
		[]string{processes[0].ID, processes[1].ID, processes[2].ID},
	)
	assert.Equal(t, "sleep 30 # first", processes[0].Command)
	assert.Equal(t, "sleep 30 # second", processes[1].Command)
	assert.Empty(t, processes[2].Command)
}

func TestRenderRunning(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 1, 1, 0, 0, 53, 0, time.UTC).In(time.Local)
	process := sessionwire.Process{
		ID:         "bgp_6",
		CreatedAt:  start,
		Deadline:   start.Add(2 * time.Minute),
		Command:    "npm view elkjs@0.12.0",
		OutputPath: "/tmp/bgp_6.output",
		OutputSize: 35,
	}
	prefix := "- process bgp_6 (started " + start.Format(
		"15:04:05",
	) + ", deadline " + process.Deadline.Format(
		"15:04:05 MST",
	)
	assert.Equal(
		t,
		prefix+"): npm view elkjs@0.12.0; output file /tmp/bgp_6.output\n",
		RenderRunning([]sessionwire.Process{process}),
	)
	assert.Equal(
		t,
		prefix+", running 3m10s, 35 bytes of output): npm view elkjs@0.12.0; output file /tmp/bgp_6.output\n",
		RenderRunningAt([]sessionwire.Process{process}, start.Add(190400*time.Millisecond)),
	)
	stable := RenderRunning([]sessionwire.Process{process})
	process.OutputSize = 1000
	assert.Equal(t, stable, RenderRunning([]sessionwire.Process{process}))
	process.Command = ""
	assert.Equal(t, prefix+"); output file /tmp/bgp_6.output\n", RenderRunning([]sessionwire.Process{process}))
	assert.Contains(
		t,
		RenderRunningAt([]sessionwire.Process{process}, start.Add(-time.Second)),
		"running 0s, 1000 bytes of output",
	)
	process.Command = "go test\n  ./..."
	assert.Contains(t, RenderRunning([]sessionwire.Process{process}), "): go test ./...; output file ")
	process.Command = strings.Repeat("界", 81)
	assert.Contains(t, RenderRunning([]sessionwire.Process{process}), "): "+strings.Repeat("界", 80)+"…; output file ")
	assert.Equal(t, 1, strings.Count(RenderRunning([]sessionwire.Process{process}), "\n"))
}
