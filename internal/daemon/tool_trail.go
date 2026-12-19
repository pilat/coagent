package daemon

import (
	"encoding/json"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

// ClientText masks registered secrets before clipping a client-visible text.
func (s *Service) ClientText(text string, width int) (string, bool) {
	runes := []rune(s.MaskClientText(text))
	if len(runes) > width {
		return string(runes[:width]), true
	}

	return string(runes), false
}

// MaskClientText masks registered secrets and repairs invalid UTF-8 without clipping.
func (s *Service) MaskClientText(text string) string {
	return clientText(text)
}

// TrailCalls renders a stored message's tool calls as its tool trail would; nil when raw holds none.
func (s *Service) TrailCalls(raw json.RawMessage, workDir string) []controllerapi.ToolCallInfo {
	var calls []llmwire.ToolCall
	if len(raw) == 0 || json.Unmarshal(raw, &calls) != nil {
		return nil
	}

	trail := tool.TrailLines(calls, workDir, logger.Redact)
	infos := make([]controllerapi.ToolCallInfo, 0, len(trail))

	for _, call := range trail {
		infos = append(infos, controllerapi.ToolCallInfo{ID: call.ID, Name: call.Name, Argument: call.Argument})
	}

	return infos
}

// CompactionSummary returns a stored compaction summary's text, and false for any other message.
func (s *Service) CompactionSummary(content string) (string, bool) {
	return transcript.CompactionSummaryText(content)
}

func clientText(text string) string {
	return strings.ToValidUTF8(logger.Redact(text), "�")
}
