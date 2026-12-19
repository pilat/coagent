package daemon

import (
	"context"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type enqueueAfterFinishSchedules struct {
	schedule.Service
	h *harness
}

func (s *enqueueAfterFinishSchedules) CancelPendingSleeps(ctx context.Context, sessionID int64) (int64, error) {
	_, err := s.h.store.Enqueue(ctx, sessionstore.Input{
		SessionID: sessionID,
		Source:    sessionwire.InputSourceUser,
		Content:   "after finish",
	})
	require.NoError(s.h.t, err)
	return s.Service.CancelPendingSleeps(ctx, sessionID)
}

func (h *harness) treeEnding(sessionID int64) *treeEnding {
	h.t.Helper()
	ending, err := h.mgr.lockTreeEnding(h.ctx, sessionID)
	require.NoError(h.t, err)
	return ending
}
