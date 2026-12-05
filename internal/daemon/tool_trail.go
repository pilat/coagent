package daemon

import (
	"encoding/json"
	"sync"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
)

var trailRegistry = sync.OnceValue(sessionbuild.TrailRegistry)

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
	return session.CompactionSummaryText(content)
}
