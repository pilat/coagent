package daemon

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
)

type followUpCancellationScenario struct {
	*harness
	root          int64
	caller        int64
	child         int64
	childID       atomic.Int64
	failed        atomic.Bool
	parentEntered chan struct{}
	parentRelease chan struct{}
	retiring      chan struct{}
	release       chan struct{}
	returned      chan error
	finalized     chan struct{}
	linksProbe    *followUpCancellationLinks
}

func newFollowUpCancellationScenario(t *testing.T, failed, middle bool) *followUpCancellationScenario {
	t.Helper()
	s := &followUpCancellationScenario{
		parentEntered: make(chan struct{}),
		parentRelease: make(chan struct{}),
		retiring:      make(chan struct{}),
		release:       make(chan struct{}),
		returned:      make(chan error, 1),
		finalized:     make(chan struct{}),
	}
	s.failed.Store(failed)
	s.harness = newHarness(t, harnessOptions{
		dbPath:  filepath.Join(t.TempDir(), "follow-up-cancellation.db"),
		respond: s.respond,
	})
	settled := make(chan struct{})
	s.mgr.store = &followUpCancellationStore{Store: s.mgr.store, settled: settled}
	t.Cleanup(func() {
		closeOnce(settled)
		closeOnce(s.parentRelease)
		closeOnce(s.release)
	})
	s.decorateAgent = func(server agent.Server) agent.Server {
		return &followUpCancellationAgent{
			Server:   server,
			child:    &s.childID,
			failed:   &s.failed,
			retiring: s.retiring,
			release:  s.release,
			returned: s.returned,
			settled:  settled,
		}
	}
	s.linksProbe = &followUpCancellationLinks{
		Store:   s.links,
		child:   &s.childID,
		entered: make(chan struct{}),
		waking:  make(chan struct{}),
	}
	s.mgr.links = s.linksProbe
	s.root = s.createRoot(nil)
	s.caller = s.root
	if middle {
		s.caller = s.createChild(s.root, subagent.Link{TaskCallID: "middle-follow-up-caller"})
	}
	s.child = s.createChild(s.caller, subagent.Link{TaskCallID: "cancelled-follow-up-child"})
	s.childID.Store(s.child)
	_, err := s.store.Enqueue(s.ctx, sessionstore.Input{
		SessionID: s.caller,
		Source:    sessionwire.InputSourceUser,
		Content:   "CALLER_BEFORE_FOLLOW_UP",
	})
	require.NoError(t, err)
	require.NoError(t, s.mgr.start(s.ctx, s.caller))
	waitForScenarioSignal(t, s.parentEntered, "caller model waits before send_to_subagent")
	_, err = s.store.Enqueue(s.ctx, sessionstore.Input{
		SessionID: s.child,
		Source:    sessionwire.InputSourceUser,
		Content:   "FIRST_CANCELLATION_CHILD",
	})
	require.NoError(t, err)
	run, _, err := s.mgr.activateRun(s.ctx, &runner{
		sessionID: s.child,
		workDir:   s.workDir(),
	})
	require.NoError(t, err)
	end, err := run.Wait(s.ctx)
	require.NoError(t, err)
	require.Empty(t, end.OpenError)
	if failed {
		require.Contains(t, end.RunError, "fixture child failed before follow-up")
	} else {
		require.Empty(t, end.RunError)
	}
	unlock, err := s.mgr.lockSessionTree(s.ctx, s.child)
	require.NoError(t, err)
	deliver := s.mgr.finalizeChildLocked(s.ctx, s.child, failed, "")
	unlock()
	require.NotNil(t, deliver)
	go func() {
		deliver()
		close(s.finalized)
	}()
	waitForScenarioSignal(t, s.retiring, "child finalization awaits retirement")
	closeOnce(s.parentRelease)
	waitForScenarioSignal(t, s.linksProbe.entered, "parent follow-up reaches terminal delivery")
	s.crossFence()
	return s
}

func (s *followUpCancellationScenario) crossFence() {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	unlock, err := s.mgr.lockSessionTree(ctx, s.child)
	require.NoError(s.t, err, "retirement waits must release the fence")
	unlock()
}

func (s *followUpCancellationScenario) wakeChild() <-chan error {
	s.t.Helper()
	done := make(chan error, 1)
	ctx := context.WithValue(s.ctx, followUpCancellationRead{}, "async")
	go func() { done <- s.mgr.inputReady(ctx, s.child) }()
	waitForScenarioSignal(s.t, s.linksProbe.waking, "async wake also waits for retirement")
	s.crossFence()
	return done
}

func (s *followUpCancellationScenario) respond(_ string, messages []llmwire.Message) *llmwire.Response {
	if hasUserContaining(messages, "FIRST_CANCELLATION_CHILD") {
		if hasUserContaining(messages, "CANCELLED_CHILD_FOLLOW_UP") {
			s.t.Error("a cancelled follow-up reached the child's model")
		}
		if hasUserContaining(messages, "EXPLICIT_CHILD_FOLLOW_UP") {
			return textReply("explicit child follow-up answered")
		}
		return textReply("first cancellation child outcome")
	}
	if hasUserContaining(messages, "CALLER_NEXT_INPUT") || hasUserContaining(messages, "ROOT_PROGRESS") {
		return textReply("caller continues after stop")
	}
	if hasUserContaining(messages, "CALLER_BEFORE_FOLLOW_UP") && !hasToolResultFor(messages, tool.IDSendToSubagent) {
		closeOnce(s.parentEntered)
		<-s.parentRelease
		return callReply("cancelled-child-follow-up", tool.IDSendToSubagent,
			fmt.Sprintf(`{"id":%d,"message":"CANCELLED_CHILD_FOLLOW_UP"}`, s.childID.Load()))
	}
	return textReply("caller received the outcome")
}

func childCompletionCount(messages []llmwire.Message, childID int64) int {
	count := 0
	marker := fmt.Sprintf("child_id: %d\n", childID)
	for _, message := range messages {
		if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<subagent_completion>") &&
			strings.Contains(message.Content, marker) {
			count++
		}
	}
	return count
}
