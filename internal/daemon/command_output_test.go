package daemon

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestCommandOutput_KeepsRawTailsAndArrivalOrder(t *testing.T) {
	registered := strings.Repeat("registered-", 3)
	output := newCommandOutput()

	_, _ = io.WriteString(output.stdout(), "first ")
	_, _ = io.WriteString(output.stderr(), "warning "+registered+"\n\n")
	_, _ = io.WriteString(output.stdout(), "second\n")
	log, written, changed := output.takeLog()
	assert.True(t, changed)
	assert.Equal(t, "first warning "+registered+"\n\nsecond\n", string(log))
	assert.Equal(t, int64(len(log)), written)
	_, _, changed = output.takeLog()
	assert.False(t, changed)

	end := output.handedOn()
	assert.Equal(t, "first second\n", end.Text)
	assert.False(t, end.TextCut)
	assert.Equal(t, "warning "+registered+"\n\n", end.Errors)
	assert.False(t, end.ErrorsCut)

	for range 40 {
		_, _ = io.WriteString(output.stdout(), strings.Repeat("x", 10*1024))
	}
	_, _ = io.WriteString(output.stdout(), registered+strings.Repeat("y", pipelinestore.HandedOnBytes-5))
	end = output.handedOn()
	assert.True(t, end.TextCut)
	assert.Len(t, end.Text, pipelinestore.HandedOnBytes+pipelinestore.OutputMargin())
	assert.Contains(t, end.Text, registered, "the ledger receives preceding text to recognize secrets at its cut")
	log, written, _ = output.takeLog()
	assert.Len(t, log, logBytes+pipelinestore.OutputMargin())
	assert.Greater(t, written, int64(len(log)))
}
