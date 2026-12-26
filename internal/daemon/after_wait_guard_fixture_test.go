package daemon

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

var _ Store = (*afterWaitRecoveryStore)(nil)

type afterWaitRecoveryStore struct {
	Store
	selected chan []int64
}

type waitingRootFixture struct {
	*harness
	root      int64
	mode      string
	rootCalls atomic.Int64
	leafCalls chan struct{}
	release   chan struct{}
}

func observeAfterWaitSweep(h *harness) <-chan []int64 {
	selected := make(chan []int64, 1)
	h.mgr.store = &afterWaitRecoveryStore{Store: h.mgr.store, selected: selected}
	return selected
}

func waitAfterWaitSweep(t *testing.T, h *harness, root int64, selected <-chan []int64) {
	t.Helper()
	ids := receiveRetirementValue(t, selected)
	if slices.Contains(ids, root) {
		h.waitUntil("the recovered root finishes its run and park", func() bool {
			return h.session(root).Status != sessionwire.SessionStatusActive &&
				!h.mgr.HasActiveLoop(root) && !h.mgr.parks.active(root)
		})
	}
}

func reopenAfterWaitGuard(t *testing.T, f *afterWaitFixture, calls *atomic.Int64) *harness {
	t.Helper()
	opts := f.opts
	opts.dbPath = snapshotAfterWait(t, f.harness)
	f.shutdown()
	closeOnce(f.release)
	opts.respond = func(string, []llmwire.Message) *llmwire.Response {
		calls.Add(1)
		return textReply("unexpected extra model call")
	}
	h := newHarness(t, opts)
	selected := observeAfterWaitSweep(h)
	require.NoError(t, h.mgr.Start(h.ctx))
	waitAfterWaitSweep(t, h, f.root, selected)
	return h
}

func newWaitingRootFixture(t *testing.T, mode string) *waitingRootFixture {
	t.Helper()
	f := &waitingRootFixture{
		mode:      mode,
		leafCalls: make(chan struct{}, 16),
		release:   make(chan struct{}),
	}
	f.harness = newHarness(t, harnessOptions{respond: f.respond})
	t.Cleanup(func() { closeOnce(f.release) })
	f.root = f.send("wait for every producer", nil)
	if mode != "sleep" {
		waitForScenarioSignal(t, f.leafCalls, "the slow child's provider request")
	}
	f.waitUntil("the root is waiting for its remaining producer", func() bool {
		return f.session(f.root).Status == sessionwire.SessionStatusSuspended && !f.mgr.HasActiveLoop(f.root) &&
			(mode != "partial" || toolResultForCallID(f.messages(f.root), "a") != nil)
	})
	return f
}

func (f *waitingRootFixture) respond(_ string, messages []llmwire.Message) *llmwire.Response {
	switch {
	case hasUserContaining(messages, "FAST"):
		return textReply("fast result")
	case hasUserContaining(messages, "SLOW"):
		f.leafCalls <- struct{}{}
		<-f.release
		return textReply("slow result")
	}
	f.rootCalls.Add(1)
	if hasToolResultFor(messages, tool.IDTask) || hasToolResultFor(messages, tool.IDSleep) {
		return textReply("root finished waiting")
	}
	if f.mode == "sleep" {
		return callReply("sleep", tool.IDSleep, `{"duration":"1h","reason":"wait for the timer"}`)
	}
	response := afterWaitTask("b", "SLOW")
	if f.mode == "partial" {
		response.ToolCalls = append(afterWaitTask("a", "FAST").ToolCalls, response.ToolCalls...)
	}
	return response
}

func (f *waitingRootFixture) cut(t *testing.T, cut string) *harness {
	t.Helper()
	h := f.harness
	var selected <-chan []int64
	if cut == "agent loss" {
		selected = observeAfterWaitSweep(h)
		h.loseAgent(f.root)
	} else {
		opts := f.opts
		if cut == "crash" {
			opts.dbPath = snapshotAfterWait(t, h)
		}
		h.shutdown()
		h = newHarness(t, opts)
		selected = observeAfterWaitSweep(h)
		require.NoError(t, h.mgr.Start(h.ctx))
	}
	if f.mode != "sleep" {
		waitForScenarioSignal(t, f.leafCalls, "the slow child's request after recovery")
	}
	waitAfterWaitSweep(t, h, f.root, selected)
	return h
}

func (s *afterWaitRecoveryStore) ListSessionsWithRecoverableInput(ctx context.Context) ([]int64, error) {
	ids, err := s.Store.ListSessionsWithRecoverableInput(ctx)
	select {
	case s.selected <- ids:
	case <-ctx.Done():
	}
	return ids, err
}
