package pipelinestore

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestEndBlock_MasksAndBoundsWhatItStores(t *testing.T) {
	secret := strings.Repeat("registered value ", 3)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("AB", ">A", "A*B")), nil)
	first := f.execution(id, "A").ID
	raw := strings.Repeat("earlier ", HandedOnBytes) + secret + "\n"
	_, err := f.store.EndBlock(t.Context(), first, pipeline.Output{
		State: controllerapi.BlockFailed, Text: raw, Reason: raw,
	})
	require.NoError(t, err)
	var text, reason string
	var textCut, errorsCut bool
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT output, reason, output_cut, errors_cut FROM run_blocks WHERE id = ?`, first).
		Scan(&text, &reason, &textCut, &errorsCut))
	for _, value := range []string{text, reason} {
		assert.LessOrEqual(t, len(value), HandedOnBytes)
		assert.True(t, utf8.ValidString(value))
		assert.NotContains(t, value, secret, "a registered value reached the stored output")
		assert.True(t, strings.HasSuffix(value, logger.Redact(secret)))
	}
	assert.True(t, textCut)
	assert.True(t, errorsCut)
}

func TestEndBlock_JudgesOnlyTheMaskedOutput(t *testing.T) {
	secret := strings.Repeat("registered value ", 3)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f := newFixture(t)
	definition := pipelinetest.Connected("AB", ">A", "A>B")
	definition.Connections[1].Test = &controllerapi.ConnectionTest{
		Value: "{{A}}", Operator: controllerapi.TestIs, Against: logger.Redact(secret),
	}
	id := f.start(f.save(definition), nil)
	f.end(id, "A", controllerapi.BlockDone, secret)
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "B").State)
}

func TestEndBlock_KeepsExistingCutFlags(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
	first := f.execution(id, "A").ID
	_, err := f.store.EndBlock(t.Context(), first, pipeline.Output{
		State: controllerapi.BlockDone, Text: "tail", TextCut: true, Reason: "reason tail", ErrorsCut: true,
	})
	require.NoError(t, err)
	var textCut, errorsCut bool
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT output_cut, errors_cut FROM run_blocks WHERE id = ?`, first).Scan(&textCut, &errorsCut))
	assert.True(t, textCut)
	assert.True(t, errorsCut)
}
