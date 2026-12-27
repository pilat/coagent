package backgroundprocess

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestFormatCompletion_StatesReasonAndEmptyOutput(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "output")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(20 * time.Minute)
	process := sessionwire.Process{
		ID:         "bgp_42",
		State:      sessionwire.ProcessStateTimedOut,
		SessionID:  1259,
		OutputPath: path,
		CreatedAt:  start,
		Deadline:   end,
		FinishedAt: &end,
	}
	assert.Equal(t, "<process_completion>\nprocess_id: bgp_42\nstate: timed_out\n"+
		"reason: killed at its 20m0s deadline, the timeout of its bash call\nexit_code: unavailable\n"+
		"duration: 20m0s\norigin_session_id: 1259\noutput_file: "+path+"\npreview_status: empty\n"+
		"nothing was captured: the command printed no text to stdout or stderr\n</process_completion>", formatCompletion(process, sessionwire.OutputPreview{Status: sessionwire.PreviewEmpty}))
	code := 1
	process.State, process.ExitCode = sessionwire.ProcessStateFailed, &code
	assert.Contains(
		t,
		formatCompletion(process, sessionwire.OutputPreview{Status: sessionwire.PreviewEmpty}),
		"state: failed\nreason: exited with code 1\nexit_code: 1",
	)
	process.State = sessionwire.ProcessStateCompleted
	assert.NotContains(
		t,
		formatCompletion(process, sessionwire.OutputPreview{Status: sessionwire.PreviewEmpty}),
		"reason:",
	)
}
