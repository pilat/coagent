package processsupervisor

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/sessionwire"
)

type recordIntentFailStore struct {
	Store
	failID string
}
type blockingFinalizeStore struct {
	Store
	entered chan struct{}
	release chan struct{}
}
type (
	listRunningFailStore  struct{ Store }
	getProcessFailStore   struct{ Store }
	listTreeFailStore     struct{ Store }
	listSessionsFailStore struct{ Store }
	blockingInsertStore   struct {
		Store
		reached          chan sessionwire.Process
		proceed          chan struct{}
		failRecordIntent bool
	}
)

func (s *blockingFinalizeStore) Finalize(
	ctx context.Context,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, bool, error) {
	close(s.entered)
	<-s.release
	return s.Store.Finalize(ctx, id, end)
}

func (s *blockingInsertStore) InsertProcess(ctx context.Context, process sessionwire.Process) error {
	s.reached <- process
	<-s.proceed

	return s.Store.InsertProcess(ctx, process)
}

func (s *blockingInsertStore) RecordIntent(
	ctx context.Context,
	id string,
	intent sessionwire.ProcessIntent,
) (bool, error) {
	if s.failRecordIntent {
		return false, errors.New("injected shutdown intent failure")
	}

	return s.Store.RecordIntent(ctx, id, intent)
}

func (listRunningFailStore) ListRunning(context.Context) ([]sessionwire.Process, error) {
	return nil, errors.New("injected list failure")
}

func (listTreeFailStore) ListRunningByRoot(context.Context, int64) ([]sessionwire.Process, error) {
	return nil, errors.New("injected tree list failure")
}

func (listSessionsFailStore) ListRunningBySessions(context.Context, []int64) ([]sessionwire.Process, error) {
	return nil, errors.New("injected session list failure")
}

func (getProcessFailStore) GetProcess(context.Context, string) (sessionwire.Process, error) {
	return sessionwire.Process{}, errors.New("injected get failure")
}

func (s *recordIntentFailStore) RecordIntent(
	ctx context.Context,
	id string,
	intent sessionwire.ProcessIntent,
) (bool, error) {
	if id == s.failID {
		return false, errors.New("injected intent failure")
	}

	return s.Store.RecordIntent(ctx, id, intent)
}
