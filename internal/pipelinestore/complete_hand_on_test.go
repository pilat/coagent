package pipelinestore

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestEndBlock_MasksCompleteTextBeforeTakingItsTail(t *testing.T) {
	secret := strings.Repeat("registered-", 8)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	answer, err := json.Marshal(map[string]string{
		"verdict": "ready",
		"values":  strings.Repeat(secret+" ", 400),
	})
	require.NoError(t, err)
	require.Greater(t, len(answer), HandedOnBytes)
	require.Less(t, len(answer), HandedOnBytes+OutputMargin())
	masked := logger.Redact(string(answer))
	require.Less(t, len(masked), HandedOnBytes)
	for _, kind := range []controllerapi.BlockKind{controllerapi.BlockKindAI, controllerapi.BlockKindBash} {
		t.Run(string(kind), func(t *testing.T) {
			f := newFixture(t)
			definition := pipelinetest.Connected("AB", ">A", "A>B")
			if kind == controllerapi.BlockKindBash {
				definition.Blocks[0] = controllerapi.Block{Name: "A", Kind: kind, Script: "build"}
			}
			definition.Blocks[1].AI.Message = "{{A.json.verdict}} {{A.log}}"
			id := f.start(f.save(definition), nil)
			require.NoError(t, f.store.SaveLog(t.Context(), f.execution(id, "A").ID, answer, int64(len(answer))))
			_, err := f.store.EndBlock(t.Context(), f.execution(id, "A").ID, pipeline.Output{
				State:  controllerapi.BlockDone,
				Text:   string(answer),
				Errors: string(answer),
				Reason: string(answer),
			})
			require.NoError(t, err)
			require.Contains(t, f.message(id, "B").RawContent, "\nready\n")
			assertCompleteHandedOn(t, f, id, masked)
		})
	}
}

func assertCompleteHandedOn(t *testing.T, f *fixture, runID int64, masked string) {
	t.Helper()
	var output, errors, reason string
	var outputCut, errorsCut bool
	require.NoError(t, f.db.QueryRowContext(
		t.Context(),
		`SELECT output, errors, reason, output_cut, errors_cut FROM run_blocks WHERE id = ?`,
		f.execution(runID, "A").ID,
	).
		Scan(&output, &errors, &reason, &outputCut, &errorsCut))
	assert.Equal(t, masked, output)
	assert.Equal(t, masked, errors)
	assert.Equal(t, masked, reason)
	assert.False(t, outputCut)
	assert.False(t, errorsCut)
	assert.Contains(t, f.message(runID, "B").RawContent, masked)
}
