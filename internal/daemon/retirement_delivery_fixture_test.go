package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type retirementDeliveryCall struct{}

type retirementMessageGate struct {
	agent.Server
	child   *atomic.Int64
	held    atomic.Bool
	entered chan struct{}
	release chan struct{}
}

type retirementDeliveryProbe struct {
	subagent.Store
	child   int64
	readAt  int32
	reads   atomic.Int32
	held    atomic.Bool
	entered chan struct{}
	release chan struct{}
}

type retirementParentRequest struct {
	carried bool
	exits   int
}

type retirementDeliveryScenario struct {
	*harness
	fake          *fakeMCPServer
	root          int64
	child         int64
	message       *retirementMessageGate
	probe         *retirementDeliveryProbe
	parentRelease chan struct{}
	parentStep    chan retirementParentRequest
	parentResult  chan int
	finalized     chan struct{}
}

func newRetirementDeliveryScenario(t *testing.T, async bool) *retirementDeliveryScenario {
	t.Helper()
	fake := newFakeMCPServer(t, "pong", false)
	parentEntered := make(chan struct{})
	s := &retirementDeliveryScenario{
		fake:          fake,
		parentRelease: make(chan struct{}),
		parentStep:    make(chan retirementParentRequest, 1),
		parentResult:  make(chan int, 1),
		finalized:     make(chan struct{}),
	}
	var first sync.Once
	var step sync.Once
	var result sync.Once
	s.harness = newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "DELIVERY_CHILD") {
			if hasUserContaining(messages, "DELIVERY_FOLLOW_UP") {
				return textReply("delivery follow-up answered")
			}
			return textReply("kept delivery outcome")
		}
		if hasUserContaining(messages, "DELIVERY_PARENT") && !hasToolResultFor(messages, "ls") {
			first.Do(func() { close(parentEntered) })
			<-s.parentRelease
			return callReply("delivery-parent-step", "ls", `{"path":"."}`)
		}
		carried := freshOutcomeCount(messages, "kept delivery outcome") != 0
		if hasToolResultFor(messages, "ls") {
			step.Do(func() {
				s.parentStep <- retirementParentRequest{
					carried: carried,
					exits:   fake.exitedNoFail(),
				}
			})
		}
		if carried {
			result.Do(func() { s.parentResult <- fake.exitedNoFail() })
			return textReply("parent received delivery outcome")
		}
		return textReply("parent is waiting")
	}})
	var childID atomic.Int64
	s.message = &retirementMessageGate{
		child:   &childID,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	s.decorateAgent = func(server agent.Server) agent.Server {
		s.message.Server = server
		return s.message
	}
	s.probe = &retirementDeliveryProbe{
		Store:   s.links,
		readAt:  3,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	if async {
		s.probe.readAt = 2
	}
	s.mgr.links = s.probe
	t.Cleanup(func() {
		closeOnce(s.parentRelease)
		closeOnce(s.probe.release)
		closeOnce(s.message.release)
	})
	require.NoError(t, s.mgr.mcpStore.Add(s.ctx, &s.projectID, sessionwire.MCPServer{
		Name:    "fake",
		Command: fake.path,
		Args:    fake.args(),
		Enabled: true,
	}))
	s.root = s.createRoot(nil)
	_, err := s.store.Enqueue(s.ctx, sessionstore.Input{
		SessionID: s.root,
		Source:    sessionwire.InputSourceUser,
		Content:   "DELIVERY_PARENT",
	})
	require.NoError(t, err)
	require.NoError(t, s.mgr.start(s.ctx, s.root))
	waitForScenarioSignal(t, parentEntered, "parent model call is active")
	s.child = s.createChild(s.root, subagent.Link{TaskCallID: "delivery-after-retirement"})
	childID.Store(s.child)
	s.probe.child = s.child
	_, err = s.store.Enqueue(s.ctx, sessionstore.Input{
		SessionID: s.child,
		Source:    sessionwire.InputSourceUser,
		Content:   "DELIVERY_CHILD",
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
	require.Empty(t, end.RunError)
	require.Equal(t, "kept delivery outcome", lastAssistantTextDTO(s.messages(s.child)))
	unlock, err := s.mgr.lockSessionTree(s.ctx, s.child)
	require.NoError(t, err)
	deliver := s.mgr.finalizeChildLocked(s.ctx, s.child, false, "")
	unlock()
	require.NotNil(t, deliver)
	go func() {
		deliver()
		close(s.finalized)
	}()
	waitForScenarioSignal(t, s.message.entered, "retirement message held before agent consumption")
	return s
}

func (s *retirementDeliveryScenario) input(ctx context.Context, async bool) <-chan error {
	s.t.Helper()
	ctx = context.WithValue(ctx, retirementDeliveryCall{}, true)
	if async {
		_, err := s.store.Enqueue(ctx, sessionstore.Input{
			SessionID: s.child,
			Source:    sessionwire.InputSourceAgent,
			Content:   "DELIVERY_FOLLOW_UP",
		})
		require.NoError(s.t, err)
	}
	done := make(chan error, 1)
	go func() {
		if async {
			done <- s.mgr.inputReady(ctx, s.child)
			return
		}
		_, err := s.mgr.SendToChild(ctx, s.root, s.child, "", "DELIVERY_FOLLOW_UP")
		done <- err
	}()
	waitForScenarioSignal(s.t, s.probe.entered, "terminal delivery reached the handoff")
	return done
}

func (g *retirementMessageGate) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return g.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if retire := message.GetRetireSession(); retire != nil && retire.GetSessionId() == g.child.Load() &&
			g.held.CompareAndSwap(false, true) {
			close(g.entered)
			select {
			case <-g.release:
			case <-ctx.Done():
				return
			}
		}
		consume(message)
	})
}

func (p *retirementDeliveryProbe) GetLink(ctx context.Context, id int64) (*subagent.Link, error) {
	link, err := p.Store.GetLink(ctx, id)
	if id == p.child && ctx.Value(retirementDeliveryCall{}) != nil && p.reads.Add(1) == p.readAt {
		p.pause()
	}
	return link, err
}

func (p *retirementDeliveryProbe) DeliverBackgroundCompletion(ctx context.Context, link subagent.Link,
	iterations int,
) (bool, error) {
	won, err := p.Store.DeliverBackgroundCompletion(ctx, link, iterations)
	if link.ChildID == p.child && ctx.Value(retirementDeliveryCall{}) != nil {
		p.pause()
	}
	return won, err
}

func (p *retirementDeliveryProbe) pause() {
	if p.held.CompareAndSwap(false, true) {
		close(p.entered)
		<-p.release
	}
}
