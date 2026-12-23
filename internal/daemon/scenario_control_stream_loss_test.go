package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type controlStreamLossAgent struct {
	agent.Server
	cut    chan<- context.CancelFunc
	killed <-chan struct{}
}

type controlStreamLossEnvironment struct {
	environment.Service
	launches atomic.Int32
	killed   chan struct{}
}

type controlStreamLossProgram struct {
	environment.Agent
	killed chan struct{}
}

func TestScenario_AControlStreamLossContinuesTheTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "executions")
	command := "echo once >> '" + path + "'; sleep 60"
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "bash") {
			return textReply("the detached turn continued")
		}
		return callReply("detached-bash", "bash", `{"command":`+mustQuoteJSON(command)+`}`)
	}})
	cut := make(chan context.CancelFunc, 1)
	killed := make(chan struct{})
	t.Cleanup(func() { closeOnce(killed) })
	var first atomic.Bool
	h.decorateAgent = func(server agent.Server) agent.Server {
		if first.CompareAndSwap(false, true) {
			return &controlStreamLossAgent{
				Server: server,
				cut:    cut,
				killed: killed,
			}
		}
		return server
	}
	environments := &controlStreamLossEnvironment{
		Service: h.mgr.environments,
		killed:  killed,
	}
	h.mgr.environments = environments
	h.mgr.agents.environments = environments
	collector := h.collect()
	root := h.send("run once through the control stream", nil)
	h.waitUntil("command wrote its line before the stream is cut", func() bool {
		data, err := os.ReadFile(path)
		return err == nil && len(data) > 0
	})
	previous := h.treeAgent(root)
	require.NotNil(t, previous)
	select {
	case disconnect := <-cut:
		disconnect()
	case <-time.After(5 * time.Second):
		t.Fatal("the agent did not open its control stream")
	}
	waitForScenarioSignal(t, killed, "the supervisor notices the control stream loss")
	waitForControlStreamTurn(t, h, collector, root)
	h.waitUntil("the replacement launch has been counted", func() bool {
		return environments.launches.Load() == 2
	})
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "once\n", string(data))
	assert.Equal(t, interruptedCallNotice, lastToolResultContent(h.messages(root), "bash"))
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.EqualValues(t, 2, environments.launches.Load())
	assert.NotSame(t, previous, h.treeAgent(root))
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, "the detached turn continued"))
}

// Follow keeps unary calls usable after this control stream is cut.
func (a *controlStreamLossAgent) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.cut <- cancel
	return a.Server.Follow(ctx, consume)
}

// ReportRunEnd follows the supervisor's loss decision, rather than racing it.
func (a *controlStreamLossAgent) ReportRunEnd(ctx context.Context, id int64, report sessionwire.RunEnd) error {
	<-a.killed
	return a.Server.ReportRunEnd(ctx, id, report)
}

// StartAgent exposes the first program's cancellation without cutting unary calls.
func (e *controlStreamLossEnvironment) StartAgent(transport connect.Transport, token string) environment.Agent {
	program := e.Service.StartAgent(transport, token)
	if e.launches.Add(1) == 1 {
		return &controlStreamLossProgram{
			Agent:  program,
			killed: e.killed,
		}
	}
	return program
}

// Kill releases the report only after the control stream's loss is known.
func (p *controlStreamLossProgram) Kill() {
	closeOnce(p.killed)
	p.Agent.Kill()
}

func waitForControlStreamTurn(t *testing.T, h *harness, collector *eventCollector, root int64) {
	t.Helper()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for lastAssistantTextDTO(h.messages(root)) != "the detached turn continued" || h.mgr.HasActiveLoop(root) {
		if recoveryErrorCount(collector, root) != 0 {
			t.Fatalf(
				"control stream loss reported a session error: %s",
				strings.Join(visibleEventMessages(collector.snapshot(), root), "\n"),
			)
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatal("the turn did not continue after losing only its control stream")
		}
	}
}
