package daemon

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

var trailRegistry = sync.OnceValue(func() *tool.Registry {
	registry := sessionbuild.TrailRegistry()

	for _, candidate := range orchestrator.NewTools(nil, 0) {
		registry.Register(candidate)
	}

	return registry
})

// ClientText masks registered secrets before clipping a client-visible text.
func (s *Service) ClientText(text string, width int) (string, bool) {
	runes := []rune(clientText(text))
	if len(runes) > width {
		return string(runes[:width]), true
	}

	return string(runes), false
}

// TrailCalls renders a stored message's tool calls as its tool trail would; nil when raw holds none.
func (s *Service) TrailCalls(raw json.RawMessage, workDir string) []controllerapi.ToolCallInfo {
	var calls []llmwire.ToolCall
	if len(raw) == 0 || json.Unmarshal(raw, &calls) != nil {
		return nil
	}

	trail := session.ToolTrailCalls(calls, trailRegistry(), workDir)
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
