package backgroundprocess

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractTail_KeepsTheEndOfALineLongerThanTheBudget(t *testing.T) {
	for _, ending := range []string{"", "\n", "\n\n", "\n\n\n", "\r\n\r\n"} {
		for _, character := range []string{"x", "界"} {
			t.Run(character+"/"+strings.ReplaceAll(ending, "\n", "LF"), func(t *testing.T) {
				t.Parallel()
				path := filepath.Join(t.TempDir(), "output")
				content := strings.Repeat(character, 100) + "END" + ending
				require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
				text, truncated, ok := ExtractTail(path, 50, 32)
				require.True(t, ok)
				assert.True(t, truncated)
				assert.LessOrEqual(t, len(text), 32)
				assert.True(t, utf8.ValidString(text))
				assert.True(t, strings.HasSuffix(text, "END"), "tail: %q", text)
				assert.True(t, strings.HasSuffix(strings.TrimSpace(content), text))
			})
		}
	}
	t.Run("exact budget", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "output")
		content := strings.Repeat("x", 32)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		text, truncated, ok := ExtractTail(path, 50, 32)
		assert.True(t, ok)
		assert.False(t, truncated)
		assert.Equal(t, content, text)
	})
	t.Run("text lines before trailing blank lines", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "output")
		lines := make([]string, 100)
		for i := range lines {
			lines[i] = strconv.Itoa(i + 1)
		}
		content := strings.Join(lines, "\n") + "\n" + strings.Repeat("\n", 51)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		text, truncated, ok := ExtractTail(path, 50, 8192)
		require.True(t, ok)
		assert.True(t, truncated)
		assert.Equal(t, strings.Join(lines[50:], "\n"), text)
		assert.LessOrEqual(t, len(text), 8192)
	})
}

func TestProcessEndReason(t *testing.T) {
	t.Parallel()
	zero, one, signal := 0, 1, -1
	cases := []struct {
		state  State
		code   *int
		intent HostIntent
		want   string
	}{
		{state: StateFailed, code: &zero, want: "exited with code 0"},
		{state: StateFailed, code: &one, want: "exited with code 1"},
		{
			state: StateFailed,
			code:  &signal,
			want:  "ended by a signal, not by its deadline or a cancellation; which signal is not recorded",
		},
		{state: StateTimedOut, want: "killed at its 20m0s deadline, the timeout of its bash call"},
		{state: StateOutputLimitExceeded, want: "killed after printing more than 100 MiB"},
		{
			state: StateOutputDrainTimeout,
			want:  "its output could not be collected to the end, so no exit code is recorded",
		},
		{state: StateInterrupted, want: "the coagent daemon stopped while it was running"},
		{state: StateCancelled, intent: IntentAgentCancelled, want: "cancelled with cancel_process"},
		{state: StateCancelled, intent: IntentSessionStopped, want: "cancelled because its session was stopped"},
		{state: StateCancelled, intent: IntentSessionKilled, want: "cancelled because its session was stopped"},
		{state: StateCancelled, want: "cancelled because its session was stopped"},
		{state: StateRunning},
		{state: StateCompleted},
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

func TestFormatCompletion_StatesReasonAndEmptyOutput(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "output")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(20 * time.Minute)
	process := Process{
		ID:         "bgp_42",
		State:      StateTimedOut,
		SessionID:  1259,
		OutputPath: path,
		CreatedAt:  start,
		Deadline:   end,
		FinishedAt: &end,
	}
	assert.Equal(t, "<process_completion>\nprocess_id: bgp_42\nstate: timed_out\n"+
		"reason: killed at its 20m0s deadline, the timeout of its bash call\nexit_code: unavailable\n"+
		"duration: 20m0s\norigin_session_id: 1259\noutput_file: "+path+"\npreview_status: empty\n"+
		"nothing was captured: the command printed no text to stdout or stderr\n</process_completion>", formatCompletion(process))
	code := 1
	process.State, process.ExitCode = StateFailed, &code
	assert.Contains(t, formatCompletion(process), "state: failed\nreason: exited with code 1\nexit_code: 1")
	process.State = StateCompleted
	assert.NotContains(t, formatCompletion(process), "reason:")
}
