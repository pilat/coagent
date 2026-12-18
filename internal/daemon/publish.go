package daemon

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
)

type routes struct {
	mu    sync.Mutex
	child map[int64]bool
}

func (s *Service) NotifySession(sessionID int64, n sessionevent.Notification) {
	s.publish(sessionID, n)
}

// publish is the one choke point that drops child-session events. It fails open:
// silencing a root session on a transient DB error is the worse outcome.
//
//nolint:contextcheck,nolintlint // contextcheck reads this comment as config, so nolintlint sees it as unused
func (s *Service) publish(sessionID int64, n sessionevent.Notification) {
	if err := n.Validate(); err != nil {
		logger.Named("daemon.publish").Error(
			"invalid_notification",
			zap.Int64("session_id", sessionID),
			zap.String("notification_type", string(n.Type)),
			zap.Error(err),
		)

		return
	}

	isChild, known := s.routes.lookup(sessionID)
	if !known {
		// Background: NotifySession carries no ctx, and inheriting a caller's dead
		// one would fail the check and mis-drop.
		rec, err := s.store.GetSession(context.Background(), sessionID)
		if err != nil || rec == nil {
			logger.Named("daemon.publish").Warn(
				"child_check_failed",
				zap.Int64("session_id", sessionID),
				zap.Error(err),
			)
			s.bus.Publish(sessionID, false, n)

			return
		}

		isChild = rec.ParentID != 0
		s.routes.cache(sessionID, isChild)
	}

	if isChild {
		return
	}

	s.bus.Publish(sessionID, true, n)
}

func (r *routes) lookup(sessionID int64) (bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	isChild, known := r.child[sessionID]

	return isChild, known
}

func (r *routes) cache(sessionID int64, isChild bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.child[sessionID] = isChild
}

func (s *Service) Emit(sessionID int64, n sessionevent.Notification) {
	switch n.Type {
	case sessionevent.NotifyModelWorking, sessionevent.NotifyContextChanged:
		if runner, exists := s.runners.load(sessionID); exists {
			runner.SetContext(n.Context)

			if n.Type == sessionevent.NotifyModelWorking {
				working, _ := n.Attributes["working"].(bool)

				runner.SetWorking(working)

				if working {
					runner.SetPreserveStopped(false)
				}
			}
		}

		s.updateLive(sessionID)
	case sessionevent.NotifyMessage,
		sessionevent.NotifyHeartbeat,
		sessionevent.NotifyStateChanged,
		sessionevent.NotifyInputReceived,
		sessionevent.NotifySessionCreated,
		sessionevent.NotifySessionCleared,
		sessionevent.NotifyWaiting:
		s.publish(sessionID, n)
	default:
		s.publish(sessionID, n)
	}
}
