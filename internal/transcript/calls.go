package transcript

import (
	"encoding/json"
	"fmt"

	"github.com/pilat/coagent/internal/llmwire"
)

// PendingToolCall identifies one exact suspended tool invocation.
type PendingToolCall struct {
	ID   string
	Name string
}

// UnresolvedStoredCalls uses the same call resolution rules as the live loop.
func UnresolvedStoredCalls(messages []*Message) ([]PendingToolCall, error) {
	wire := make([]llmwire.Message, 0, len(messages))
	for _, message := range messages {
		row := llmwire.Message{Role: message.Role, ToolCallID: message.ToolCallID}
		if len(message.ToolCalls) > 0 {
			if err := json.Unmarshal(message.ToolCalls, &row.ToolCalls); err != nil {
				return nil, fmt.Errorf("decode tool calls of message %d: %w", message.ID, err)
			}
		}

		wire = append(wire, row)
	}

	calls := UnresolvedCalls(wire, func(llmwire.ToolCall) bool { return true })

	result := make([]PendingToolCall, 0, len(calls))
	for _, call := range calls {
		result = append(result, PendingToolCall{ID: call.ID, Name: call.Name})
	}

	return result, nil
}

func SettleResults(calls []PendingToolCall, text string) []*Message {
	results := make([]*Message, 0, len(calls))
	for _, call := range calls {
		results = append(
			results,
			&Message{
				Role:       llmwire.RoleTool,
				Content:    text,
				ToolCallID: call.ID,
				ToolName:   call.Name,
				ToolError:  true,
			},
		)
	}

	return results
}

func UnresolvedCalls(
	messages []llmwire.Message,
	match func(llmwire.ToolCall) bool,
) []llmwire.ToolCall {
	resolved := make(map[string]bool)

	for _, message := range messages {
		if message.Role == llmwire.RoleTool && message.ToolCallID != "" {
			resolved[message.ToolCallID] = true
		}
	}

	var result []llmwire.ToolCall

	for _, message := range messages {
		if message.Role != llmwire.RoleAssistant {
			continue
		}

		for _, tc := range message.ToolCalls {
			if tc.ID != "" && !resolved[tc.ID] && match(tc) {
				result = append(result, tc)
			}
		}
	}

	return result
}
