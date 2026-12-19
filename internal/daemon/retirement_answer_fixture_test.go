package daemon

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Holding the retirement answer exposes the full finalization-to-delivery interval.
type retirementAnswerGate struct {
	agent.Server
	child    *atomic.Int64
	requests sync.Map
	held     atomic.Bool
	entered  chan struct{}
	release  chan struct{}
}

func (g *retirementAnswerGate) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return g.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if retire := message.GetRetireSession(); retire != nil && retire.GetSessionId() == g.child.Load() {
			g.requests.Store(message.GetRequestId(), true)
		}
		consume(message)
	})
}

func (g *retirementAnswerGate) Answer(ctx context.Context, requestID uint64,
	previews map[string]sessionwire.OutputPreview, err error,
) error {
	_, retirement := g.requests.LoadAndDelete(requestID)
	if retirement && g.held.CompareAndSwap(false, true) {
		close(g.entered)
		<-g.release
	}
	return g.Server.Answer(ctx, requestID, previews, err)
}
