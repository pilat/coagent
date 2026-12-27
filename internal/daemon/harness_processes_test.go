package daemon

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
)

func installScenarioProcessService(t *testing.T, h *harness) {
	t.Helper()
	h.startInboxWake()
}

func startScenarioProcess(
	t *testing.T,
	h *harness,
	ownerID, rootID int64,
	command string,
) sessionwire.Process {
	t.Helper()
	owner, err := h.store.GetSession(h.ctx, ownerID)
	require.NoError(t, err)
	process, err := h.agentSupervisor(rootID).Session(h.agentClient(rootID), owner.ProjectID, ownerID).
		Start(context.Background(), processsupervisor.Spec{
			ToolCallID: "process-call",
			Deadline:   30 * time.Second, Advertise: true,
		}, func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "sh", "-c", command), nil
		})
	require.NoError(t, err)
	return process.Record()
}

func (h *harness) agentSupervisor(rootID int64) *processsupervisor.Supervisor {
	h.t.Helper()
	h.agentClient(rootID)
	tree := h.treeAgent(rootID)
	require.NotNil(h.t, tree)
	var supervisor *processsupervisor.Supervisor
	h.waitUntil("agent process supervisor connected", func() bool {
		h.agentConnections.mu.Lock()
		defer h.agentConnections.mu.Unlock()
		supervisor = h.agentConnections.processes[tree.token]
		return supervisor != nil
	})
	return supervisor
}
