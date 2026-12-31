package daemon

import (
	"context"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/pipelinestore"
)

type commandJoinProbe struct {
	started         chan struct{}
	ending          chan struct{}
	finish          chan struct{}
	release         chan struct{}
	gone            chan struct{}
	calls           atomic.Int32
	naturalOnCancel bool
}

type commandLoopFixture struct {
	h      *harness
	id     int64
	origin string
	next   string
	before int64
	probe  *commandJoinProbe
}

type commandBusyBoxEnvironment struct {
	*changedBoxEnvironment
	image string
	gone  <-chan struct{}
}

func (e *commandBusyBoxEnvironment) RemoveBox(ctx context.Context, ref environment.BoxRef, withHome bool) error {
	if e.busy(ref.Image) {
		return environment.ErrBoxInUse
	}

	return e.changedBoxEnvironment.RemoveBox(ctx, ref, withHome)
}

func (e *commandBusyBoxEnvironment) ReplaceBox(ctx context.Context, ref environment.BoxRef) error {
	if e.busy(ref.Image) {
		return environment.ErrBoxInUse
	}

	return e.changedBoxEnvironment.ReplaceBox(ctx, ref)
}

func (e *commandBusyBoxEnvironment) busy(image string) bool {
	select {
	case <-e.gone:
		return false
	default:
		return image == e.image
	}
}

func newCommandJoinProbe(t *testing.T) *commandJoinProbe {
	t.Helper()
	probe := &commandJoinProbe{
		started: make(chan struct{}), ending: make(chan struct{}), finish: make(chan struct{}),
		release: make(chan struct{}), gone: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(probe.release) })

	return probe
}

func (p *commandJoinProbe) run(ctx context.Context, _ environment.Command, _, _ io.Writer) (int, error) {
	if p.calls.Add(1) > 1 {
		return 0, nil
	}

	defer close(p.gone)
	close(p.started)

	var natural bool
	select {
	case <-p.finish:
		natural = true
	case <-ctx.Done():
		natural = p.naturalOnCancel
	}

	close(p.ending)
	<-p.release
	if natural {
		return 0, nil
	}

	return -1, ctx.Err()
}

func commandOnlyDefinition() controllerapi.Pipeline {
	return pipelineOf([]controllerapi.Block{bashBlock("Build", "build")}, after("", "Build"))
}

func committedCommand(t *testing.T, h *harness) pipelinestore.Progress {
	t.Helper()
	saved := h.savePipeline(commandOnlyDefinition())
	progress, err := h.mgr.pipelines.StartRun(h.ctx, pipelinestore.Launch{PipelineID: saved.ID})
	require.NoError(t, err)
	require.Len(t, progress.Commands, 1)

	return progress
}

func newCommandLoop(t *testing.T, round bool) commandLoopFixture {
	t.Helper()
	probe := newCommandJoinProbe(t)
	h := newHarness(
		t,
		harnessOptions{runCommand: probe.run, respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "FAIL_TARGET") {
				return &llmwire.Response{Text: "failed", FinishType: llmwire.FinishUnknown}
			}

			return textReply("ready")
		}},
	)
	t.Cleanup(func() { closeOnce(probe.release) })
	definition := commandLoopDefinition(round, true)
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, probe.started, "command in the loop")
	origin := "I"
	next := "Z"
	if round {
		origin = "T"
		next = "T"
		h.waitBlock(id, "M", controllerapi.BlockFailed)
	}

	return commandLoopFixture{h: h, id: id, origin: origin, next: next, before: h.execution(id, next).ID, probe: probe}
}

func commandLoopDefinition(round, commandL bool) controllerapi.Pipeline {
	definition := stopJoinDefinition(round)
	for index, block := range definition.Blocks {
		if (block.Name == "L") == commandL {
			script := ":"
			if block.Name == "M" {
				script = "exit 1"
			}

			definition.Blocks[index] = bashBlock(block.Name, script)
		}
	}

	return definition
}
