package daemon

import (
	"context"
	"fmt"
	"sort"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/progress"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

type waitingProjection struct {
	wait sessionevent.WaitItem
	key  string
}

// currentStatus renders a root's /status text naming the model it runs on.
func (s *Service) currentStatus(ctx context.Context, rootID int64) (string, error) {
	snapshot, err := s.progress.Snapshot(ctx, rootID)
	if err != nil {
		return "", fmt.Errorf("current status: %w", err)
	}

	if running := config.RunningModel(s.build.Config, snapshot.Model); running != snapshot.Model {
		snapshot.Model, snapshot.RecordedModel = running, snapshot.Model
	}

	return progress.RenderFull(snapshot), nil
}

func (s *Service) updateLive(sessionID int64) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()

	s.updateLiveLocked(sessionID)
}

func (s *Service) updateLiveLocked(sessionID int64) {
	live := progressruntime.Live{Active: s.HasActiveLoop(sessionID)}
	if runner, exists := s.runners.load(sessionID); exists {
		projection := runner.Context()
		live.Context = progress.Context{
			Used: projection.Used, Max: projection.Max,
			Approximate: projection.Approximate, Available: projection.Available, Parts: projection.Parts,
		}
	}

	s.progress.SetLive(sessionID, live)
}

func (s *Service) publishWaiting(ctx context.Context, sessionID int64) {
	projections := s.collectWaitingProjections(ctx, sessionID)
	if len(projections) == 0 {
		return
	}

	waits := make([]sessionevent.WaitItem, len(projections))
	for i, projection := range projections {
		waits[i] = projection.wait
	}

	s.publish(sessionID, sessionevent.Notification{
		Type: sessionevent.NotifyWaiting, Message: sessionevent.FormatWaiting(waits), Waiting: waits,
	})
}

func (s *Service) collectWaitingProjections(ctx context.Context, sessionID int64) []waitingProjection {
	projections := make([]waitingProjection, 0)
	log := logger.Ctx(ctx).Named("daemon.waiting")

	sleeps, err := s.schedules.PendingSleeps(ctx, sessionID)
	if err != nil {
		log.Warn("list_pending_sleeps", zap.Error(err))
	} else {
		for _, sleep := range sleeps {
			wakeAt := sleep.WakeAt
			projections = append(projections, waitingProjection{
				wait: sessionevent.WaitItem{Kind: sessionevent.WaitSleep, WakeAt: &wakeAt},
				key:  "1:" + sleep.CallID,
			})
		}
	}

	links, err := s.links.ListPendingChildLinks(ctx, sessionID)
	if err != nil {
		log.Warn("list_subagents", zap.Error(err))
	} else {
		for _, link := range links {
			if link.Blocking && !link.Terminal() && link.State != sessionwire.SubagentStateStopped {
				projections = append(projections, waitingProjection{
					wait: sessionevent.WaitItem{Kind: sessionevent.WaitSubagent, ChildID: link.ChildID},
					key:  fmt.Sprintf("0:%020d:%020d", link.ChildID, link.ActivationSeq),
				})
			}
		}
	}

	sort.Slice(projections, func(i, j int) bool { return projections[i].key < projections[j].key })

	return projections
}
