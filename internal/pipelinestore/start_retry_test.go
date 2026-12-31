package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestStartRun_ARepeatedKeySurvivesPipelineRemoval(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	launch := Launch{
		PipelineID: f.save(pipelinetest.Connected("A", ">A")).ID,
		StartedBy:  controllerapi.StartedByOperator, Key: "operator:first run",
	}
	first, err := f.store.StartRun(t.Context(), launch)
	require.NoError(t, err)
	require.NoError(t, f.store.RemovePipeline(t.Context(), launch.PipelineID))
	repeated, err := f.store.StartRun(t.Context(), launch)
	require.NoError(t, err)
	assert.Equal(t, first, repeated)
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM runs`))
	assert.Equal(t, 1, f.count(`SELECT COUNT(*) FROM sessions`))
}
