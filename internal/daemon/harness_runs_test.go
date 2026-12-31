package daemon

import (
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func aiBlock(name, message string) controllerapi.Block {
	return controllerapi.Block{
		Name: name, Kind: controllerapi.BlockKindAI, AI: &controllerapi.AISettings{Message: message},
	}
}

func after(from, to string) controllerapi.Connection {
	return controllerapi.Connection{From: from, To: to}
}

func (h *harness) savePipeline(definition controllerapi.Pipeline) controllerapi.Pipeline {
	h.t.Helper()
	if definition.Name == "" {
		definition.Name = "Test"
	}
	saved, problems, err := h.mgr.SavePipeline(h.ctx, h.projectID, definition)
	require.NoError(h.t, err)
	require.Empty(h.t, problems)
	return saved
}

func (h *harness) startRun(definition controllerapi.Pipeline, inputs map[string]string) int64 {
	h.t.Helper()
	h.startInboxWake()
	id, err := h.mgr.StartRun(h.ctx, controllerapi.RunStart{
		PipelineID: h.savePipeline(definition).ID, Inputs: inputs,
	}, controllerapi.StartedByOperator)
	require.NoError(h.t, err)
	return id
}

func (h *harness) runDetails(id int64) controllerapi.RunDetails {
	h.t.Helper()
	details, err := h.mgr.pipelines.Run(h.ctx, id)
	require.NoError(h.t, err)
	return details
}

// execution returns the newest carrying-out of the block, else that it was skipped, or a zero one.
func (h *harness) execution(runID int64, block string) controllerapi.BlockExecution {
	h.t.Helper()
	var newest controllerapi.BlockExecution
	for _, execution := range h.runDetails(runID).Executions {
		if execution.Block == block && (newest.ID == 0 || execution.State != controllerapi.BlockSkipped) {
			newest = execution
		}
	}
	return newest
}

// waitWalk outlasts several blocks: each AI block on the way starts an agent of its own.
func (h *harness) waitWalk(label string, cond func() bool) {
	h.t.Helper()
	require.Eventually(h.t, cond, time.Minute, 10*time.Millisecond, "timed out waiting for: %s", label)
}

func (h *harness) waitRun(id int64, state controllerapi.RunState) controllerapi.RunDetails {
	h.t.Helper()
	h.waitWalk("run is "+string(state), func() bool { return h.runDetails(id).Run.State == state })
	return h.runDetails(id)
}

func (h *harness) waitBlock(runID int64, block string, state controllerapi.BlockState) controllerapi.BlockExecution {
	h.t.Helper()
	h.waitWalk(block+" is "+string(state), func() bool { return h.execution(runID, block).State == state })
	return h.execution(runID, block)
}

// servedRunIDs returns the run of each root as both session lists tell it to a client.
func (h *harness) servedRunIDs() map[int64]int64 {
	h.t.Helper()
	control := newTestController(h.mgr).ForManager("owner")
	runs := make(map[int64]int64)
	sessions, err := control.ListSessions(h.ctx)
	require.NoError(h.t, err)
	for _, session := range sessions {
		runs[session.ID] = session.RunID
	}
	summaries, err := control.(controllerapi.ChatFocusController).ChatSessions(h.ctx, "")
	require.NoError(h.t, err)
	for _, summary := range summaries {
		require.Equal(h.t, runs[summary.ID], summary.RunID)
	}
	return runs
}
