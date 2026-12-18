package agentserver

import (
	"context"
	"sync"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolProcesses struct {
	mu         sync.Mutex
	process    sessionwire.Process
	registered sessionwire.Process
	end        sessionwire.ProcessEnd
}

func (p *protocolProcesses) InsertProcess(_ context.Context, process sessionwire.Process) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.registered = process
	return nil
}

func (p *protocolProcesses) GetProcess(context.Context, string) (sessionwire.Process, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.process, nil
}

func (p *protocolProcesses) ListRunningBySessions(context.Context, []int64) ([]sessionwire.Process, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return []sessionwire.Process{p.process}, nil
}

func (p *protocolProcesses) Advertise(context.Context, string, time.Time) (bool, error) {
	return true, nil
}

func (p *protocolProcesses) Finalize(
	_ context.Context,
	_ string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.end = end
	return p.process, true, nil
}

func (p *protocolProcesses) UpdateOutputSize(context.Context, string, int64) error {
	return nil
}
