package builtin

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ Ledgers = (*testLedgers)(nil)

type testLedgers struct {
	schedule.Service
	sessions *sessionstore.Store
	memories memory.CuratedStore
	registry mcpstore.Store
	receipt  string
	inputID  int64
}

type ledgerFixture struct {
	db        *sql.DB
	sessions  *sessionstore.Store
	ledgers   *testLedgers
	projectID int64
	rootID    int64
}

func newLedgerFixture(ctx context.Context, t *testing.T) *ledgerFixture {
	t.Helper()
	db, err := migrate.OpenDB(ctx, filepath.Join(t.TempDir(), "ledgers.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)
	sessions := sessionstore.NewStore(db)
	projectID, err := sessions.GetOrCreateProject(ctx, t.TempDir())
	require.NoError(t, err)
	rootID := sessionstoretest.BareRoot(t, db, projectID, "priced", "", nil)
	ledgers := &testLedgers{
		Service:  schedule.NewService(schedule.NewStore(db, sessions)),
		sessions: sessions,
		memories: memory.NewCuratedStore(db),
		registry: mcpstore.NewStore(db),
	}

	return &ledgerFixture{
		db:        db,
		sessions:  sessions,
		ledgers:   ledgers,
		projectID: projectID,
		rootID:    rootID,
	}
}

func (l *testLedgers) HasPendingBackgroundWait(ctx context.Context, sessionID int64) (bool, error) {
	return l.sessions.HasPendingBackgroundWait(ctx, sessionID)
}

func (l *testLedgers) SaveMemory(ctx context.Context, sessionID int64, text string) (int64, error) {
	record, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return 0, err
	}

	return l.memories.SaveMemory(ctx, record.ProjectID, text)
}

func (l *testLedgers) DeleteMemory(ctx context.Context, sessionID int64, memoryID int64) error {
	record, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}

	return l.memories.DeleteMemory(ctx, record.ProjectID, memoryID)
}

func (l *testLedgers) ListMemories(ctx context.Context, sessionID int64) ([]sessionwire.Memory, error) {
	record, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return l.memories.ListMemoryTexts(ctx, record.ProjectID)
}
