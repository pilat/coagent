package managercontrol

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestSavePipeline_NeedsARegisteredProject(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	_, _, err := f.factory.ForManager("owner").SavePipeline(t.Context(), f.p, controllerapi.Pipeline{Name: "x"})
	require.ErrorContains(t, err, "no project at")
}

func TestAppPipelines_StayInScope(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	inside, outside := f.pipeline(t, f.p), f.pipeline(t, f.q)
	app := f.control(t, []string{f.p})

	listed, err := app.ListPipelines(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, inside.ID, listed[0].ID)
	listed, err = app.ListPipelines(t.Context(), f.q)
	require.NoError(t, err)
	assert.Empty(t, listed)

	_, _, err = app.SavePipeline(t.Context(), f.p, inside)
	var denied controllerapi.OperatorRefusalError
	require.ErrorAs(t, err, &denied)
	require.EqualError(t, err, "save pipeline: an app cannot change pipelines")
	err = app.RemovePipeline(t.Context(), outside.ID)
	require.ErrorAs(t, err, &denied)
	require.EqualError(t, err, "remove pipeline: an app cannot remove pipelines")
	require.NoError(t, f.factory.ForManager("owner").RemovePipeline(t.Context(), outside.ID))
}

func TestCreateProject_RegistersAnExistingFolder(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	owner := f.factory.ForManager("owner")
	folder := filepath.Join(t.TempDir(), "mine")
	require.NoError(t, os.Mkdir(folder, 0o700))
	file := filepath.Join(folder, "file")
	require.NoError(t, os.WriteFile(file, []byte("document"), 0o600))

	created, err := owner.CreateProject(t.Context(), controllerapi.ProjectCreateData{WorkDir: folder + "/"})
	require.NoError(t, err)
	assert.Equal(t, folder, created.Path)
	assert.Equal(t, "mine", created.Name)
	again, err := owner.CreateProject(t.Context(), controllerapi.ProjectCreateData{WorkDir: folder})
	require.NoError(t, err)
	assert.Equal(t, created.ID, again.ID)

	for name, data := range map[string]controllerapi.ProjectCreateData{
		"missing": {WorkDir: filepath.Join(folder, "gone")}, "named": {WorkDir: folder, Name: "other"},
		"temporary": {WorkDir: folder, Temporary: true},
		"file":      {WorkDir: file}, "relative": {WorkDir: "."},
	} {
		_, err := owner.CreateProject(t.Context(), data)
		require.Error(t, err, name)
	}
	assert.NoDirExists(t, filepath.Join(folder, "gone"))
	_, err = f.control(t, nil).CreateProject(t.Context(), controllerapi.ProjectCreateData{WorkDir: folder})
	require.EqualError(t, err, "an app cannot create projects")
}

// SavePipeline and the other changes go straight to the ledger; the daemon's part has its own scenarios.
func (b *appTestBackend) SavePipeline(
	ctx context.Context, projectID int64, definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	return b.pipelines.SavePipeline(ctx, projectID, definition)
}

func (b *appTestBackend) RemovePipeline(ctx context.Context, id int64) error {
	return b.pipelines.RemovePipeline(ctx, id)
}

func (f *appFixture) pipeline(t *testing.T, workDir string) controllerapi.Pipeline {
	t.Helper()
	_, err := f.store.GetOrCreateProject(t.Context(), workDir)
	require.NoError(t, err)
	saved, problems, err := f.factory.ForManager("owner").
		SavePipeline(t.Context(), workDir, pipelinetest.Connected("A", ">A"))
	require.NoError(t, err)
	require.Empty(t, problems)
	assert.Equal(t, workDir, saved.WorkDir)
	return saved
}
