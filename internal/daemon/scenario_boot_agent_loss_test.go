package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type bootRecoveryGate struct {
	mu          sync.Mutex
	rootA       int64
	rootB       int64
	heldA       bool
	readCalls   int
	entered     chan int64
	release     chan struct{}
	readEntered chan struct{}
	readRelease chan struct{}
}

type bootRecoveryAgent struct {
	agent.Server
	gate     *bootRecoveryGate
	requests map[uint64]int64
}

func TestScenario_ABootLossDoesNotSettleAResumedTreesFreshCall(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.txt")
	require.NoError(t, os.WriteFile(path, []byte("fresh boot call result"), 0o600))
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if !hasUserContaining(messages, "first boot tree") {
			return textReply("second boot tree continued")
		}
		if hasToolResultFor(messages, "read") {
			return textReply("resumed tree kept its fresh call")
		}
		return callReply("boot-fresh-call", "read", `{"file_path":`+mustQuoteJSON(path)+`}`)
	}
	first := newHarness(t, harnessOptions{respond: respond})
	rootA := first.createRoot(nil)
	rootB := first.createRoot(nil)
	processA := plantRecoveryProcess(t, first, rootA, "first boot tree", false)
	processB := plantRecoveryProcess(t, first, rootB, "second boot tree", false)
	second := first.restart(nil)
	gate := &bootRecoveryGate{
		rootA:       rootA,
		rootB:       rootB,
		entered:     make(chan int64, 4),
		release:     make(chan struct{}),
		readEntered: make(chan struct{}, 4),
		readRelease: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(gate.release) })
	t.Cleanup(func() { closeOnce(gate.readRelease) })
	second.decorateAgent = func(server agent.Server) agent.Server {
		return &bootRecoveryAgent{
			Server:   server,
			gate:     gate,
			requests: make(map[uint64]int64),
		}
	}
	collector := second.collect()
	booted := make(chan error, 1)
	go func() { booted <- second.mgr.Start(second.ctx) }()
	firstHeld := receiveRetirementValue(t, gate.entered)
	secondHeld := receiveRetirementValue(t, gate.entered)
	held := []int64{firstHeld, secondHeld}
	assert.ElementsMatch(t, []int64{rootA, rootB}, held)
	second.loseAgent(rootA)
	waitForScenarioSignal(t, gate.readEntered, "the resumed tree's fresh read is still running")
	select {
	case err := <-booted:
		t.Fatalf("boot finished before the second tree confirmed its groups: %v", err)
	default:
	}
	assert.True(t, second.mgr.HasActiveLoop(rootA))
	assert.False(t, second.mgr.processRecoveryPending(rootA))
	assert.True(t, second.mgr.processRecoveryPending(rootB))
	closeOnce(gate.release)
	require.NoError(t, receiveEndingLoss(t, booted))
	assert.Nil(t, toolResultForCallID(second.messages(rootA), "boot-fresh-call"),
		"boot must not settle a call started by the loss worker")
	closeOnce(gate.readRelease)
	second.waitUntil("the fresh call finishes without a conflicting result", func() bool {
		return lastAssistantTextDTO(second.messages(rootA)) == "resumed tree kept its fresh call" ||
			len(lossErrorRows(second, rootA)) != 0
	})
	assert.Empty(t, lossErrorRows(second, rootA))
	assert.Zero(t, recoveryErrorCount(collector, rootA))
	assert.Contains(t, lastToolResultContent(second.messages(rootA), "read"), "fresh boot call result")
	assert.Equal(t, 1, countToolResultsFor(second.messages(rootA), "read"))
	gate.mu.Lock()
	assert.Equal(t, 1, gate.readCalls)
	gate.mu.Unlock()
	second.waitAnswer(rootA, "resumed tree kept its fresh call")
	second.waitAnswer(rootB, "second boot tree continued")
	for _, process := range []sessionwire.Process{processA, processB} {
		second.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
		assertRecoveryInputs(t, second, process.ID, 1)
	}
}

// RecordRead keeps the fresh call unresolved until boot's global sweep returns.
func (a *bootRecoveryAgent) RecordRead(
	ctx context.Context,
	owner int64,
	path string,
	record sessionwire.FileReadRecord,
) error {
	if err := a.Server.RecordRead(ctx, owner, path, record); err != nil {
		return err
	}
	if owner != a.gate.rootA {
		return nil
	}
	a.gate.mu.Lock()
	a.gate.readCalls++
	a.gate.mu.Unlock()
	a.gate.readEntered <- struct{}{}
	select {
	case <-a.gate.readRelease:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Follow exposes the two recovery waits before either tree can resume.
func (a *bootRecoveryAgent) Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		rows := message.GetRecoverProcesses().GetProcesses()
		if len(rows) != 0 {
			root := rows[0].GetRootSessionId()
			a.gate.mu.Lock()
			if root == a.gate.rootB || root == a.gate.rootA && !a.gate.heldA {
				a.requests[message.GetRequestId()] = root
				if root == a.gate.rootA {
					a.gate.heldA = true
				}
			}
			a.gate.mu.Unlock()
		}
		consume(message)
	})
}

// Answer lets a cut connection end while the other tree still blocks boot.
func (a *bootRecoveryAgent) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	a.gate.mu.Lock()
	root := a.requests[request.GetRequestId()]
	delete(a.requests, request.GetRequestId())
	a.gate.mu.Unlock()
	if root == 0 {
		return a.Server.Answer(ctx, request)
	}
	a.gate.entered <- root
	select {
	case <-a.gate.release:
		return a.Server.Answer(ctx, request)
	case <-ctx.Done():
		return ctx.Err()
	}
}
