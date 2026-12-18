package processsupervisor

import (
	"context"

	"github.com/pilat/coagent/internal/sessionwire"
)

type blockingFinalizeStore struct {
	Store
	entered chan struct{}
	release chan struct{}
}

type blockingInsertStore struct {
	Store
	reached chan sessionwire.Process
	proceed chan struct{}
}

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
