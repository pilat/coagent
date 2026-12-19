package agentserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func maskOutputs(outputs []sessionwire.Output) {
	for i := range outputs {
		if outputs[i].Phase != sessionwire.OutputPhaseReply && outputs[i].Phase != sessionwire.OutputPhaseFinal {
			outputs[i].Content = logger.Redact(outputs[i].Content)
		}
	}
}

func toolRows(calls []sessionwire.ToolOutput) []sessionwire.Output {
	var rows []sessionwire.Output

	for _, call := range calls {
		messages := make([]string, len(call.Messages))

		for i, text := range call.Messages {
			messages[i] = logger.Redact(text)
		}

		for i, text := range capDirectOutput(messages) {
			rows = append(rows, sessionwire.Output{
				Type:        sessionwire.OutputMessage,
				Content:     text,
				Key:         fmt.Sprintf("tool:%s:direct:%d", call.CallID, i),
				PersistOnly: true,
				MessageRef:  -1,
			})
		}

		for i, file := range call.Files {
			rows = append(rows, sessionwire.Output{
				Type:        sessionwire.OutputMessage,
				Content:     logger.Redact(file.Text),
				Key:         fmt.Sprintf("tool:%s:file:%d", call.CallID, i),
				PersistOnly: true,
				MessageRef:  -1,
				Attributes:  map[string]any{sessionwire.OutputAttributeFile: file.File},
			})
		}
	}

	return rows
}

func (s *Server) joinTrails(ctx context.Context, commit *sessionwire.Commit) error {
	if commit.SessionID != commit.RootID {
		return nil
	}

	var workDir string

	for i := range commit.Unfired.Outputs {
		output := &commit.Unfired.Outputs[i]
		if output.Phase != sessionwire.OutputPhaseReply {
			continue
		}

		if output.MessageRef < 0 || output.MessageRef >= len(commit.Messages) ||
			commit.Messages[output.MessageRef] == nil {
			return connect.Errorf(connect.CodeInvalidArgument, "output message reference out of range")
		}

		raw := commit.Messages[output.MessageRef].ToolCalls
		if len(raw) == 0 {
			continue
		}

		var calls []llmwire.ToolCall
		if err := json.Unmarshal(raw, &calls); err != nil {
			return connect.Errorf(connect.CodeInvalidArgument, "decode tool calls: %s", err.Error())
		}

		if workDir == "" {
			record, _, err := s.callerRecord(ctx, commit.SessionID)
			if err != nil {
				return err
			}

			workDir, err = s.store.GetProjectWorkDir(ctx, record.ProjectID)
			if err != nil {
				return callError(err)
			}
		}

		trail := tool.RenderTrail(calls, workDir, logger.Redact)
		if strings.TrimSpace(output.Content) == "" {
			output.Content = trail
		} else if trail != "" {
			output.Content += "\n\n" + trail
		}
	}

	return nil
}

func (s *Server) postReceipt(ctx context.Context, sessionID int64, callID, receipt string) error {
	_, err := s.store.Commit(ctx, sessionwire.Commit{
		SessionID: sessionID,
		RootID:    sessionID,
		Outputs: []sessionwire.Output{{
			Type:        sessionwire.OutputMessage,
			Content:     logger.Redact(receipt),
			Key:         "tool:" + callID + ":direct:0",
			PersistOnly: true,
			MessageRef:  -1,
		}},
	})

	return callError(err)
}

// A batch shares one row's direct-output budget; exceeding it would reject
// the whole commit, including otherwise valid sibling results.
func capDirectOutput(direct []string) []string {
	validCount := 0
	validBytes := 0

	for _, message := range direct {
		if message == "" || len(message) > sessionwire.MaxDirectMessageBytes {
			continue
		}

		validCount++
		validBytes += len(message)
	}

	// Store-valid input within every budget passes through untouched;
	// anything else goes through capping, which also strips invalid entries.
	if validCount == len(direct) &&
		validCount <= sessionwire.MaxDirectMessages &&
		validBytes <= sessionwire.MaxDirectTotalBytes {
		return direct
	}

	// Something will be omitted, so the notice occupies the last slot.
	limit := sessionwire.MaxDirectMessages - 1

	capped := make([]string, 0, limit+1)
	omitted := len(direct)
	budget := sessionwire.MaxDirectTotalBytes

	for _, message := range direct {
		if len(capped) == limit {
			break
		}

		// Empty and oversized messages are store-rejected individually; skip
		// them but keep admitting smaller later ones.
		if message == "" || len(message) > sessionwire.MaxDirectMessageBytes || len(message) > budget {
			continue
		}

		capped = append(capped, message)
		budget -= len(message)
		omitted--
	}

	return append(capped, fmt.Sprintf("[direct output truncated: %d messages omitted]", omitted))
}
