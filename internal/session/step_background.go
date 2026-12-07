package session

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/transcript"
)

// prepareBackgroundExit nudges a subagent that stops while its own processes still run.
// It shares the one-nudge-per-generation marker with the completion check.
func (s *Session) prepareBackgroundExit(
	ctx context.Context,
	c *sessionstore.Commit,
	state *sessionstore.CompletionCheckState,
) (bool, error) {
	if s.parentID == 0 || (state != nil && state.NudgedThisGeneration) {
		return false, nil
	}

	processes, err := s.runningProcesses(ctx)
	if err != nil {
		return false, fmt.Errorf("prepare background exit: %w", err)
	}

	if processes == "" {
		return false, nil
	}

	c.Unfired.State.MarkCompletionNudge = true
	c.Unfired.Messages = []*transcript.Message{
		hostUserMessage(sessionprompt.RenderBackgroundExitNudge(processes)),
	}

	return true, nil
}
