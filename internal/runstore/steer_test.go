package runstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestRunAgain_CarriesOutTheBlockAndWhatFollows(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("ABC", ">A", "A>B", "B>C")
	definition.Blocks[1].AI.Message = "{{A}}"
	id := f.start(f.save(definition), nil)
	f.end(id, "A", controllerapi.BlockDone, "kept")

	_, err := f.store.RunAgain(t.Context(), id, "A", 0)
	require.ErrorContains(t, err, "is still running")
	assert.Equal(t, controllerapi.RunFailed, f.end(id, "B", controllerapi.BlockFailed, ""))
	_, err = f.store.RunAgain(t.Context(), id, "Z", 0)
	require.ErrorContains(t, err, "has not come to a block")

	_, err = f.store.RunAgain(t.Context(), id, "B", 0)
	require.NoError(t, err)
	assert.Contains(t, f.message(id, "B").RawContent, "kept")
	assert.Equal(t, 2, f.execution(id, "B").Attempt)
	details := f.run(id)
	assert.Nil(t, details.Run.EndedAt)
	assert.Len(t, details.Run.Executions, 2, "the skipped block counts as not carried out")
	require.Len(t, details.Executions, 4)
	assert.True(t, details.Executions[1].Earlier, "what was replaced stays readable")

	f.end(id, "B", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.RunSucceeded, f.end(id, "C", controllerapi.BlockDone, ""))
}

func TestStopRun_StopsWhatRunsAndCanBeRepeated(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("ABC", ">A", ">B", "A>C", "B>C")), nil)
	first, second := f.execution(id, "A"), f.execution(id, "B")

	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, []int64{first.SessionID, second.SessionID}, stopped.Sessions)
	progress, err := f.store.EndBlock(t.Context(), first.ID, pipeline.Output{State: controllerapi.BlockDone})
	require.NoError(t, err)
	assert.Zero(t, progress, "a late end starts nothing")

	run := f.run(id).Run
	assert.Equal(t, controllerapi.RunStopped, run.State)
	assert.Len(t, run.Executions, 2, "nothing more starts")

	repeated, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, stopped, repeated)
}

func TestWayBack_UsesUpItsLimitAndRunAgainStartsItAfresh(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("ILPF", ">I", "I>L", "L>P", "L!F/2", "F>L")
	definition.Blocks[3].AI.Message = "{{L}}"
	id := f.start(f.save(definition), nil)

	repairTwice := func() controllerapi.RunState {
		t.Helper()
		for _, output := range []string{"first", "second"} {
			f.end(id, "L", controllerapi.BlockFailed, output)
			assert.Contains(t, f.message(id, "F").RawContent, output, "a repair sees the newest failure")
			f.end(id, "F", controllerapi.BlockDone, "")
		}
		return f.end(id, "L", controllerapi.BlockFailed, "third")
	}

	f.end(id, "I", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.RunFailed, repairTwice())
	assert.True(t, f.execution(id, "L").DeadEnd)
	assert.Equal(t, 3, f.execution(id, "L").Attempt)
	assert.Equal(t, 2, f.execution(id, "F").Attempt, "a repair that was skipped is no attempt")

	_, err := f.store.RunAgain(t.Context(), id, "L", 0)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.RunFailed, repairTwice(), "the limit allowed two more repairs")
	assert.Equal(t, 6, f.execution(id, "L").Attempt)

	_, err = f.store.RunAgain(t.Context(), id, "F", 0)
	require.NoError(t, err)
	assert.Contains(t, f.message(id, "F").RawContent, "third")
	f.end(id, "F", controllerapi.BlockDone, "")
	f.end(id, "L", controllerapi.BlockFailed, "")
	f.end(id, "F", controllerapi.BlockDone, "")
	f.end(id, "L", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.RunSucceeded, f.end(id, "P", controllerapi.BlockDone, "pushed"))
}
