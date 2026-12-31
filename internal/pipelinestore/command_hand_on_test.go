package pipelinestore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
)

func TestEndBlock_MasksCommandTextErrorsReasonAndLog(t *testing.T) {
	secret := strings.Repeat("registered-", 3)
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f := newFixture(t)
	id := f.start(f.save(commandThenAnswer()), nil)
	execution := f.execution(id, "Build")
	tail := strings.Repeat("y", HandedOnBytes-5)
	text := strings.Repeat("x", OutputMargin()) + secret + tail
	require.NoError(t, f.store.SaveLog(t.Context(), execution.ID, []byte(text), int64(len(text)+10)))
	_, err := f.store.EndBlock(t.Context(), execution.ID, pipeline.Output{
		State:   controllerapi.BlockDone,
		Text:    text,
		TextCut: true,
		Errors:  secret + "\n\n",
		Reason:  text,
	})
	require.NoError(t, err)
	var output, errors, reason string
	var outputCut bool
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT output, errors, reason, output_cut FROM run_blocks WHERE id = ?`, execution.ID).
		Scan(&output, &errors, &reason, &outputCut))
	assert.Equal(t, tail, output)
	maskedReason := logger.Redact(text)
	assert.Equal(t, maskedReason[len(maskedReason)-HandedOnBytes:], reason)
	assert.Equal(t, logger.Redact(secret), errors)
	assert.True(t, outputCut)
	message := f.message(id, "Tell").RawContent
	assert.NotContains(t, message, secret)
	assert.Contains(t, message, `part="log" cut="the beginning is missing">`+"\n"+tail)
	assert.Contains(t, message, `part="errors">`+"\n"+logger.Redact(secret))
}

func TestEndBlock_KeepsTheCommandsExistingTailFlags(t *testing.T) {
	f := newFixture(t)
	id := f.start(f.save(commandThenAnswer()), nil)
	_, err := f.store.EndBlock(t.Context(), f.execution(id, "Build").ID, pipeline.Output{
		State: controllerapi.BlockDone, Text: "tail", TextCut: true, Errors: "warning", ErrorsCut: true,
	})
	require.NoError(t, err)
	message := f.message(id, "Tell").RawContent
	assert.Contains(t, message, `block="Build" cut="the beginning is missing">`)
	assert.Contains(t, message, `part="errors" cut="the beginning is missing">`)
}

func commandThenAnswer() controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Name: "Build",
		Blocks: []controllerapi.Block{
			{Name: "Build", Kind: controllerapi.BlockKindBash, Script: "build"},
			{Name: "Tell", Kind: controllerapi.BlockKindAI, AI: &controllerapi.AISettings{
				Message: "{{Build}} {{Build.errors}} {{Build.log}}",
			}},
		},
		Connections: []controllerapi.Connection{{To: "Build"}, {From: "Build", To: "Tell"}},
	}
}
