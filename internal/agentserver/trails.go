package agentserver

import (
	"context"
	"encoding/json"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func (s *Server) joinTrails(ctx context.Context, record *sessionwire.SessionRecord, commit *sessionwire.Commit) error {
	if record.ParentID != 0 {
		return nil
	}

	var workDir string

	for i := range commit.Unfired.Outputs {
		output := &commit.Unfired.Outputs[i]
		if output.Phase != sessionwire.OutputPhaseReply {
			continue
		}

		calls, err := referencedCalls(commit.Messages, output.MessageRef)
		if err != nil {
			return err
		}

		if len(calls) == 0 {
			continue
		}

		if workDir == "" {
			workDir, err = s.store.GetProjectWorkDir(ctx, record.ProjectID)
			if err != nil {
				return callError(err)
			}
		}

		output.Content = joinedTrailText(output.Content, calls, workDir)
	}

	return nil
}

func referencedCalls(messages []*transcript.Message, reference int) ([]llmwire.ToolCall, error) {
	if reference < 0 || reference >= len(messages) || messages[reference] == nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "output message reference out of range")
	}

	raw := messages[reference].ToolCalls
	if len(raw) == 0 {
		return nil, nil
	}

	var calls []llmwire.ToolCall
	if err := json.Unmarshal(raw, &calls); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "decode tool calls: %s", err.Error())
	}

	return calls, nil
}

func joinedTrailText(text string, calls []llmwire.ToolCall, workDir string) string {
	trail := tool.RenderTrail(calls, workDir, logger.Redact)
	if strings.TrimSpace(text) == "" {
		return trail
	}

	if trail == "" {
		return text
	}

	return text + "\n\n" + trail
}
