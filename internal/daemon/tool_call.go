package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/session"
)

var argumentStrings = regexp.MustCompile(`(?s)"(?:[^"\\]|\\.)*"`)

// ToolCall reads a call in the conversation of the session that made it.
func (s *Service) ToolCall(
	ctx context.Context,
	sessionID int64,
	callID string,
	maxBytes int,
) (controllerapi.ToolCallDetail, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return controllerapi.ToolCallDetail{}, fmt.Errorf("load tool call session: %w", err)
	}

	call, err := s.storedToolCall(ctx, sessionID, callID)
	if err != nil {
		return controllerapi.ToolCallDetail{}, err
	}

	state, result, err := s.store.CallResult(ctx, sessionID, callID)
	if err != nil {
		return controllerapi.ToolCallDetail{}, fmt.Errorf("read tool call result: %w", err)
	}

	workDir, err := s.store.GetProjectWorkDir(ctx, record.ProjectID)
	if err != nil {
		return controllerapi.ToolCallDetail{}, fmt.Errorf("read tool call project: %w", err)
	}

	line := session.ToolTrailCall(call, trailRegistry(), workDir)

	return controllerapi.ToolCallDetail{
		Call: controllerapi.ToolCallInfo{
			ID:       line.ID,
			Name:     line.Name,
			Argument: line.Argument,
			State:    state,
		},
		Arguments: clippedClientText(maskedArguments(string(call.Arguments)), maxBytes),
		Result:    clippedClientText(result, maxBytes),
	}, nil
}

func (s *Service) storedToolCall(ctx context.Context, sessionID int64, callID string) (llmwire.ToolCall, error) {
	messages, err := s.store.CallMessages(ctx, []int64{sessionID}, []string{callID})
	if err != nil {
		return llmwire.ToolCall{}, fmt.Errorf("read tool call: %w", err)
	}

	var matches []llmwire.ToolCall

	for _, message := range messages {
		var calls []llmwire.ToolCall
		if err := json.Unmarshal(message.ToolCalls, &calls); err != nil {
			return llmwire.ToolCall{}, fmt.Errorf("decode tool calls: %w", err)
		}

		for _, call := range calls {
			if call.ID == callID {
				matches = append(matches, call)
			}
		}
	}

	if len(matches) != 1 {
		return llmwire.ToolCall{}, fmt.Errorf("tool call %s not found", callID)
	}

	return matches[0], nil
}

func clippedClientText(text string, size int) controllerapi.ClippedText {
	text = clientText(text)
	end := min(len(text), size)

	for end > 0 && !utf8.ValidString(text[:end]) {
		end--
	}

	return controllerapi.ClippedText{Text: text[:end], OmittedBytes: int64(len(text) - end)}
}

// maskedArguments decodes each JSON string because escapes hide a secret from a literal match;
// a string without one keeps its stored spelling.
func maskedArguments(text string) string {
	return argumentStrings.ReplaceAllStringFunc(text, func(literal string) string {
		var value string
		if err := json.Unmarshal([]byte(literal), &value); err != nil {
			return literal
		}

		masked := logger.Redact(value)
		if masked == value {
			return literal
		}

		var encoded strings.Builder
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(masked)

		return strings.TrimSuffix(encoded.String(), "\n")
	})
}
