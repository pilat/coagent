package transcript

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestEstimateTokens_ImageDeltaBounded(t *testing.T) {
	base := []llmwire.Message{
		{Role: llmwire.RoleUser, Content: strings.Repeat("x", 400)},
	}
	withRef := func(size int64) []llmwire.Message {
		return []llmwire.Message{
			base[0],
			{
				Role: llmwire.RoleTool, Content: "img", ToolName: "read",
				Images: []llmwire.ImageRef{{Path: "/tmp/a.png", Mime: llmwire.MimeImagePng, Size: size}},
			},
		}
	}

	assert.Equal(t, 0, EstimateTokens(withRef(0))-EstimateTokens(base), "Size=0 is legal and free-ish")
	assert.Equal(t, 1, EstimateTokens(withRef(5))-EstimateTokens(base), "small Size charges Size/4")

	delta := EstimateTokens(withRef(1<<30)) - EstimateTokens(base)
	assert.Equal(t, 8192, delta, "huge files cap at the ceiling instead of triggering spurious compaction")
}

// Equal dimensions cost the same despite different file sizes; the measured
// patch quantum fixes this estimate at ⌈1615/28⌉ × ⌈2193/28⌉ = 58 × 79.
func TestImageTokenEstimatePatchQuantum(t *testing.T) {
	ref := llmwire.ImageRef{
		Path: "/tmp/page.png", Mime: llmwire.MimeImagePng, Size: 3_200_000,
		Width: 1615, Height: 2193,
	}

	assert.Equal(t, 4582, imageTokenEstimate(ref))
}

func TestImageTokenEstimateFallbackWithoutDimensions(t *testing.T) {
	assert.Equal(t, 0, imageTokenEstimate(llmwire.ImageRef{Size: 0}), "Size=0 stays free")
	assert.Equal(t, 1, imageTokenEstimate(llmwire.ImageRef{Size: 5}), "small files charge Size/4")
	assert.Equal(t, 8192, imageTokenEstimate(llmwire.ImageRef{Size: 1 << 30}), "huge files cap at the ceiling")
}

// TestEstimateTokensCountsToolCallArguments pins that write/edit/apply_patch file
// bodies (carried in tool-call Arguments) are part of the trigger estimate.
func TestEstimateTokensCountsToolCallArguments(t *testing.T) {
	args := []byte(strings.Repeat("x", 4000)) // ~1000 est tokens
	msgs := []llmwire.Message{{
		Role:      llmwire.RoleAssistant,
		ToolCalls: []llmwire.ToolCall{{ID: "c1", Name: "write", Arguments: args}},
	}}

	assert.Equal(t, 1000, EstimateTokens(msgs))
}

// Durable call names determine which owner must settle each unanswered call.
func TestUnresolvedStoredExternalCalls(t *testing.T) {
	tests := []struct {
		name string
		msgs []*Message
		want []PendingToolCall
	}{
		{
			name: "an unresolved external call is pending",
			msgs: []*Message{storedAssistant(`[{"id":"c1","name":"task"}]`)},
			want: []PendingToolCall{{ID: "c1", Name: tool.IDTask}},
		},
		{
			name: "an answered call is not",
			msgs: []*Message{
				storedAssistant(`[{"id":"c1","name":"task"}]`),
				storedToolResult("c1"),
			},
		},
		{
			name: "an unresolved in-loop tool is pending",
			msgs: []*Message{storedAssistant(`[{"id":"c1","name":"bash"}]`)},
			want: []PendingToolCall{{ID: "c1", Name: "bash"}},
		},
		{
			name: "a call with no id cannot be answered and is skipped",
			msgs: []*Message{storedAssistant(`[{"name":"sleep"}]`)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := UnresolvedStoredCalls(tt.msgs)
			require.NoError(t, err)
			if len(tt.want) == 0 {
				assert.Empty(t, got)
			} else {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

// Corrupt tool-call rows must fail the sweep rather than hide pending work.
func TestUnresolvedStoredExternalCalls_UndecodableRow(t *testing.T) {
	_, err := UnresolvedStoredCalls([]*Message{storedAssistant(`{`)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode tool calls")
}

func storedAssistant(toolCalls string) *Message {
	return &Message{Role: "assistant", ToolCalls: []byte(toolCalls)}
}

func storedToolResult(callID string) *Message {
	return &Message{Role: "tool", ToolCallID: callID, Content: "done"}
}
