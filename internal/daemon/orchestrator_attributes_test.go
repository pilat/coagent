package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/orchestrator"
)

// Clearing preserves spawn authority without granting it to human-created roots.
func TestSpawnedByCopiesAcrossClear(t *testing.T) {
	h := newAppHarness(t)
	caller := modeRoot(t, h)
	_, path := registerScenarioProject(t, h, "owned")
	spawned, _, err := (orchestratorHost{s: h.mgr}).SpawnSession(h.ctx, caller, orchestrator.SpawnRequest{
		Project: path,
		Prompt:  "do work",
	})
	require.NoError(t, err)
	assert.Equal(t, caller, controllerapi.SpawnedBy(h.session(spawned).Attributes))
	replacement := clearScenarioRoot(t, h, spawned)
	assert.Equal(t, caller, controllerapi.SpawnedBy(h.session(replacement).Attributes))
	human := h.createRoot(nil)
	assert.Zero(t, controllerapi.SpawnedBy(h.session(human).Attributes))
	humanReplacement := clearScenarioRoot(t, h, human)
	assert.Zero(t, controllerapi.SpawnedBy(h.session(humanReplacement).Attributes))
}
