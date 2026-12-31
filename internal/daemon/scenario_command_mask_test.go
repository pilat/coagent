package daemon

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
)

func TestHarnessScenario_CommandOutputMasksAValueAcrossItsCaptureCut(t *testing.T) {
	secret := strings.Repeat("registered-", 4000)
	tail := strings.Repeat("y", 20*1024)
	h := newHarness(
		t,
		harnessOptions{runCommand: func(_ context.Context, _ environment.Command, out, _ io.Writer) (int, error) {
			_, err := io.WriteString(out, strings.Repeat("x", logBytes)+secret+tail)
			return 0, err
		}},
	)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	id := h.startRun(commandOnlyDefinition(), nil)
	h.waitRun(id, controllerapi.RunSucceeded)
	var output string
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		`SELECT output FROM run_blocks WHERE id = ?`, h.execution(id, "Build").ID).Scan(&output))
	assert.Equal(t, tail, output, "only the suffix after the cut value is stored")
	assert.NotContains(t, output, "registered-")
}
