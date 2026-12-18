package transcript

import (
	"fmt"

	"github.com/pilat/coagent/internal/llmwire"
)

// Context part names, as Context.Parts keys them.
const (
	ContextPartSystemPrompt = "system_prompt"
	ContextPartTools        = "tool_definitions"
	ContextPartSummary      = "summary"
	ContextPartUser         = "user_messages"
	ContextPartAssistant    = "assistant_messages"
	ContextPartToolCalls    = "tool_calls"
	ContextPartToolResults  = "tool_results"
	ContextPartImages       = "images"
)

// ConversationParts also estimates the measured prefix, falling back to the
// whole transcript when that prefix is out of range.
func ConversationParts(stored []*Message, measured int) (map[string]int, int, error) {
	messages, _, err := Decode(stored)
	if err != nil {
		return nil, 0, fmt.Errorf("conversation parts: %w", err)
	}

	parts := map[string]int{}
	AddConversationParts(parts, messages)

	if measured <= 0 || measured > len(messages) {
		measured = len(messages)
	}

	return parts, EstimateTokens(messages[:measured]), nil
}

func AddConversationParts(parts map[string]int, messages []llmwire.Message) {
	for _, msg := range messages {
		text := EstimateText(msg.Content)

		switch {
		case msg.Role == llmwire.RoleTool:
			parts[ContextPartToolResults] += text
		case msg.Role == llmwire.RoleAssistant:
			parts[ContextPartAssistant] += text + EstimateText(msg.ReasoningContent)
		case IsSummary(msg.Content):
			parts[ContextPartSummary] += text
		default:
			parts[ContextPartUser] += text
		}

		for _, tc := range msg.ToolCalls {
			parts[ContextPartToolCalls] += len(tc.Arguments) / 4
		}

		for _, ref := range msg.Images {
			parts[ContextPartImages] += imageTokenEstimate(ref)
		}
	}
}
