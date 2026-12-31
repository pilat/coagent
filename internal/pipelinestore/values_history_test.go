package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

const repairValuesMessage = "text={{F}}\nstatus={{F.status}}\nerrors={{F.errors}}\njson={{F.json.note}}"

func TestEndBlock_ASkippedRoundKeepsTheLastRealOutput(t *testing.T) {
	for _, state := range []controllerapi.BlockState{
		controllerapi.BlockDone, controllerapi.BlockFailed, controllerapi.BlockStopped,
	} {
		t.Run(string(state), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			id := f.start(f.save(repairWithValues()), nil)
			f.end(id, "L", controllerapi.BlockFailed, "needs repair")
			_, err := f.store.EndBlock(t.Context(), f.execution(id, "F").ID, pipeline.Output{
				State: state, Text: `{"note":"changed x.go"}`, Reason: "repair notes",
			})
			require.NoError(t, err)
			if state == controllerapi.BlockStopped {
				_, err = f.store.RunAgain(t.Context(), id, "L")
				require.NoError(t, err)
			}
			f.end(id, "L", controllerapi.BlockDone, "lint passed")
			message := f.message(id, "P").RawContent
			assert.Contains(t, message, "text=<block_output block=\"F\">\n{\"note\":\"changed x.go\"}")
			assert.Contains(t, message, "status="+string(state)+"\n")
			assert.Contains(t, message, "errors=<block_output block=\"F\" part=\"errors\">\nrepair notes")
			assert.Contains(t, message, "json=<block_output block=\"F\" part=\"json.note\">\nchanged x.go")
		})
	}
}

func TestEndBlock_AnOnlySkippedBlockHasNoValues(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(repairWithValues()), nil)
	f.end(id, "L", controllerapi.BlockDone, "lint passed")
	message := f.message(id, "P").RawContent
	assert.Contains(t, message, "status=\n")
	assert.Contains(t, message, "text=<block_output block=\"F\">\n(This block has not run.)")
	assert.Contains(t, message, "errors=<block_output block=\"F\" part=\"errors\">\n(This block has not run.)")
	assert.Contains(t, message, "json=<block_output block=\"F\" part=\"json.note\">\n(This block has not run.)")
}

func repairWithValues() controllerapi.Pipeline {
	definition := pipelinetest.Connected("LPF", ">L", "L>P", "L!F/3", "F*L")
	definition.Blocks[1].AI.Message = repairValuesMessage
	return definition
}
