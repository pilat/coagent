//go:build linux

package llm

import "github.com/pilat/coagent/internal/llmwire"

func imageConversation(pngPath string) []llmwire.Message {
	return []llmwire.Message{
		{Role: llmwire.RoleUser, Content: "view this"},
		{
			Role:      llmwire.RoleAssistant,
			ToolCalls: []llmwire.ToolCall{{ID: "c1", Name: "read", Arguments: []byte(`{}`)}},
		},
		{
			Role:       llmwire.RoleTool,
			Content:    "[img]",
			ToolCallID: "c1",
			ToolName:   "read",
			Images: []llmwire.ImageRef{
				{
					Path: pngPath,
					Mime: llmwire.MimeImagePng,
					Size: 8,
					Data: []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a},
				},
			},
		},
	}
}
