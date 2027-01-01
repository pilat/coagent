package daemon

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type recoveryAnswerGate struct {
	mu        sync.Mutex
	requests  map[uint64]bool
	skipped   bool
	received  int
	entered   chan struct{}
	release   chan struct{}
	cancelled chan struct{}
	finish    chan struct{}
}

type recoveryGateAgent struct {
	agent.Server
	gate *recoveryAnswerGate
}

type recoveryScenario struct {
	*harness
	root      int64
	process   sessionwire.Process
	gate      *recoveryAnswerGate
	collector *eventCollector
}

func newRecoveryScenario(t *testing.T, respond func(string, []llmwire.Message) *llmwire.Response) recoveryScenario {
	t.Helper()
	h := newHarness(t, harnessOptions{respond: respond})
	s := prepareRecoveryScenario(t, h, h.createRoot(nil))
	require.NoError(t, h.mgr.Start(h.ctx))
	require.True(t, h.mgr.processRecoveryPending(s.root))
	return s
}

func prepareRecoveryScenario(t *testing.T, h *harness, root int64) recoveryScenario {
	t.Helper()
	process := plantRecoveryProcess(t, h, root, "held recovery output", false)
	require.NoError(t, os.Mkdir(process.OutputPath+".guard", 0o700))
	gate := &recoveryAnswerGate{
		requests:  make(map[uint64]bool),
		entered:   make(chan struct{}, 16),
		release:   make(chan struct{}),
		cancelled: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(gate.release) })
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &recoveryGateAgent{Server: server, gate: gate}
	}
	collector := h.collect()
	return recoveryScenario{
		harness:   h,
		root:      root,
		process:   process,
		gate:      gate,
		collector: collector,
	}
}

func (a *recoveryGateAgent) Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetRecoverProcesses() != nil {
			a.gate.mu.Lock()
			a.gate.requests[message.GetRequestId()] = a.gate.skipped
			a.gate.skipped = true
			a.gate.received++
			a.gate.mu.Unlock()
		}
		consume(message)
	})
}

func (a *recoveryGateAgent) Answer(
	ctx context.Context,
	request *agentv1.AnswerRequest,
) error {
	a.gate.mu.Lock()
	held := a.gate.requests[request.GetRequestId()]
	delete(a.gate.requests, request.GetRequestId())
	a.gate.mu.Unlock()
	if !held {
		return a.Server.Answer(ctx, request)
	}
	a.gate.entered <- struct{}{}
	select {
	case <-a.gate.release:
		return a.Server.Answer(ctx, request)
	case <-ctx.Done():
		err := a.Server.Answer(context.WithoutCancel(ctx), &agentv1.AnswerRequest{
			RequestId: request.GetRequestId(),
			Error:     "recovery agent stopped",
		})
		closeOnce(a.gate.cancelled)
		if a.gate.finish != nil {
			<-a.gate.finish
		}
		return err
	}
}

func (s recoveryScenario) releaseGuard(t *testing.T) {
	t.Helper()
	require.NoError(t, os.Rename(s.process.OutputPath+".guard", s.process.OutputPath+".guard.saved"))
}

func (s recoveryScenario) waitAttempt(sessionID int64) {
	s.waitUntil("recovery worker finished", func() bool { return !s.mgr.recoveries.active(sessionID) })
}

func sendRecoveryInput(t *testing.T, h *harness, sessionID int64, prompt string) {
	t.Helper()
	done := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- h.mgr.sendToSession(h.ctx, sessionID, prompt)
		close(done)
	}()
	waitForScenarioSignal(t, done, "input returns before recovery answers")
	require.NoError(t, <-result)
}
