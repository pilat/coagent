package session

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestToolTrailCall_KeepsABatchOneCall(t *testing.T) {
	t.Parallel()

	call := llmwire.ToolCall{
		ID:        "batch-id",
		Name:      "batch",
		Arguments: []byte(`{"calls":[{"tool":"ls","params":{"path":"."}}]}`),
	}

	assert.Equal(t, TrailCall{ID: call.ID, Name: "batch"}, ToolTrailCall(call, nil, ""))
}
