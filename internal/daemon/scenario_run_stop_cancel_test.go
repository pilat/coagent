package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_ABlocksAcceptedStopOutlivesItsCaller(t *testing.T) {
	assertAcceptedStopOutlivesCaller(t, true)
}

func TestHarnessScenario_AnOrdinaryAcceptedStopOutlivesItsCaller(t *testing.T) {
	assertAcceptedStopOutlivesCaller(t, false)
}

func assertAcceptedStopOutlivesCaller(t *testing.T, fromRun bool) {
	t.Helper()
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	store := &heldLifecycleStore{Store: h.mgr.store, entered: make(chan struct{}), release: make(chan struct{})}
	h.mgr.store = store
	t.Cleanup(func() { closeOnce(store.release) })

	var id, session int64
	if fromRun {
		id = h.startRun(askThen(controllerapi.OnAlways), nil)
		session = h.execution(id, "Ask").SessionID
	} else {
		session = h.send("work", nil)
	}
	waitForScenarioSignal(t, entered, "working session")
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- h.mgr.sendToSession(ctx, session, "/stop") }()
	waitForScenarioSignal(t, store.entered, "accepted stop")
	cancel()
	closeOnce(store.release)
	require.NoError(t, <-finished)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	assert.False(t, h.mgr.HasActiveLoop(session))
	assert.Equal(t, 1, h.countOutbox(session, func(content string) bool {
		return strings.HasPrefix(content, sessionstore.StopTerminalContent)
	}))

	if fromRun {
		assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
		assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
		assert.Zero(t, h.execution(id, "Next").SessionID)
	}
}
