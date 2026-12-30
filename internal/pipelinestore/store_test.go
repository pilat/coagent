package pipelinestore

import (
	"database/sql"
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestSavePipeline_KeepsSeveralAndRefusesAStaleRevision(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	none, err := f.store.Pipelines(t.Context(), f.workDir)
	require.NoError(t, err)
	assert.Empty(t, none, "a project starts with none")

	first := f.save(oneAIBlock(controllerapi.AISettings{Message: "{{input.task}}", Model: "m"}))
	assert.Equal(t, int64(1), first.Revision)
	second := f.save(pipelinetest.Connected("A", ">A"))

	next := f.save(withMessage(first, "first tab's change"))
	assert.Equal(t, int64(2), next.Revision)
	_, _, err = f.store.SavePipeline(t.Context(), f.project, withMessage(first, "second tab's change"))
	require.ErrorIs(t, err, controllerapi.ErrPipelineChanged)

	listed, err := f.store.Pipelines(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, []int64{first.ID, second.ID}, []int64{listed[0].ID, listed[1].ID})
	assert.Equal(t, "on-m", listed[0].Blocks[0].RunningModel)
	assert.Equal(t, f.workDir, listed[0].WorkDir)
	assert.Equal(t, next.Blocks[0].AI, listed[0].Blocks[0].AI)
	assert.Equal(t, next.Revision, listed[0].Revision)
}

func TestRemovePipeline_FreesTheName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(pipelinetest.Connected("A", ">A"))

	require.NoError(t, f.store.RemovePipeline(t.Context(), saved.ID))
	var document string
	var removedAt sql.NullTime
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT definition, removed_at FROM pipelines WHERE id = ?`, saved.ID).Scan(&document, &removedAt))
	want, err := json.Marshal(saved)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), document)
	assert.True(t, removedAt.Valid)
	assert.False(t, removedAt.Time.IsZero())
	require.ErrorIs(t, f.store.RemovePipeline(t.Context(), saved.ID), controllerapi.ErrNoPipeline)
	_, err = f.store.Pipeline(t.Context(), saved.ID)
	require.ErrorIs(t, err, controllerapi.ErrNoPipeline)
	assert.NotEqual(t, saved.ID, f.save(pipelinetest.Connected("A", ">A")).ID)
}

func TestSavePipeline_NewDocumentsStartAtRevisionOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("A", ">A")
	definition.Revision = 42
	saved := f.save(definition)
	assert.Equal(t, int64(1), saved.Revision)
	stored, err := f.store.Pipeline(t.Context(), saved.ID)
	require.NoError(t, err)
	assert.Equal(t, saved.Revision, stored.Revision)
}

func TestSavePipeline_RefusesATakenName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := pipelinetest.Connected("A", ">A")
	f.save(definition)
	_, problems, err := f.store.SavePipeline(t.Context(), f.project, definition)
	require.NoError(t, err)
	assert.Equal(t, []controllerapi.PipelineProblem{{
		Text: `The project already has a pipeline named "Test".`,
	}}, problems)
}

func withMessage(definition controllerapi.Pipeline, message string) controllerapi.Pipeline {
	definition.Blocks = slices.Clone(definition.Blocks)
	settings := definition.Blocks[0].Settings()
	settings.Message = message
	definition.Blocks[0].AI = &settings
	return definition
}
