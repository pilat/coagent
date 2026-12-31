package pipelinestore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
)

func TestBlockOutput_MasksWholeAndSplitValues(t *testing.T) {
	secret := strings.Repeat("registered-", 3)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f := newFixture(t)
	id := f.start(f.save(commandPipeline()), nil)
	execution := f.execution(id, "Make").ID
	log := "before " + secret + " after"
	require.NoError(t, f.store.SaveLog(t.Context(), execution, []byte(log), int64(len(log)+19)))
	for name, tc := range map[string]struct {
		limit   int
		want    string
		omitted int64
	}{
		"whole": {limit: len(log), want: "before [REDACTED] after", omitted: 19},
		"split": {limit: len(secret)/2 + len(" after"), want: " after", omitted: int64(19 + len("before ") + len(secret))},
	} {
		t.Run(name, func(t *testing.T) {
			output, err := f.store.BlockOutput(t.Context(), execution, tc.limit)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(output.Content))
			assert.Equal(t, tc.omitted, output.OmittedBytes)
		})
	}
}
