package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestTreeAgents_AStopDeadlineDoesNotCount(t *testing.T) {
	cases := []struct {
		name   string
		cause  error
		losses int
	}{
		{
			name:   "stop deadline",
			cause:  agentserver.ErrStopOverdue,
			losses: 2,
		},
		{
			name:   "unexpected end",
			cause:  errors.New("connection broke"),
			losses: 3,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			token, err := h.mgr.agents.server.Open(root, sessionwire.Tree{})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(h.ctx)
			t.Cleanup(cancel)
			followed := make(chan error, 1)
			client := agentclient.New(h.mgr.agents.server.Transport(), token)
			go func() { followed <- client.Follow(ctx, func(*agentv1.AttachResponse) {}) }()
			h.waitUntil("phantom agent attached", func() bool { return h.mgr.agents.server.Attached(token) })
			entry := &treeAgent{
				token:   token,
				vacated: make(chan struct{}),
				gone:    make(chan struct{}),
			}
			lost := make(chan int64, 1)
			h.mgr.agents.mu.Lock()
			h.mgr.agents.byRoot[root] = entry
			h.mgr.agents.losses[root] = 2
			h.mgr.agents.lost = func(rootID int64, gone <-chan struct{}) { lost <- rootID }
			h.mgr.agents.mu.Unlock()
			h.mgr.agents.leave(root, entry, test.cause)
			assert.True(t, h.mgr.processRecoveryPending(root))
			assert.Nil(t, h.treeAgent(root))
			select {
			case rootID := <-lost:
				assert.Equal(t, root, rootID)
			default:
				t.Fatal("an attached agent's loss did not invoke the sweep")
			}
			h.mgr.agents.mu.Lock()
			assert.Equal(t, test.losses, h.mgr.agents.losses[root])
			h.mgr.agents.mu.Unlock()
			select {
			case <-entry.gone:
			default:
				t.Fatal("leave did not release its waiters")
			}
			require.Error(t, receiveEndingLoss(t, followed))
		})
	}
}
