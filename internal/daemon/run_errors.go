package daemon

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
)

// Failed starts preserve input; only the first failure for that work is reported.
// Shutdown cancellation leaves recovery to the next boot without an error receipt.
func (s *Service) reportSessionUnstarted(ctx context.Context, sessionID int64, err error) {
	if ctx.Err() != nil {
		return
	}

	message := fmt.Sprintf(
		"⚠️ Session error: %s\n\nThe session is still alive — send a message to retry.",
		logger.Redact(err.Error()),
	)

	reported, outputErr := s.store.RecordSessionStartFailure(ctx, sessionID, message)
	if outputErr != nil {
		logger.Ctx(ctx).Named("daemon.runner").Warn("enqueue_unstarted_error_output", zap.Error(outputErr))
		return
	}

	if !reported {
		return
	}

	s.publish(sessionID, sessionevent.Notification{
		Type:    sessionevent.NotifyMessage,
		Message: message,
	})
}

func (s *Service) publishIdle(sessionID int64) {
	if s.HasActiveLoop(sessionID) {
		return
	}

	s.publish(sessionID, sessionevent.Notification{
		Type: sessionevent.NotifyStateChanged, Status: controllerapi.StateIdle,
	})
}

// The end report follows agent cleanup, so failure publication cannot race the previous run.
func (s *Service) handleRunError(ctx context.Context, sessionID int64, reported bool, runErr error) {
	if ctx.Err() != nil {
		// Shutdown leaves the session resumable without an error receipt.
		return
	}

	logger.Ctx(ctx).Warn("session_error", zap.Int64("session_id", sessionID), zap.Error(runErr))

	if reported {
		return
	}

	message := fmt.Sprintf(
		"⚠️ Session error: %s\n\nThe session is still alive — send a message to continue.",
		logger.Redact(runErr.Error()),
	)

	s.publish(sessionID, sessionevent.Notification{
		Type:    sessionevent.NotifyMessage,
		Message: message,
	})
}
