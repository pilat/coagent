package daemon

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldSubagentStop struct {
	agent.Server
	first      bool
	stopped    chan struct{}
	disconnect chan context.CancelFunc
	calls      *atomic.Int32
	requests   chan uint64
}

type stopDeadlineEnvironment struct {
	environment.Service
	release <-chan struct{}
}

type stopDeadlineProgram struct {
	environment.Agent
	release <-chan struct{}
}

func TestScenario_AStopSubagentCallLetsItsLostAgentLeave(t *testing.T) {
	for _, cause := range []string{"broken stream", "overdue stop"} {
		t.Run(cause, func(t *testing.T) {
			childEntered := make(chan struct{})
			childRelease := make(chan struct{})
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				return stoppedChildLossReply(messages, childEntered, childRelease)
			}})
			t.Cleanup(func() { closeOnce(childRelease) })
			stopped := make(chan struct{})
			disconnect := make(chan context.CancelFunc, 1)
			requests := make(chan uint64, 1)
			releaseKill := make(chan struct{})
			t.Cleanup(func() { closeOnce(releaseKill) })
			if cause == "overdue stop" {
				h.mgr.agents.environments = &stopDeadlineEnvironment{
					Service: h.mgr.agents.environments,
					release: releaseKill,
				}
			}
			var first atomic.Bool
			var calls atomic.Int32
			h.decorateAgent = func(server agent.Server) agent.Server {
				return &heldSubagentStop{
					Server:     server,
					first:      first.CompareAndSwap(false, true),
					stopped:    stopped,
					disconnect: disconnect,
					calls:      &calls,
					requests:   requests,
				}
			}
			collector := h.collect()
			root := h.send("start and stop a background child", nil)
			waitForScenarioSignal(t, stopped, "child stop is waiting on its agent")
			previous := h.treeAgent(root)
			require.NotNil(t, previous)
			t.Cleanup(func() { h.mgr.agents.server.End(previous.token, agentserver.ErrAgentEnded) })
			link := h.waitLink(root, "stop-loss-child")
			if cause == "broken stream" {
				receiveRetirementValue(t, disconnect)()
			} else {
				markSubagentStopOverdue(t, h, root, link.ChildID, previous.token, requests)
				closeOnce(releaseKill)
			}
			select {
			case <-previous.gone:
			case <-time.After(5 * time.Second):
				t.Fatal("agent could not leave its own stop_subagent call")
			}
			h.waitAnswer(root, "parent resumed after the lost stop")
			assert.Equal(t, sessionwire.SessionStatusStopped, h.session(link.ChildID).Status)
			assert.Equal(t, sessionwire.SubagentStateStopped, h.link(link.ChildID).State)
			assert.False(t, h.mgr.HasActiveLoop(link.ChildID))
			assert.False(t, h.mgr.processRecoveryPending(root))
			assert.Equal(t, int32(1), calls.Load())
			assert.Equal(t, maxTotal, h.mgr.runners.freeSlots())
			assert.Equal(t, 1, countToolResultsFor(h.messages(root), "stop_subagent"))
			assert.Equal(t, interruptedCallNotice, lastToolResultContent(h.messages(root), "stop_subagent"))
			assert.Zero(t, recoveryErrorCount(collector, root))
			assert.Empty(t, lossErrorRows(h, root))
			h.reply(root, "later input after the admitted stop", "later stop answer")
			assert.Equal(t, int32(1), calls.Load())
		})
	}
}

// Follow withholds acknowledgments while leaving real unary dispatch synchronous.
func (a *heldSubagentStop) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	if !a.first {
		return a.Server.Follow(ctx, consume)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.disconnect <- cancel
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetStop() != nil {
			closeOnce(a.stopped)
			return
		}
		if message.GetCancelProcesses() != nil {
			a.requests <- message.GetRequestId()
			return
		}
		consume(message)
	})
}

// StopChild counts actual transport calls so recovery cannot hide a repeated stop.
func (a *heldSubagentStop) StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error) {
	a.calls.Add(1)
	return a.Server.StopChild(ctx, parentID, childID)
}

func stoppedChildLossReply(messages []llmwire.Message, entered, release chan struct{}) *llmwire.Response {
	if hasUserContaining(messages, "HELD_STOP_CHILD") {
		closeOnce(entered)
		<-release
		return textReply("child unexpectedly finished")
	}
	if hasUserContaining(messages, "later input") {
		return textReply("later stop answer")
	}
	if hasToolResultFor(messages, "stop_subagent") {
		return textReply("parent resumed after the lost stop")
	}
	if hasToolResultFor(messages, "task") {
		<-entered
		_, after, _ := strings.Cut(lastToolResultContent(messages, "task"), "subagent_id: ")
		id, _, _ := strings.Cut(after, "\n")
		return callReply("stop-loss-stop", "stop_subagent", `{"id":`+id+`}`)
	}
	return callReply("stop-loss-child", "task",
		`{"prompt":"HELD_STOP_CHILD","description":"held child","subagent_type":"general","background":true}`)
}

func markSubagentStopOverdue(t *testing.T, h *harness, root, child int64, token string, requests <-chan uint64) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		answer := make(chan error, 1)
		go func() {
			answer <- h.mgr.agents.server.CancelProcesses(ctx, root, []int64{child}, sessionwire.ProcessIntentSessionStopped)
		}()
		synctest.Wait()
		requestID := <-requests
		cancel()
		require.ErrorIs(t, <-answer, context.Canceled)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		client := agentclient.New(h.mgr.agents.server.Transport(), token)
		require.NoError(t, client.Answer(t.Context(), &agentv1.AnswerRequest{RequestId: requestID}))
	})
}

// StartAgent keeps the deadline's cleanup inside the virtual-time test.
func (e *stopDeadlineEnvironment) StartAgent(transport connect.Transport, token string) environment.Agent {
	return &stopDeadlineProgram{
		Agent:   e.Service.StartAgent(transport, token),
		release: e.release,
	}
}

// Kill waits until the test has removed the virtual timer from the control.
func (p *stopDeadlineProgram) Kill() {
	<-p.release
	p.Agent.Kill()
}
