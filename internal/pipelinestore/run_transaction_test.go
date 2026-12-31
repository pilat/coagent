package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestEndBlock_ARefusedFirstInputRollsBackItsNewRootAndEnd(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("AB", ">A", "A>B")), nil)
	first := f.execution(id, "A")
	_, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER fail_input BEFORE INSERT ON session_inbox
		BEGIN SELECT RAISE(ABORT, 'first input refused'); END`)
	require.NoError(t, err)
	_, err = f.store.EndBlock(t.Context(), first.ID, pipeline.Output{State: controllerapi.BlockDone})
	require.ErrorContains(t, err, "first input refused")
	assert.Equal(t, first, f.execution(id, "A"))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM sessions`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM session_inbox`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM run_blocks`))
	_, err = f.db.ExecContext(t.Context(), `DROP TRIGGER fail_input`)
	require.NoError(t, err)
	f.end(id, "A", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "B").State)
}

func TestEndBlock_TwoEndsAtOnceStartOneJoin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("ABC", ">A", ">B", "A>C", "B>C")), nil)
	ready := make(chan struct{})
	results := make(chan error, 2)
	for _, block := range []string{"A", "B"} {
		execution := f.execution(id, block)
		go func() {
			<-ready
			_, err := f.store.EndBlock(t.Context(), execution.ID, pipeline.Output{State: controllerapi.BlockDone})
			results <- err
		}()
	}
	close(ready)
	for range 2 {
		require.NoError(t, <-results)
	}
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "C").State)
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM run_blocks WHERE block = 'C'`))
	assert.Equal(t, 3, f.count(`SELECT COUNT(*) FROM sessions`))
	assert.NotNil(t, f.message(id, "C"))
}
