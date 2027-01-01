package pipelinestore

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
)

type fixture struct {
	t       testing.TB
	db      *sql.DB
	store   *Store
	project int64
	workDir string
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	db, err := migrate.OpenDB(t.Context(), filepath.Join(t.TempDir(), "pipelines.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)
	sessions := sessionstore.NewStore(db)
	f := &fixture{t: t, db: db, workDir: filepath.Join(t.TempDir(), "work")}
	f.project, err = sessions.GetOrCreateProject(t.Context(), f.workDir)
	require.NoError(t, err)
	f.store = NewStore(db, sessions, func(model, effort string) (string, string, error) {
		return "on-" + model, effort, nil
	}, time.Now)
	return f
}

func (f *fixture) save(definition controllerapi.Pipeline) controllerapi.Pipeline {
	f.t.Helper()
	require.Empty(f.t, pipeline.Validate(definition,
		func(string, string) error { return nil }, func(string) error { return nil }, schedule.Check))
	saved, problems, err := f.store.SavePipeline(f.t.Context(), f.project, definition)
	require.NoError(f.t, err)
	require.Empty(f.t, problems)
	return saved
}

func oneAIBlock(settings controllerapi.AISettings) controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Name:        "Ask",
		Inputs:      []controllerapi.PipelineInput{{Name: "task", Required: true}, {Name: "note"}},
		Blocks:      []controllerapi.Block{{Name: "Answer", Kind: controllerapi.BlockKindAI, AI: &settings}},
		Connections: []controllerapi.Connection{{To: "Answer"}},
	}
}
