package daemon

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

var _ environment.Agent = (*failedLaunchAgent)(nil)

type agentLossFixture struct {
	*harness
	root      int64
	requests  chan struct{}
	release   chan struct{}
	starts    atomic.Int32
	collector *eventCollector
}

type failedLaunchAgent struct {
	done  chan struct{}
	cause error
}

func (*failedLaunchAgent) Started() <-chan struct{} {
	started := make(chan struct{})
	close(started)
	return started
}

type failedLaunchEnvironment struct {
	environment.Service
	h       *harness
	root    int64
	cause   error
	failing atomic.Bool
	done    chan struct{}
	started chan *treeAgent
}

type failedLaunchOpeningStore struct {
	Store
	environment *failedLaunchEnvironment
	held        atomic.Bool
}

type lossReportStore struct {
	Store
	agents    *treeAgents
	exhausted chan bool
}

// Done models a program that never establishes its control stream.
func (a *failedLaunchAgent) Done() <-chan struct{} {
	return a.done
}

// Err preserves the launch cause after the program has returned.
func (a *failedLaunchAgent) Err() error {
	return a.cause
}

func (*failedLaunchAgent) Stale() bool { return false }

// Kill releases a fixture held before its launch failure.
func (a *failedLaunchAgent) Kill() {
	closeOnce(a.done)
}

// StartAgent can fail before the server has opened or activated a run.
func (e *failedLaunchEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	if !e.failing.Load() {
		return e.Service.StartAgent(tree, token)
	}
	entry := e.h.treeAgent(e.root)
	e.started <- entry
	return &failedLaunchAgent{
		done:  e.done,
		cause: e.cause,
	}
}

// LoadActiveMessages holds construction until End has stored the launch failure.
func (s *failedLaunchOpeningStore) LoadActiveMessages(ctx context.Context, id int64) ([]*transcript.Message, error) {
	if s.held.Load() {
		return s.Store.LoadActiveMessages(ctx, id)
	}
	entry := s.environment.h.treeAgent(s.environment.root)
	if entry == nil {
		select {
		case entry = <-s.environment.started:
		default:
			return s.Store.LoadActiveMessages(ctx, id)
		}
	}
	if !s.held.CompareAndSwap(false, true) {
		return s.Store.LoadActiveMessages(ctx, id)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case <-entry.gone:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return s.Store.LoadActiveMessages(ctx, id)
}

// RecordSessionStartFailure checks that a visible error already permits the next retry.
func (s *lossReportStore) RecordSessionStartFailure(ctx context.Context, id int64, message string) (bool, error) {
	reported, err := s.Store.RecordSessionStartFailure(ctx, id, message)
	if reported && err == nil {
		s.exhausted <- s.agents.exhausted(id)
	}
	return reported, err
}

func newAgentLossFixture(t *testing.T) *agentLossFixture {
	t.Helper()
	s := &agentLossFixture{
		requests: make(chan struct{}, 16),
		release:  make(chan struct{}),
	}
	s.harness = newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		s.requests <- struct{}{}
		<-s.release
		return textReply("resumed after agent loss")
	}})
	t.Cleanup(func() { closeOnce(s.release) })
	s.collector = s.collect()
	s.agentConnections.observe = func(agent.Server, string) { s.starts.Add(1) }
	s.root = s.send("keep this turn through an agent loss", nil)
	waitForScenarioSignal(t, s.requests, "first agent's provider request")
	return s
}

func installFailedLaunch(t *testing.T, h *harness, root int64, cause string) *failedLaunchEnvironment {
	t.Helper()
	e := &failedLaunchEnvironment{
		Service: h.mgr.environments,
		h:       h,
		root:    root,
		cause:   errors.New(cause),
		done:    make(chan struct{}),
		started: make(chan *treeAgent, 16),
	}
	e.failing.Store(true)
	h.mgr.environments = e
	h.mgr.agents.environments = e
	t.Cleanup(func() { closeOnce(e.done) })
	return e
}

func lossErrorRows(h *harness, root int64) []string {
	var messages []string
	for _, row := range h.outbox(root) {
		if strings.HasPrefix(row.Content, "⚠️ Session error:") {
			messages = append(messages, row.Content)
		}
	}
	return messages
}

func lossRecoveryProcess(t *testing.T, s *agentLossFixture) sessionwire.Process {
	t.Helper()
	process := plantRecoveryProcess(t, s.harness, s.root, "agent loss recovery", false)
	require.NoError(t, s.store.UpdateSessionStatus(s.ctx, s.root, sessionwire.SessionStatusActive))
	return process
}

func assertLossInputRecoverable(t *testing.T, h *harness, root int64) {
	t.Helper()
	pending, err := h.store.ListPending(h.ctx, root)
	require.NoError(t, err)
	accepted, err := h.store.HasAcceptedInput(h.ctx, root)
	require.NoError(t, err)
	require.True(t, len(pending) > 0 || accepted)
}
