package daemon

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStopChild_ARefusedWorkerReleasesTheEnding(t *testing.T) {
	h, root, child, _ := stopChildFixture(t, false)
	h.mgr.life.close()
	_, err := h.mgr.StopChild(h.ctx, root, child)
	require.ErrorIs(t, err, errDaemonShuttingDown)
	assert.Equal(t, sessionwire.SessionStatusActive, h.session(child).Status)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	ending, err := h.mgr.lockTreeEnding(ctx, child)
	require.NoError(t, err)
	ending.end()
}

func TestStopChild_AWaitingCallerCanCancel(t *testing.T) {
	h, root, child, _ := stopChildFixture(t, false)
	synctest.Test(t, func(t *testing.T) {
		defer h.shutdown()
		h.mgr.endings = &treeLocks{}
		h.mgr.trees = &treeLocks{}
		ending, err := h.mgr.lockTreeEnding(h.ctx, child)
		require.NoError(t, err)
		defer ending.end()
		ctx, cancel := context.WithCancel(t.Context())
		answer := make(chan error, 1)
		go func() {
			_, err := h.mgr.StopChild(ctx, root, child)
			answer <- err
		}()
		synctest.Wait()
		cancel()
		require.ErrorIs(t, <-answer, context.Canceled)
		assert.Equal(t, sessionwire.SessionStatusActive, h.session(child).Status)
	})
}
