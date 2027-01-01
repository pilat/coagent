package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

func TestScenario_AReadWithAReplacementCycleIsUnavailable(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	fixture := seedOperatorReads(t, h, root)
	newest := clearScenarioRoot(t, h, root)
	_, err := h.db.ExecContext(t.Context(), `UPDATE session_outbox SET session_id = ?
		WHERE type = 'session_replaced' AND json_extract(attributes, '$.old_session_id') = ?`, root, root)
	require.NoError(t, err)
	core, logs := observer.New(zap.WarnLevel)
	ctx := logger.ToContext(t.Context(), zap.New(core))
	_, err = toolCallController(t, h).OutputFile(ctx, root, fixture.outputID, 0, 100)
	require.ErrorIs(t, err, controllerapi.ErrUnavailable)
	warnings := logs.All()
	require.Len(t, warnings, 1)
	assert.Equal(t, "resolve_read_root", warnings[0].Message)
	assert.Equal(t, "session replacement cycle", warnings[0].ContextMap()["error"])
	assert.Nil(t, h.treeAgent(root))
	assert.Nil(t, h.treeAgent(newest))
}
