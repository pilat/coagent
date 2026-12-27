package builtin

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestBashTool_OneLineOverTheInlineLimitKeepsItsOutput(t *testing.T) {
	for _, ending := range []string{"", "; printf '\\n\\n\\n'"} {
		t.Run(fmt.Sprintf("ending_%q", ending), func(t *testing.T) {
			bash, service := newTestBashTool(t)
			command := fmt.Sprintf("yes x | tr -d '\\n' | head -c %d%s", maxOutputSize+10, ending)
			params, err := json.Marshal(bashParams{Command: command})
			require.NoError(t, err)
			result, err := bash.Execute(tool.WithCallID(t.Context(), "long-line"), params)
			require.NoError(t, err)
			assert.Contains(t, result.Output, "(output truncated at the inline limit)")
			processID, ok := result.Metadata[metaKeyProcessID].(string)
			require.True(t, ok)
			process, err := service.Store().GetProcess(t.Context(), processID)
			require.NoError(t, err)
			assert.Contains(t, result.Output, process.OutputPath)
			assert.FileExists(t, process.OutputPath)
		})
	}
}

func TestCancelProcessTool_ReturnsWhatWasCaptured(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		output  string
		ending  string
	}{
		{name: "text", command: "printf captured; sleep 30", output: "captured", ending: "Last output (all of it is in %s):\ncaptured"},
		{name: "empty", command: "sleep 30", ending: "Output: nothing was captured: the command printed no text to stdout or stderr."},
		{name: "binary", command: "printf '\\0'; sleep 30", output: "\x00", ending: "Its output cannot be shown as text: %s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bash, service := newTestBashTool(t)
			process := startProcessFactsCommand(t, bash, service, tc.command)
			if tc.output != "" {
				require.Eventually(t, func() bool {
					output, err := os.ReadFile(process.OutputPath)
					return err == nil && string(output) == tc.output
				}, 3*time.Second, 10*time.Millisecond)
			}
			params, err := json.Marshal(cancelProcessParams{ProcessID: process.ID})
			require.NoError(t, err)
			result, err := newCancelProcessTool(service.Processes).Execute(t.Context(), params)
			require.NoError(t, err)
			ending := tc.ending
			if strings.Contains(ending, "%s") {
				ending = fmt.Sprintf(ending, process.OutputPath)
			}
			assert.Equal(
				t,
				fmt.Sprintf(
					"Cancelled process %s and released its process slot. No completion will arrive for it.\n%s",
					process.ID,
					ending,
				),
				result.Output,
			)
		})
	}
}

func TestCancelProcessTool_SaysWhyAProcessAlreadyEnded(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		intent  sessionwire.ProcessIntent
		state   sessionwire.ProcessState
		reason  string
	}{
		{name: "failed", command: "exit 7", state: sessionwire.ProcessStateFailed, reason: "exited with code 7"},
		{name: "stopped", command: "sleep 30", intent: sessionwire.ProcessIntentSessionStopped, state: sessionwire.ProcessStateCancelled, reason: "cancelled because its session was stopped"},
		{
			name:    "interrupted",
			command: "sleep 30",
			intent:  sessionwire.ProcessIntentDaemonShutdown,
			state:   sessionwire.ProcessStateInterrupted,
			reason:  "the coagent daemon or the agent process of this session stopped while it was running",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bash, service := newTestBashTool(t)
			process := startProcessFactsCommand(t, bash, service, tc.command)
			if tc.intent != sessionwire.ProcessIntentNone {
				_, err := service.Cancel(t.Context(), process.ID, tc.intent)
				require.NoError(t, err)
			}
			require.Eventually(t, func() bool {
				current, err := service.Store().GetProcess(t.Context(), process.ID)
				return err == nil && current.State == tc.state
			}, 3*time.Second, 10*time.Millisecond)
			params, err := json.Marshal(cancelProcessParams{ProcessID: process.ID})
			require.NoError(t, err)
			result, err := newCancelProcessTool(service.Processes).Execute(t.Context(), params)
			require.NoError(t, err)
			assert.Equal(
				t,
				fmt.Sprintf(
					"Process %s is already %s; no cancellation was needed. Reason: %s.",
					process.ID,
					tc.state,
					tc.reason,
				),
				result.Output,
			)
		})
	}
}

func startProcessFactsCommand(
	t *testing.T,
	bash *bashTool,
	service *testProcessService,
	command string,
) sessionwire.Process {
	t.Helper()
	params, err := json.Marshal(bashParams{Command: command, Background: true})
	require.NoError(t, err)
	started, err := bash.Execute(tool.WithCallID(t.Context(), "process-facts"), params)
	require.NoError(t, err)
	processID, ok := started.Metadata[metaKeyProcessID].(string)
	require.True(t, ok)
	process, err := service.Store().GetProcess(t.Context(), processID)
	require.NoError(t, err)
	return process
}
