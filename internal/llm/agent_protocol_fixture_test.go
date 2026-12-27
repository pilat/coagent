package llm

import (
	"encoding/json"

	"github.com/pilat/coagent/internal/llmwire"
)

func protocolConversation(model string, older, responses bool) llmwire.Request {
	return llmwire.Request{
		Model: model, Effort: "high", System: "sys <prompt> & ✓",
		Messages: protocolMessages(model, older, responses),
		Tools:    protocolTools(),
		Options:  llmwire.ChatOptions{MaxTokens: 300},
	}
}

func protocolMessages(model string, older, responses bool) []llmwire.Message {
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, '<', '&'}

	return []llmwire.Message{
		{Role: llmwire.RoleUser, Content: "look <here> & there ✓ \u2028", Images: []llmwire.ImageRef{
			{Path: "/p/a.png", Mime: llmwire.MimeImagePng, Size: 10, Data: png},
			{Path: "/p/b.png", Mime: llmwire.MimeImagePng, Size: 10, OmitReason: llmwire.ImageOmitReasonUnreadable},
		}},
		{
			Role:             llmwire.RoleAssistant,
			ReasoningContent: "rc <x>",
			ReasoningRaw:     protocolReasoning(model, older, responses),
			ToolCalls: []llmwire.ToolCall{
				{ID: "c1", Name: "read", Arguments: []byte(`{"path": "a<b>.go",  "n": 12345678901234567890}`)},
				{ID: "c2", Name: "grep"},
			},
			CostUSD: 0.1234567890123,
			Usage:   &llmwire.MessageUsage{PromptTokens: 5},
		},
		{Role: llmwire.RoleTool, ToolCallID: "c2", ToolName: "grep", Content: `{"output":"g"}`, ToolError: true},
		{Role: llmwire.RoleTool, ToolCallID: "c1", ToolName: "read", Content: "[img]", Images: []llmwire.ImageRef{
			{Path: "/p/a.png", Mime: llmwire.MimeImagePng, Size: 10, Data: png},
			{Path: "/p/c.gif", Mime: llmwire.MimeImageGif, Size: 3, OmitReason: llmwire.ImageOmitReasonNoVision},
		}},
		{Role: llmwire.RoleUser, Content: "next", Images: []llmwire.ImageRef{}},
	}
}

func protocolTools() []llmwire.ToolSchema {
	return []llmwire.ToolSchema{
		{Name: "read", Description: "Read <file> & more", Parameters: json.RawMessage(
			`{ "type": "object", "properties": { "path": {"type": "string", "maximum": 12345678901234567890} }, "required": ["path"] }`,
		)},
		{Name: "nilparams", Description: "x"},
		{Name: "emptyparams", Description: "y", Parameters: json.RawMessage{}},
		{Name: "nullparams", Description: "z", Parameters: json.RawMessage(`null`)},
	}
}

func protocolReasoning(model string, older, responses bool) json.RawMessage {
	payload := json.RawMessage(
		`[ {"type": "thinking", "thinking": "a < b && c > d ` + "\u2028" + ` ✓", "signature": "sig=="}, ` +
			`{"type":"redacted_thinking","data":"zzz"} ]`)
	if older {
		payload = json.RawMessage(`[ {"type": "thinking", "thinking": "a < b", "signature": "s"} ]`)
	}

	if responses {
		payload = protocolResponsesReasoning(older)
	}

	if older {
		return json.RawMessage(`{ "model": "` + model + `", "payload": ` + string(payload) + ` }`)
	}

	return wrapReasoning(model, payload)
}

func protocolResponsesReasoning(older bool) json.RawMessage {
	signature := "sig=="
	if older {
		signature = "s"
	}

	return json.RawMessage(`{ "format": "openai-responses/v1", "items": [
		{ "kind": "reasoning", "raw": {"type":"reasoning", "id":"r1", "encrypted_content":"` + signature + `",
		"summary":[{"type":"summary_text", "text":"a < b && c > d ` + "\u2028" + ` ✓"}]} },
		{ "kind": "function_call", "id":"fc1", "call_id":"c1" },
		{ "kind": "function_call", "id":"fc2", "call_id":"c2" }
	] }`)
}
