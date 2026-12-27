package agentserver

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	recoverTimeout = 30 * time.Second
	readTimeout    = 10 * time.Second
	uploadTimeout  = 30 * time.Second
	skillsTimeout  = 5 * time.Minute
	stopTimeout    = 30 * time.Second
	modelTimeout   = 10 * time.Second
)

// CancelProcesses joins only the named sessions; a missing agent has no live owners.
func (s *Server) CancelProcesses(
	ctx context.Context,
	rootID int64,
	sessionIDs []int64,
	intent sessionwire.ProcessIntent,
) error {
	commands := s.treeControl(rootID)
	if commands == nil {
		return nil
	}

	answer := commands.requestWithin(stopTimeout, ErrStopOverdue, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_CancelProcesses{CancelProcesses: &agentv1.CancelProcesses{
			SessionIds: sessionIDs,
			HostIntent: string(intent),
		}},
	})
	select {
	case err := <-answer:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RecoverProcesses requires an agent's confirmation and accepts previews only for the requested rows.
func (s *Server) RecoverProcesses(
	ctx context.Context,
	rootID int64,
	processes []sessionwire.Process,
) (map[string]sessionwire.OutputPreview, error) {
	commands := s.treeControl(rootID)
	if commands == nil {
		return nil, ErrAgentEnded
	}

	request := &agentv1.RecoverProcesses{}

	for _, process := range processes {
		request.Processes = append(request.Processes, processMessage(process))
	}

	response, err := commands.ask(ctx, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RecoverProcesses{RecoverProcesses: request},
	}, recoverTimeout, errAnswerOverdue)
	if err != nil {
		return nil, err
	}

	requested := make(map[string]sessionwire.OutputPreview, len(processes))

	previews := make(map[string]sessionwire.OutputPreview, len(response.GetPreviews()))
	for _, preview := range response.GetPreviews() {
		previews[preview.GetProcessId()] = boundedProcessPreview(preview.GetStatus(), preview.GetText())
	}

	for _, process := range processes {
		if preview, exists := previews[process.ID]; exists {
			requested[process.ID] = preview
		}
	}

	return requested, nil
}

func (c *control) ask(ctx context.Context,
	message *agentv1.AttachResponse,
	timeout time.Duration,
	overdueCause error,
) (*agentv1.AnswerRequest, error) {
	pending := c.requestAnswer(message)
	started := time.Now()
	recovery := message.GetRecoverProcesses() != nil
	wait, _ := c.answerWait(started, timeout, recovery)

	timer := time.NewTimer(min(timeout, wait))
	defer timer.Stop()

	for {
		select {
		case err := <-pending.done:
			return pending.response, err
		case <-ctx.Done():
			c.forget(message.GetRequestId())
			return nil, ctx.Err()
		case <-timer.C:
			remaining, preparing := c.answerWait(started, timeout, recovery)

			if remaining > 0 {
				timer.Reset(min(timeout, remaining))
				continue
			}

			c.forget(message.GetRequestId())

			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			if overdueCause != nil && !preparing && c.miss(overdueCause) {
				return nil, ErrAgentEnded
			}

			return nil, context.DeadlineExceeded
		}
	}
}

func (c *control) answerWait(started time.Time, timeout time.Duration, recovery bool) (time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch {
	case recovery:
		return timeout - time.Since(started), false
	case c.unreachable():
		return attachTimeout - time.Since(c.createdAt), true
	case !c.attached:
		return timeout, false
	default:
		if c.attachedAt.After(started) {
			started = c.attachedAt
		}

		return timeout - time.Since(started), false
	}
}

func (c *control) forget(requestID uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	pending := c.requests[requestID]
	if pending == nil {
		return
	}

	if pending.timer != nil {
		pending.timer.Stop()
	}

	delete(c.requests, requestID)
	c.abandoned[requestID] = struct{}{}
}

func (c *control) requestWithin(timeout time.Duration, cause error, message *agentv1.AttachResponse) <-chan error {
	pending := c.requestAnswer(message)
	c.mu.Lock()
	if c.requests[message.GetRequestId()] == pending {
		pending.timer = c.watch(timeout, cause, message.GetRequestId())
	}
	c.mu.Unlock()

	return pending.done
}

func (s *Server) readAnswer(ctx context.Context, rootID int64,
	message *agentv1.AttachResponse, timeout time.Duration, overdueCause error,
) (*agentv1.AnswerRequest, error) {
	log := logger.Ctx(ctx).Named("agentserver.control_requests")

	commands := s.treeControl(rootID)
	if commands == nil {
		return nil, ErrNoAnswer
	}

	response, err := commands.ask(ctx, message, timeout, overdueCause)
	// Expired waits with a cause already end the agent and are logged.
	if overdueCause == nil && errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		log.Warn("answer_overdue", zap.Int64("root_id", rootID))
	}

	if errors.Is(err, ErrAgentEnded) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, ErrNoAnswer
	}

	return response, err
}
