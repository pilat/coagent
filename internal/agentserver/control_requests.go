package agentserver

import (
	"context"
	"errors"
	"time"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	recoverTimeout = 30 * time.Second
	readTimeout    = 10 * time.Second
	uploadTimeout  = 30 * time.Second
	skillsTimeout  = 5 * time.Minute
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

	_, err := commands.ask(ctx, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_CancelProcesses{CancelProcesses: &agentv1.CancelProcesses{
			SessionIds: sessionIDs,
			HostIntent: string(intent),
		}},
	}, 0)

	return err
}

// RecoverProcesses requires an agent's confirmation and accepts previews only for the requested rows.
func (s *Server) RecoverProcesses(
	ctx context.Context,
	rootID int64,
	processes []sessionwire.Process,
) (map[string]sessionwire.OutputPreview, error) {
	commands := s.treeControl(rootID)
	if commands == nil {
		return nil, errAgentEnded
	}

	request := &agentv1.RecoverProcesses{}

	for _, process := range processes {
		request.Processes = append(request.Processes, processMessage(process))
	}

	response, err := commands.ask(ctx, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RecoverProcesses{RecoverProcesses: request},
	}, recoverTimeout)
	if err != nil {
		return nil, err
	}

	requested := make(map[string]sessionwire.OutputPreview, len(processes))

	previews := make(map[string]sessionwire.OutputPreview, len(response.GetPreviews()))
	for _, preview := range response.GetPreviews() {
		previews[preview.GetProcessId()] = sessionwire.OutputPreview{
			Text:   preview.GetText(),
			Status: preview.GetStatus(),
		}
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
) (*agentv1.AnswerRequest, error) {
	if timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	pending := c.requestAnswer(message)

	select {
	case err := <-pending.done:
		return pending.response, err
	case <-ctx.Done():
		c.forget(message.GetRequestId())

		return nil, ctx.Err()
	}
}

func (s *Server) readAnswer(ctx context.Context, rootID int64,
	message *agentv1.AttachResponse, timeout time.Duration,
) (*agentv1.AnswerRequest, error) {
	commands := s.treeControl(rootID)
	if commands == nil {
		return nil, ErrNoAnswer
	}

	response, err := commands.ask(ctx, message, timeout)
	if errors.Is(err, errAgentEnded) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, ErrNoAnswer
	}

	return response, err
}
