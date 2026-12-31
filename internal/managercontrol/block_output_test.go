package managercontrol

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestAppBlockOutput_StaysInScope(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	_, err := f.store.GetOrCreateProject(t.Context(), f.q)
	require.NoError(t, err)
	owner := f.factory.ForManager("owner")
	saved, problems, err := owner.SavePipeline(t.Context(), f.q, controllerapi.Pipeline{
		Name:        "Build",
		Blocks:      []controllerapi.Block{{Name: "Make", Kind: controllerapi.BlockKindBash, Script: "make"}},
		Connections: []controllerapi.Connection{{To: "Make"}},
	})
	require.NoError(t, err)
	require.Empty(t, problems)
	run, err := owner.StartRun(t.Context(), controllerapi.RunStart{PipelineID: saved.ID, IdempotencyKey: "1"})
	require.NoError(t, err)
	details, err := owner.Run(t.Context(), run)
	require.NoError(t, err)
	execution := details.Executions[0].ID
	require.NoError(t, f.backend.pipelines.SaveLog(t.Context(), execution, []byte("tail"), 4))

	output, err := owner.BlockOutput(t.Context(), execution, 10)
	require.NoError(t, err)
	assert.Equal(t, []byte("tail"), output.Content)
	allowed := f.control(t, []string{f.q})
	visible, err := allowed.BlockOutput(t.Context(), execution, 10)
	require.NoError(t, err)
	assert.Equal(t, output, visible)
	app := f.control(t, []string{f.p})
	_, err = app.BlockOutput(t.Context(), execution, 10)
	require.ErrorIs(t, err, controllerapi.ErrNoBlockOutput)
	_, unknown := app.BlockOutput(t.Context(), 999, 10)
	assert.EqualError(t, err, unknown.Error())
}
