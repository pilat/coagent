package session

import (
	"bytes"
	"reflect"
	"slices"

	"github.com/pilat/coagent/internal/llmwire"
)

// rawMessagesEqual compares the fields repair may touch, byte-for-byte.
func rawMessagesEqual(a, b llmwire.Message) bool {
	if a.Role != b.Role || a.Content != b.Content ||
		a.ToolCallID != b.ToolCallID || a.ToolName != b.ToolName ||
		a.ReasoningContent != b.ReasoningContent ||
		!bytes.Equal(a.ReasoningRaw, b.ReasoningRaw) ||
		a.CostUSD != b.CostUSD ||
		!slices.EqualFunc(a.Images, b.Images, func(a, b llmwire.ImageRef) bool { return reflect.DeepEqual(a, b) }) {
		return false
	}

	if len(a.ToolCalls) != len(b.ToolCalls) {
		return false
	}

	for i := range a.ToolCalls {
		if a.ToolCalls[i].ID != b.ToolCalls[i].ID || a.ToolCalls[i].Name != b.ToolCalls[i].Name ||
			!bytes.Equal(a.ToolCalls[i].Arguments, b.ToolCalls[i].Arguments) {
			return false
		}
	}

	return true
}
