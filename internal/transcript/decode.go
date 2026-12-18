package transcript

import (
	"encoding/json"
	"fmt"

	"github.com/pilat/coagent/internal/llmwire"
)

// Decode decodes stored rows into the in-memory transcript form.
func Decode(stored []*Message) ([]llmwire.Message, []int64, error) {
	messages := make([]llmwire.Message, len(stored))
	rowIDs := make([]int64, len(stored))

	for i, sm := range stored {
		msg := llmwire.Message{
			Role:                 sm.Role,
			Content:              sm.Content,
			ToolCallID:           sm.ToolCallID,
			ToolName:             sm.ToolName,
			ToolError:            sm.ToolError,
			ReasoningContent:     sm.ReasoningContent,
			ReasoningRaw:         sm.ReasoningRaw,
			CostUSD:              sm.CostUSD,
			FinishType:           sm.FinishType,
			ProviderFinishReason: sm.ProviderFinishReason,
		}

		if len(sm.ToolCalls) > 0 {
			if err := json.Unmarshal(sm.ToolCalls, &msg.ToolCalls); err != nil {
				return nil, nil, fmt.Errorf("unmarshal tool calls for message %d: %w", sm.ID, err)
			}
		}

		if len(sm.Attachments) > 0 {
			if err := json.Unmarshal(sm.Attachments, &msg.Images); err != nil {
				return nil, nil, fmt.Errorf("unmarshal attachments for message %d: %w", sm.ID, err)
			}
		}

		if len(sm.Usage) > 0 {
			var usage llmwire.MessageUsage
			if err := json.Unmarshal(sm.Usage, &usage); err != nil {
				return nil, nil, fmt.Errorf("unmarshal usage for message %d: %w", sm.ID, err)
			}

			msg.Usage = &usage
		}

		messages[i] = msg
		rowIDs[i] = sm.ID
	}

	return messages, rowIDs, nil
}
