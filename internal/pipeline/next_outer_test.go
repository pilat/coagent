package pipeline

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestNext_AnOuterLoopWaitsForItsInnerLoops(t *testing.T) {
	for _, tc := range []struct {
		name, blocks, ends, starts string
		connections                []string
	}{
		{
			name: "self loop inside an outer loop", blocks: "ILZ",
			connections: []string{">I", "I>L", "I>Z", "L!L/1", "L!I/1"},
			ends:        "I:done L:failed L:failed I:done L:done Z:done", starts: "L L I L Z -",
		},
		{
			name: "an inner source has not begun", blocks: "TFGZ",
			connections: []string{">T", "T>F", "T>Z", "F>G", "F!T/2", "G!F/2"},
			ends:        "T:done F:done G:failed F:failed T:done F:done G:done Z:done", starts: "F G F T F G Z -",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			definition := pipelinetest.Connected(tc.blocks, tc.connections...)
			require.Empty(t, Validate(definition, anyModel, func(string) error { return nil }, anyModel))
			walkOuterLoop(t, definition, strings.Fields(tc.ends), strings.Fields(tc.starts))
		})
	}
}

func walkOuterLoop(t *testing.T, definition controllerapi.Pipeline, ends, starts []string) {
	t.Helper()
	history := follow(definition, nil)
	published := 0
	for step, ending := range ends {
		block, state, _ := strings.Cut(ending, ":")
		at := slices.IndexFunc(history, func(e Execution) bool {
			return e.Block == block && e.Counted == CountedNow && e.State == controllerapi.BlockRunning
		})
		require.NotEqual(t, -1, at, "step %d: %s must be running", step, block)
		history[at].State = controllerapi.BlockState(state)
		history[at].Held, history[at].DeadEnd = Judge(definition, block, history[at].State, history, Values{})
		move := Next(definition, history)
		assert.Equal(t, strings.ReplaceAll(starts[step], "-", ""), names(move.Start), "step %d after %s", step, ending)
		if slices.ContainsFunc(move.Start, func(block controllerapi.Block) bool { return block.Name == "Z" }) {
			published++
			assert.Equal(t, len(ends)-2, step, "Z starts only after the loop is over")
		}
		history = follow(definition, history)
	}
	assert.Equal(t, 1, published)
	assert.Equal(t, controllerapi.RunSucceeded, Next(definition, history).State)
	for _, block := range definition.Blocks {
		assert.True(t, slices.ContainsFunc(history, func(e Execution) bool {
			return e.Block == block.Name && e.Counted == CountedNow && e.State.Ended()
		}), "every block ended or was skipped: %s", block.Name)
	}
}
