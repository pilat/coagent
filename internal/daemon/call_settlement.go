package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

const interruptedCallNotice = "⚠️ This tool call was interrupted before completion (e.g., daemon restart) " +
	"and was not re-executed — the operation may have partially completed. " +
	"Check the current state before retrying."

// orphanSweepCandidate skips lifecycles this pass does not own: /stop settles a
// parked tree from the same durable set, and killed or finished is not resumed.
func orphanSweepCandidate(rec *sessionwire.SessionRecord) bool {
	if rec.KilledAt != nil {
		return false
	}

	return rec.Status == sessionwire.SessionStatusActive ||
		rec.Status == sessionwire.SessionStatusSuspended ||
		rec.Status == sessionwire.SessionStatusError
}

func orphanedCallNotice(_ string) string {
	return "The daemon or this session's agent restarted while this call was out with the world, " +
		"and its producer did not survive. The outcome is unknown — check the current state before retrying."
}

func (s *Service) settleUnresolvedCalls(ctx context.Context) error {
	records, err := s.store.ListAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("list sessions for call recovery: %w", err)
	}

	for _, record := range records {
		if err := s.settleSessionCalls(ctx, record); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) settleSessionCalls(ctx context.Context, record *sessionwire.SessionRecord) error {
	if !orphanSweepCandidate(record) {
		return nil
	}

	messages, err := s.store.LoadActiveMessages(ctx, record.ID)
	if err != nil {
		return fmt.Errorf("load interrupted transcript %d: %w", record.ID, err)
	}

	calls, err := transcript.UnresolvedStoredCalls(messages)
	if err != nil {
		return fmt.Errorf("scan interrupted transcript %d: %w", record.ID, err)
	}
	var external, internal []transcript.PendingToolCall

	for _, call := range calls {
		if tool.IsExternalCall(call.Name) {
			external = append(external, call)
		} else {
			internal = append(internal, call)
		}
	}

	if len(external) > 0 {
		if err := s.settleExternalCalls(ctx, record, external); err != nil {
			return err
		}
	}

	if len(internal) > 0 {
		if err := s.settleCalls(ctx, record.ID, internal, interruptedCallNotice); err != nil {
			return fmt.Errorf("settle interrupted tools %d: %w", record.ID, err)
		}
	}

	return nil
}

func (s *Service) settleTreeCalls(ctx context.Context, rootID int64) error {
	tree, err := s.loadTree(ctx, rootID)
	if err != nil {
		return err
	}

	for _, record := range tree.byID {
		if err := s.settleSessionCalls(ctx, record); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) settleExternalCalls(
	ctx context.Context,
	record *sessionwire.SessionRecord,
	calls []transcript.PendingToolCall,
) error {
	owners, err := s.callOwners(ctx, record.ID)
	if err != nil {
		return err
	}

	waiting := false

	for _, call := range calls {
		if owners[call.ID] == call.Name {
			waiting = true
			continue
		}

		if _, err := s.store.Enqueue(ctx, sessionstore.Input{
			SessionID:   record.ID,
			Source:      sessionwire.InputSourceCallResult,
			Content:     orphanedCallNotice(call.Name),
			Attributes:  map[string]any{"call_id": call.ID, "tool_id": call.Name},
			DeliveryKey: "orphan:" + call.ID,
		}); err != nil {
			return fmt.Errorf("cancel orphaned call %s: %w", call.ID, err)
		}
	}

	if !waiting || record.Status != sessionwire.SessionStatusActive {
		return nil
	}

	// An active subagent with nothing to run would otherwise end its waiting round.
	if err := s.store.UpdateSessionStatus(ctx, record.ID, sessionwire.SessionStatusSuspended); err != nil {
		return fmt.Errorf("record the wait of session %d: %w", record.ID, err)
	}

	return nil
}
