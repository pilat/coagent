package daemon

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/subagent"
)

type retirementOrderGate struct {
	agent.Server
	links    subagent.Store
	observed <-chan struct{}
}

func (g *retirementOrderGate) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return g.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		retire := message.GetRetireSession()
		if retire == nil {
			consume(message)
			return
		}

		link, err := g.links.GetLink(ctx, retire.GetSessionId())
		if err != nil || link == nil || link.DeliveredAt == 0 {
			consume(message)
			return
		}

		// A prematurely delivered outcome must reach the model before retirement can hide the reversal.
		go func() {
			select {
			case <-g.observed:
				consume(message)
			case <-ctx.Done():
			}
		}()
	})
}
