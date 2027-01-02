package runstore

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/migrate"
)

func TestRuns_FromBeforeGroupsReadAsTheyDid(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	f := &fixture{t: t, path: filepath.Join(dir, "runs.db"), workDir: dir}
	f.open()
	t.Cleanup(func() { _ = f.db.Close() })
	ctx := t.Context()
	provider, err := migrate.NewProvider(f.db)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 64)
	require.NoError(t, err)

	began := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ended := began.Add(time.Minute)
	seedRunsBeforeGroups(t, f, began, ended)

	applied, err := provider.Up(ctx)
	require.NoError(t, err)
	require.Len(t, applied, 1)

	executions := executionsBeforeGroups(began, ended)
	details := f.run(1)
	assert.Equal(t, executions, details.Executions)
	assert.Equal(t, controllerapi.Run{
		ID: 1, PipelineID: 1, PipelineName: "Check", WorkDir: dir, ProjectName: filepath.Base(dir),
		State: controllerapi.RunFailed, StartedBy: controllerapi.StartedByOperator,
		StartedAt: began, EndedAt: &ended, Executions: executions[2:],
	}, details.Run)

	progress, err := f.store.RunAgain(ctx, 1, "Lint", 0)
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)
	assert.Equal(t, "lint", progress.Commands[0].Script)
	assert.Equal(t, 4, f.execution(1, "Lint").Attempt)
	f.end(1, "Lint", controllerapi.BlockFailed, "")
	assert.Equal(t, controllerapi.BlockRunning, f.execution(1, "Lint").State, "the way back has a fresh limit")
	f.end(1, "Lint", controllerapi.BlockDone, "")
	assert.Equal(t, controllerapi.RunSucceeded, f.end(1, "Publish", controllerapi.BlockDone, ""))
}

func seedRunsBeforeGroups(t *testing.T, f *fixture, began, ended time.Time) {
	t.Helper()
	ctx := t.Context()
	project, err := f.sessions.GetOrCreateProject(ctx, f.workDir)
	require.NoError(t, err)

	const definition = `{
		"name":"Check", "blocks":[
			{"name":"Lint","kind":"bash","script":"lint"},
			{"name":"Publish","kind":"bash","script":"publish"}
		], "connections":[{"to":"Lint"},{"from":"Lint","to":"Lint","on":"failure","limit":1},
			{"from":"Lint","to":"Publish"}]
	}`
	_, err = f.db.ExecContext(ctx, `INSERT INTO pipelines (id, project_id, name, definition, revision, updated_at)
		VALUES (1, ?, 'Check', ?, 1, ?)`, project, definition, began)
	require.NoError(t, err)
	_, err = f.db.ExecContext(
		ctx,
		`INSERT INTO runs (id, pipeline_id, definition, inputs, state, started_by, created_at, ended_at)
		VALUES (1, 1, ?, '{}', 'failed', 'operator', ?, ?)`,
		definition,
		began,
		ended,
	)
	require.NoError(t, err)
	_, err = f.db.ExecContext(
		ctx,
		`INSERT INTO run_blocks (id, run_id, block, state, counted, held, dead_end, started_at, ended_at)
		VALUES (1, 1, 'Lint', 'failed', 'no', '[]', true, ?1, ?2),
		       (2, 1, 'Lint', 'failed', 'round', '["Lint"]', false, ?1, ?2),
		       (3, 1, 'Lint', 'failed', 'now', '[]', true, ?1, ?2),
		       (4, 1, 'Publish', 'skipped', 'now', '[]', false, ?2, ?2)`,
		began,
		ended,
	)
	require.NoError(t, err)
}

func executionsBeforeGroups(began, ended time.Time) []controllerapi.BlockExecution {
	return []controllerapi.BlockExecution{
		{
			ID: 1, Block: "Lint", State: controllerapi.BlockFailed, StartedAt: began, EndedAt: &ended,
			Attempt: 1, Held: []string{}, DeadEnd: true, Earlier: true,
		},
		{
			ID: 2, Block: "Lint", State: controllerapi.BlockFailed, StartedAt: began, EndedAt: &ended,
			Attempt: 2, Held: []string{"Lint"}, Earlier: true,
		},
		{
			ID: 3, Block: "Lint", State: controllerapi.BlockFailed, StartedAt: began, EndedAt: &ended,
			Attempt: 3, Held: []string{}, DeadEnd: true,
		},
		{
			ID: 4, Block: "Publish", State: controllerapi.BlockSkipped, StartedAt: ended, EndedAt: &ended,
			Held: []string{},
		},
	}
}
