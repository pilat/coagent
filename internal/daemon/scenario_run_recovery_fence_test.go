package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

type answerFenceStore struct {
	Store
	trees   *treeLocks
	session int64
	free    chan bool
}

func (s *answerFenceStore) Answer(ctx context.Context, session int64) (string, bool, error) {
	if session == s.session {
		unlock, free := s.trees.tryLock(session)
		if free {
			unlock()
		}
		s.free <- free
	}

	return s.Store.Answer(ctx, session)
}

func TestHarnessScenario_RecoveredBlockSettlesUnderItsTreeFence(t *testing.T) {
	for _, recovery := range []string{"recovered tree", "boot pass"} {
		t.Run(recovery, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			id, session := loseEnd(t, h)
			keepEnds(t, h)
			probe := &answerFenceStore{
				Store: h.mgr.store, trees: h.mgr.trees, session: session, free: make(chan bool, 1),
			}
			h.mgr.store = probe
			if recovery == "boot pass" {
				require.NoError(t, h.mgr.recoverRuns(h.ctx))
			} else {
				h.mgr.resumeRecoveredTree(session)
			}
			select {
			case free := <-probe.free:
				assert.False(t, free, "settlement must hold the session's tree fence")
			case <-time.After(5 * time.Second):
				t.Fatal("recovery never read the stored answer")
			}
			h.waitRun(id, controllerapi.RunSucceeded)
			assert.Equal(t, 1, h.execution(id, "Next").Attempt)
		})
	}
}
