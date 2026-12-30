package managercontrol

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSavePipeline_CannotMoveAnotherProjectsPipeline(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	first := f.pipeline(t, f.p)
	_, err := f.store.GetOrCreateProject(t.Context(), f.q)
	require.NoError(t, err)
	candidate := first
	candidate.Name = "Other project"
	_, problems, err := f.factory.ForManager("owner").SavePipeline(t.Context(), f.q, candidate)
	require.ErrorContains(t, err, "the pipeline was changed after you opened it")
	assert.Empty(t, problems)
	stored, err := f.backend.pipelines.Pipeline(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, first, stored)
	listed, err := f.factory.ForManager("owner").ListPipelines(t.Context(), f.q)
	require.NoError(t, err)
	assert.Empty(t, listed)
}
