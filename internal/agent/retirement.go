package agent

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func (a *Agent) retireSession(ctx context.Context, requestID uint64, sessionID int64) {
	done := make(chan struct{})

	a.mu.Lock()
	previous := a.retiring[sessionID]
	a.retiring[sessionID] = done
	a.mu.Unlock()
	a.work.Add(1)

	go a.retire(ctx, requestID, sessionID, previous, done)
}

func (a *Agent) retire(ctx context.Context, requestID uint64, sessionID int64,
	previous <-chan struct{}, done chan struct{},
) {
	defer a.work.Done()

	err := a.resources.Retire(sessionID)

	if previous != nil {
		<-previous
	}

	close(done)

	a.mu.Lock()

	if a.retiring[sessionID] == done {
		delete(a.retiring, sessionID)
	}

	a.mu.Unlock()
	a.answer(ctx, &agentv1.AnswerRequest{RequestId: requestID}, err)
}
