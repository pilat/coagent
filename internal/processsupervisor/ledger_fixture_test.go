package processsupervisor

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ Ledger = (*testLedger)(nil)

type Store = backgroundprocess.Store

type fixtureStore struct {
	Store
	db       *sql.DB
	sessions *sessionstore.Store
}

type testLedger struct {
	store  Store
	reject testFence
}

func (l *testLedger) RegisterProcess(ctx context.Context, sessionID int64, process sessionwire.Process) error {
	if l.reject != nil {
		release, err := l.reject(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("register process: %w", err)
		}
		release()
	}
	process.SessionID = sessionID
	process.RootSessionID = 1
	if sessionID == 4 {
		process.RootSessionID = sessionID
	}
	return l.store.InsertProcess(ctx, process)
}

func (l *testLedger) UpdateProcessOutput(ctx context.Context, _ int64, id string, size int64) error {
	return l.store.UpdateOutputSize(ctx, id, size)
}

func (l *testLedger) AdvertiseProcess(ctx context.Context, _ int64, id string) (bool, error) {
	return l.store.Advertise(ctx, id, time.Now())
}

func (l *testLedger) FinalizeProcess(
	ctx context.Context,
	_ int64,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	process, _, err := l.store.Finalize(ctx, id, end)
	return process, err
}

func (l *testLedger) ListRunningProcesses(ctx context.Context, sessionID int64) ([]sessionwire.Process, error) {
	processes, err := l.store.ListRunningBySessions(ctx, []int64{sessionID})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(processes, func(process sessionwire.Process) bool {
		return process.AdvertisedAt == nil
	}), nil
}

func (l *testLedger) GetProcess(ctx context.Context, sessionID int64, id string) (sessionwire.Process, error) {
	process, err := l.store.GetProcess(ctx, id)
	if err != nil {
		return process, err
	}
	if process.SessionID != sessionID {
		return sessionwire.Process{}, sessionwire.ErrProcessNotFound
	}
	return process, nil
}

func newFixtureStore(db *sql.DB, sessions *sessionstore.Store) Store {
	return &fixtureStore{Store: backgroundprocess.NewStore(db, sessions), db: db, sessions: sessions}
}

func processInputs(ctx context.Context, ledger Store, sessionID int64) ([]*sessionwire.InboxInput, error) {
	return ledger.(*fixtureStore).sessions.ListPending(ctx, sessionID)
}
