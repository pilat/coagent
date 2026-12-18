package subagent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

const assistantRole = "assistant"

func (s *store) deriveOutcome(
	ctx context.Context,
	childID int64,
	iterations int,
	errored bool,
	persistedError bool,
	emptyStopStreak int,
) (string, sessionwire.SubagentOutcome) {
	// A durable terminal empty streak is recovery evidence, not an error: the
	// shared host notice is the child's successful result even when the daemon
	// restarts before link terminalization.
	if emptyStopStreak >= sessionstore.EmptyStopTerminalStreak {
		return sessionwire.EmptyStopTerminalNotice(emptyStopStreak), sessionwire.SubagentOutcomeCompleted
	}

	if persistedError {
		if result, outcome, ok := s.currentIntegrityOutcome(ctx, childID); ok {
			return result, outcome
		}
	}

	messages, err := s.sessions.LoadActiveMessages(ctx, childID)
	if err != nil {
		// A load failure is not an empty transcript: nil messages would
		// masquerade as "no final answer" below, so report the error.
		logger.Ctx(ctx).Named("daemon.completion").Error(
			"load_active_messages", zap.Int64("child", childID), zap.Error(err),
		)

		return fmt.Sprintf("could not load final messages after %d iterations", iterations),
			sessionwire.SubagentOutcomeError
	}

	finalText := lastAssistantText(messages)
	switch {
	case persistedError && lastAssistantHasCalls(messages):
		return fmt.Sprintf("ended without a final answer after %d iterations", iterations),
			sessionwire.SubagentOutcomeIncomplete
	case persistedError || errored:
		return fmt.Sprintf("crashed after %d iterations", iterations), sessionwire.SubagentOutcomeError
	case lastMessageIsFinalAnswer(messages):
		// A confirmed completion check leaves a durable pointer at the
		// candidate row: the child's answer is that full text, not the
		// trailing ack. Error and terminal-empty outcomes above keep
		// precedence; without the pointer the final text stands (a
		// background-yield child).
		if record, recordErr := s.sessions.GetSession(ctx, childID); recordErr == nil &&
			record.CompletionCheckConfirmedAnswerID != nil {
			if answer, answerErr := s.sessions.LoadMessageContentByID(
				ctx, childID, *record.CompletionCheckConfirmedAnswerID,
			); answerErr == nil && strings.TrimSpace(answer) != "" {
				return answer, sessionwire.SubagentOutcomeCompleted
			}
		}

		return finalText, sessionwire.SubagentOutcomeCompleted
	default:
		return fmt.Sprintf("ended without a final answer after %d iterations", iterations),
			sessionwire.SubagentOutcomeIncomplete
	}
}

func (s *store) currentIntegrityOutcome(
	ctx context.Context,
	childID int64,
) (string, sessionwire.SubagentOutcome, bool) {
	rejection, err := s.sessions.LoadCurrentTerminalRejection(ctx, childID)
	if err == nil {
		switch rejection.RejectedReason {
		case sessionwire.RejectedReasonOutputLength:
			return sessionwire.OutputLengthTerminalError, sessionwire.SubagentOutcomeError, true
		case sessionwire.RejectedReasonUnknownFinish:
			return sessionwire.UnknownFinishTerminalError, sessionwire.SubagentOutcomeError, true
		}
	}

	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false
	}

	logger.Ctx(ctx).Named("daemon.completion").Error(
		"load_terminal_rejection", zap.Int64("child", childID), zap.Error(err),
	)

	if err != nil {
		return "protocol inconsistency while loading the current session error", sessionwire.SubagentOutcomeError, true
	}

	return "", "", false
}

func lastAssistantHasCalls(messages []*transcript.Message) bool {
	for _, message := range slices.Backward(messages) {
		if message.Role == assistantRole {
			return len(message.ToolCalls) > 0
		}

		if message.Role == "user" {
			return false
		}
	}

	return false
}

func lastAssistantText(messages []*transcript.Message) string {
	for _, message := range slices.Backward(messages) {
		if isFinalAssistantMessage(message) {
			return message.Content
		}
	}

	return ""
}

func lastMessageIsFinalAnswer(messages []*transcript.Message) bool {
	for _, message := range slices.Backward(messages) {
		switch message.Role {
		case assistantRole:
			return isFinalAssistantMessage(message)
		case "user":
			return false
		}
	}

	return false
}

func isFinalAssistantMessage(message *transcript.Message) bool {
	return message.Role == assistantRole && len(message.ToolCalls) == 0 &&
		strings.TrimSpace(message.Content) != "" &&
		(message.FinishType == "" || message.FinishType == "stop")
}

func formatBackgroundCompletion(link Link, iterations int) string {
	result := link.Result
	if result == "" {
		result = "(no output)"
	}

	return strings.Join([]string{
		"<subagent_completion>", "child_id: " + strconv.FormatInt(link.ChildID, 10),
		"activation_seq: " + strconv.FormatInt(link.ActivationSeq, 10),
		"outcome: " + html.EscapeString(string(link.Outcome)), "iterations: " + strconv.Itoa(iterations),
		"result:", html.EscapeString(result), "</subagent_completion>",
	}, "\n")
}
