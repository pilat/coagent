package sessionprompt

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderBackgroundExitNudge_ListsProcessesAndBothExits(t *testing.T) {
	t.Parallel()

	const processes = "- process bgp_1 (started 00:00:00, deadline 00:02:00 UTC, running 14s, 0 bytes of output): " +
		"go test ./...; output file /tmp/bgp_1.output\n" +
		"- process bgp_2 (started 00:00:00, deadline 00:02:00 UTC, running 1s, 0 bytes of output); " +
		"output file /tmp/bgp_2.output\n"
	nudge := RenderBackgroundExitNudge(processes)

	assert.Contains(t, nudge, processes+"\nIf you are waiting")
	assert.Contains(
		t,
		nudge,
		"If you are waiting for a result: reply with one word and stop. Nothing is sent to your parent yet",
	)
	assert.Contains(t, nudge, "your answer after that is the one your parent receives")
	assert.Contains(
		t,
		nudge,
		"If you no longer need a result: cancel the process with cancel_process, then give your final answer.",
	)
	assert.Contains(
		t,
		nudge,
		"That final answer is all your parent receives, and it replaces everything you said before",
	)
	assert.Contains(t, nudge, "complete result with every finding and caveat, not only what changed since")
	waiting := strings.Index(nudge, "If you are waiting for a result")
	cancel := strings.Index(nudge, "If you no longer need a result")
	final := strings.Index(nudge, "That final answer is all your parent receives")
	require.GreaterOrEqual(t, waiting, 0)
	require.GreaterOrEqual(t, cancel, 0)
	require.GreaterOrEqual(t, final, 0)
	assert.Less(t, waiting, cancel)
	assert.Less(t, cancel, final)
}
