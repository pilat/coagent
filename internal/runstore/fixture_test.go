package runstore

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
)

type (
	documents = pipelinestore.Store
	ledger    = Store
)

// stores lets a test save a pipeline, walk its run and read both through one value.
type stores struct {
	*documents
	*ledger
	settle pipelinestore.SettleModel
	now    func() time.Time
}

type fixture struct {
	t        testing.TB
	path     string
	db       *sql.DB
	sessions *sessionstore.Store
	store    *stores
	project  int64
	workDir  string
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	f := &fixture{t: t, path: filepath.Join(t.TempDir(), "runs.db"), workDir: filepath.Join(t.TempDir(), "work")}
	f.open()
	t.Cleanup(func() { _ = f.db.Close() })
	provider, err := migrate.NewProvider(f.db)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)
	f.project, err = f.sessions.GetOrCreateProject(t.Context(), f.workDir)
	require.NoError(t, err)
	return f
}

// open reads the same file with new stores, as a server that starts does.
func (f *fixture) open() {
	f.t.Helper()
	if f.db != nil {
		require.NoError(f.t, f.db.Close())
	}
	db, err := migrate.OpenDB(f.t.Context(), f.path)
	require.NoError(f.t, err)
	f.db = db
	f.sessions = sessionstore.NewStore(db)
	f.store = newStores(db, f.sessions)
}

func newStores(db *sql.DB, sessions *sessionstore.Store) *stores {
	s := &stores{
		settle: func(model, effort string) (string, string, error) { return "on-" + model, effort, nil },
		now:    time.Now,
	}
	settle := func(model, effort string) (string, string, error) { return s.settle(model, effort) }
	s.documents = pipelinestore.NewStore(db, sessions, settle, func() time.Time { return s.now() })
	s.ledger = NewStore(db, sessions, settle)
	return s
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

func (f *fixture) count(query string) int {
	f.t.Helper()
	var count int
	require.NoError(f.t, f.db.QueryRowContext(f.t.Context(), query).Scan(&count))
	return count
}

func oneAIBlock(settings controllerapi.AISettings) controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Name:        "Ask",
		Inputs:      []controllerapi.PipelineInput{{Name: "task", Required: true}, {Name: "note"}},
		Blocks:      []controllerapi.Block{{Name: "Answer", Kind: controllerapi.BlockKindAI, AI: &settings}},
		Connections: []controllerapi.Connection{{To: "Answer"}},
	}
}
