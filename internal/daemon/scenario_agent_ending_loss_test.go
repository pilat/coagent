package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type endingLossAgent struct {
	agent.Server
	stopped    chan struct{}
	registered chan struct{}
}

func TestScenario_AnEndingOutlivesItsAgent(t *testing.T) {
	for _, command := range []string{"/stop", "/kill", "/clear", "stop_subagent"} {
		t.Run(command, func(t *testing.T) {
			if command == "stop_subagent" {
				endingLossStopsChild(t)
				return
			}
			h := newHarness(t, harnessOptions{respond: endingLossReplies})
			stopped, registered := decorateEndingLoss(h)
			collector := h.collect()
			root := h.send("hold the run before ending", nil)
			waitForScenarioSignal(t, registered, "run's process registered")
			ended := make(chan error, 1)
			go func() { ended <- h.mgr.sendToSession(h.ctx, root, command) }()
			waitForScenarioSignal(t, stopped, "agent holds the stopped run")
			assert.True(t, h.mgr.HasActiveLoop(root))
			h.loseAgent(root)
			require.NoError(t, receiveEndingLoss(t, ended))
			assert.False(t, h.mgr.HasActiveLoop(root))
			assert.False(t, h.mgr.processRecoveryPending(root))
			assert.Zero(t, recoveryErrorCount(collector, root))
			assert.Empty(t, lossErrorRows(h, root))
			assert.Empty(t, lastAssistantTextDTO(h.messages(root)))
			assertEndingLossState(t, h, root, command)
		})
	}
}

// Follow keeps runs alive until the connection is cut, as an unacknowledged stop would.
func (a *endingLossAgent) Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetStop() != nil {
			closeOnce(a.stopped)
			return
		}
		consume(message)
	})
}

// RegisterProcess exposes durable admission before the test asks for an ending.
func (a *endingLossAgent) RegisterProcess(ctx context.Context, owner int64, process sessionwire.Process) error {
	if err := a.Server.RegisterProcess(ctx, owner, process); err != nil {
		return err
	}
	closeOnce(a.registered)
	return nil
}

func decorateEndingLoss(h *harness) (chan struct{}, chan struct{}) {
	stopped := make(chan struct{})
	registered := make(chan struct{})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &endingLossAgent{
			Server:     server,
			stopped:    stopped,
			registered: registered,
		}
	}
	return stopped, registered
}

func endingLossReplies(_ string, messages []llmwire.Message) *llmwire.Response {
	if hasUserContaining(messages, "later input") {
		return textReply("later answer")
	}
	if hasToolResultFor(messages, "bash") {
		return textReply("the ended turn ran unexpectedly")
	}
	return callReply("ending-loss-bash", "bash", `{"command":"sleep 60"}`)
}

func endingLossStopsChild(t *testing.T) {
	registered := make(chan struct{})
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "LOSS_STOP_CHILD") {
			return callReply("ending-child-bash", "bash", `{"command":"sleep 60"}`)
		}
		if hasToolResultFor(messages, "stop_subagent") {
			return textReply("parent continued after the stop")
		}
		if hasToolResultFor(messages, "task") {
			<-registered
			_, after, _ := strings.Cut(lastToolResultContent(messages, "task"), "subagent_id: ")
			id, _, _ := strings.Cut(after, "\n")
			return callReply("ending-child-stop", "stop_subagent", `{"id":`+id+`}`)
		}
		return callReply("ending-child", "task",
			`{"prompt":"LOSS_STOP_CHILD","description":"held child","subagent_type":"general","background":true}`)
	}})
	t.Cleanup(func() { closeOnce(registered) })
	stopped := make(chan struct{})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &endingLossAgent{
			Server:     server,
			stopped:    stopped,
			registered: registered,
		}
	}
	collector := h.collect()
	root := h.send("start and stop the held child", nil)
	waitForScenarioSignal(t, stopped, "child's stopped run is held")
	link := h.linkByCall(root, "ending-child")
	require.NotNil(t, link)
	h.loseAgent(root)
	h.waitAnswer(root, "parent continued after the stop")
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(link.ChildID).Status)
	assert.Equal(t, sessionwire.SubagentStateStopped, h.link(link.ChildID).State)
	assert.False(t, h.mgr.HasActiveLoop(link.ChildID))
	assert.Zero(t, h.parentDeliveries(root, link.ChildID))
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.Empty(t, lossErrorRows(h, root))
	assert.Equal(
		t,
		1,
		h.countOutbox(root, func(content string) bool { return content == "parent continued after the stop" }),
	)
	assert.Equal(t, "Stopped by user.", lastToolResultContent(h.messages(link.ChildID), "bash"))
}

func assertEndingLossState(t *testing.T, h *harness, root int64, command string) {
	t.Helper()
	if command == "/stop" {
		assert.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
		assert.Equal(t, "Stopped by user.", lastToolResultContent(h.messages(root), "bash"))
		assert.Equal(t, 1, h.countOutbox(root, func(content string) bool {
			return strings.HasPrefix(content, "⏸️ Session stopped\nCancelled background processes:")
		}))
		h.reply(root, "later input", "later answer")
		return
	}
	assert.NotNil(t, h.session(root).KilledAt)
	if command == "/kill" {
		assert.Equal(t, 1, h.countOutbox(root, func(content string) bool {
			return strings.HasPrefix(content, "Session killed. Cancelled background processes:")
		}))
		require.ErrorContains(t, h.mgr.sendToSession(h.ctx, root, "later input"), "killed")
		return
	}
	replacement, err := h.store.ResolveReplacement(h.ctx, root)
	require.NoError(t, err)
	require.NotEqual(t, root, replacement)
	assert.Equal(t, 1, h.countOutbox(replacement, func(content string) bool { return content == "Session cleared." }))
	h.reply(replacement, "later input", "later answer")
}

func receiveEndingLoss(t *testing.T, answer <-chan error) error {
	t.Helper()
	select {
	case result := <-answer:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("ending did not complete after its agent was lost")
		return nil
	}
}
