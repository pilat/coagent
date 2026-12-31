package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

// A nil scope resumes obligations across every tree at boot.
func (s *Service) resumeAfterRestart(ctx context.Context, scope *tree) {
	log := logger.Ctx(ctx).Named("daemon.sweep")

	running, runningErr := s.links.ListRunningChildLinks(ctx)
	if runningErr != nil {
		log.Error("list_running_child_links", zap.Error(runningErr))
	}

	running = resumeLinksInScope(running, scope)

	for _, link := range running {
		if err := s.start(ctx, link.ChildID); err != nil {
			logger.Ctx(ctx).
				Named("daemon.sweep").
				Error("resume_child_failed", zap.Int64("child", link.ChildID), zap.Error(err))
		}
	}

	undelivered, undeliveredErr := s.links.ListUndeliveredParentLinks(ctx)
	if undeliveredErr != nil {
		log.Error("list_undelivered_parent_links", zap.Error(undeliveredErr))
	}

	undelivered = resumeLinksInScope(undelivered, scope)

	for _, link := range undelivered {
		s.deliverCompletionToParent(ctx, link)
	}

	resumedInput := s.resumeSessionsWithRecoverableInput(ctx, scope)

	counts := []zap.Field{
		zap.Int("resumed", len(running)),
		zap.Int("redelivered", len(undelivered)),
		zap.Int("input_resumed", resumedInput),
	}

	log.Info("sweep_done", counts...)
}

// Terminal children rearm only after delivery; stopped children need explicit follow-up.
func (s *Service) resumeSessionsWithRecoverableInput(ctx context.Context, scope *tree) int {
	log := logger.Ctx(ctx).Named("daemon.sweep")

	sessionIDs, listErr := s.store.ListSessionsWithRecoverableInput(ctx)
	if listErr != nil {
		log.Error("list_recoverable_session_input", zap.Error(listErr))

		return 0
	}

	resumed := 0

	for _, sessionID := range sessionIDs {
		if !resumeInScope(scope, sessionID) {
			continue
		}

		link, err := s.links.GetLink(ctx, sessionID)
		if err != nil {
			log.Error("classify_recoverable_session", zap.Int64("session_id", sessionID), zap.Error(err))
			continue
		}

		switch {
		case link == nil:
			started, resumeErr := s.resumeRecoverableRoot(ctx, sessionID)
			if resumeErr != nil {
				log.Error("resume_recoverable_session", zap.Int64("session_id", sessionID), zap.Error(resumeErr))
				continue
			}

			if started {
				resumed++
			}
		case link.State == sessionwire.SubagentStateStopped:
			if err := s.resumeRecoverableChild(ctx, sessionID); err != nil {
				log.Error("resume_stopped_child", zap.Int64("child", sessionID), zap.Error(err))
				continue
			}

			resumed++
		case link.State == sessionwire.SubagentStateError && link.DeliveredAt != 0:
			if err := s.resumeRecoverableChild(ctx, sessionID); err != nil {
				log.Error("resume_errored_child", zap.Int64("child", sessionID), zap.Error(err))
				continue
			}

			resumed++
		case link.Terminal() && link.DeliveredAt != 0:
			if err := s.rearmChildAfterDelivery(ctx, sessionID); err != nil {
				log.Error("rearm_pending_child", zap.Int64("child", sessionID), zap.Error(err))
				continue
			}

			resumed++
		}
	}

	return resumed
}

func (s *Service) resumeRecoverableRoot(ctx context.Context, sessionID int64) (bool, error) {
	if handled, err := s.recoverRootCommand(ctx, sessionID); handled || err != nil {
		return handled, err
	}

	unlock, err := s.lockSessionTree(ctx, sessionID)
	if err != nil {
		return false, err
	}
	defer unlock()

	ctx = context.WithoutCancel(ctx)

	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("load recoverable root: %w", err)
	}

	runnable, err := s.recoverableRunnable(ctx, sessionID)
	if err != nil || !runnable {
		return false, err
	}

	if record.Status == sessionwire.SessionStatusStopped {
		if err := s.resumeStoppedRoot(ctx, record); err != nil {
			return false, err
		}
	}

	if err := s.startLocked(ctx, sessionID); err != nil {
		return false, err
	}

	return true, nil
}

func (s *Service) recoverRootCommand(ctx context.Context, sessionID int64) (bool, error) {
	inputs, inputErr := s.store.ListPending(ctx, sessionID)
	if inputErr != nil {
		return false, fmt.Errorf("resume recoverable root: %w", inputErr)
	}

	for _, input := range inputs {
		if input.Source != sessionwire.InputSourceUser {
			continue
		}

		if !isEnqueueCommand(input.RawContent) {
			continue
		}

		switch strings.TrimSpace(input.RawContent) {
		case statusCommand:
			if _, err := s.handleGenericCommand(ctx, input); err != nil {
				return false, err
			}
		case stopCommand, clearCommand, killCommand:
			return s.handleGenericCommand(ctx, input)
		}
	}

	return false, nil
}

func (s *Service) resumeStoppedRoot(ctx context.Context, record *sessionwire.SessionRecord) error {
	if err := s.endSessionBlock(ctx, record.ID); err != nil {
		return err
	}

	preserveStopped, err := s.commandOnlyStoppedRoot(ctx, record)
	if err != nil || preserveStopped {
		return err
	}

	if err := s.store.UpdateSessionStatus(ctx, record.ID, sessionwire.SessionStatusActive); err != nil {
		return fmt.Errorf("resume stopped root: %w", err)
	}

	return nil
}

func (s *Service) resumeRecoverableChild(ctx context.Context, childID int64) error {
	unlock, err := s.lockSessionTree(ctx, childID)
	if err != nil {
		return err
	}
	defer unlock()

	ctx = context.WithoutCancel(ctx)

	link, err := s.links.GetLink(ctx, childID)
	if err != nil {
		return fmt.Errorf("reload recoverable child link: %w", err)
	}

	if link == nil || (link.State != sessionwire.SubagentStateStopped &&
		(link.State != sessionwire.SubagentStateError || link.DeliveredAt == 0)) {
		return nil
	}

	return s.resumeChildWithPendingInputLocked(ctx, childID)
}

func (s *Service) resumeRecoveredTree(rootID int64) {
	s.life.Go("daemon.recovery", func(ctx context.Context) {
		scope, err := s.loadTree(ctx, rootID)
		if err != nil {
			logger.Ctx(ctx).
				Named("daemon.sweep").
				Error("load_recovered_tree", zap.Int64("root_id", rootID), zap.Error(err))

			return
		}

		s.resumeAfterRestart(ctx, scope)
		// The agent may have been lost right after its answer; nothing resumes such a session.
		if err := s.settleRecoveredBlock(ctx, rootID); err != nil {
			logger.Ctx(ctx).Named("daemon.sweep").Error("settle_recovered_block", zap.Error(err))
		}
	})
}

func resumeInScope(scope *tree, sessionID int64) bool {
	return scope == nil || scope.byID[sessionID] != nil
}

func resumeLinksInScope(links []subagent.Link, scope *tree) []subagent.Link {
	return slices.DeleteFunc(links, func(link subagent.Link) bool { return !resumeInScope(scope, link.ChildID) })
}
