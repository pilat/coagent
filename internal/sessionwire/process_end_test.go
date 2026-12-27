package sessionwire

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProcessEndReason(t *testing.T) {
	t.Parallel()
	zero, one, signal := 0, 1, -1
	cases := []struct {
		state  ProcessState
		code   *int
		intent ProcessIntent
		want   string
	}{
		{state: ProcessStateFailed, code: &zero, want: "exited with code 0"},
		{state: ProcessStateFailed, code: &one, want: "exited with code 1"},
		{
			state: ProcessStateFailed,
			code:  &signal,
			want:  "ended by a signal, not by its deadline or a cancellation; which signal is not recorded",
		},
		{state: ProcessStateTimedOut, want: "killed at its 20m0s deadline, the timeout of its bash call"},
		{state: ProcessStateOutputLimitExceeded, want: "killed after printing more than 100 MiB"},
		{
			state: ProcessStateOutputDrainTimeout,
			want:  "its output could not be collected to the end, so no exit code is recorded",
		},
		{
			state: ProcessStateInterrupted,
			want:  "the coagent daemon or the agent process of this session stopped while it was running",
		},
		{
			state:  ProcessStateInterrupted,
			intent: ProcessIntentDaemonShutdown,
			want:   "the coagent daemon or the agent process of this session stopped while it was running",
		},
		{state: ProcessStateCancelled, intent: ProcessIntentAgentCancelled, want: "cancelled with cancel_process"},
		{
			state:  ProcessStateCancelled,
			intent: ProcessIntentSessionStopped,
			want:   "cancelled because its session was stopped",
		},
		{
			state:  ProcessStateCancelled,
			intent: ProcessIntentSessionKilled,
			want:   "cancelled because its session was stopped",
		},
		{state: ProcessStateCancelled, want: "cancelled because its session was stopped"},
		{state: ProcessStateRunning},
		{state: ProcessStateCompleted},
	}
	for _, tc := range cases {
		t.Run(string(tc.state)+"/"+string(tc.intent)+"/"+tc.want, func(t *testing.T) {
			t.Parallel()
			now := time.Now()
			process := Process{
				State:      tc.state,
				ExitCode:   tc.code,
				HostIntent: tc.intent,
				CreatedAt:  now,
				Deadline:   now.Add(20 * time.Minute),
			}
			assert.Equal(t, tc.want, process.EndReason())
		})
	}
}
