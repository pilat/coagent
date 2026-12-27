package agent

import (
	"context"
	"sync"

	"github.com/pilat/coagent/internal/sessionwire"
)

type processFinalization struct {
	end    sessionwire.ProcessEnd
	ctxErr error
}

type processServer struct {
	*scriptedServer
	mu        sync.Mutex
	process   sessionwire.Process
	finalized chan processFinalization
	release   chan struct{}
}

func (s *processServer) RegisterProcess(_ context.Context, _ int64, process sessionwire.Process) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.process = process
	return nil
}

func (*processServer) UpdateProcessOutput(context.Context, int64, string, int64) error {
	return nil
}

func (s *processServer) FinalizeProcess(ctx context.Context, _ int64, _ string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	s.finalized <- processFinalization{end: end, ctxErr: ctx.Err()}
	<-s.release
	s.mu.Lock()
	defer s.mu.Unlock()
	s.process.State = sessionwire.IntentToState(end.HostIntent)
	s.process.HostIntent = end.HostIntent
	return s.process, nil
}

func (*processServer) ListRunningProcesses(context.Context, int64) ([]sessionwire.Process, error) {
	return nil, nil
}

func (s *processServer) GetProcess(context.Context, int64, string) (sessionwire.Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.process, nil
}
