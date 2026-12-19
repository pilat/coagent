package agentserver

import (
	"context"
	"time"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

const recoverTimeout = 30 * time.Second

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
	})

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

	ctx, cancel := context.WithTimeout(ctx, recoverTimeout)
	defer cancel()

	request := &agentv1.RecoverProcesses{}

	for _, process := range processes {
		request.Processes = append(request.Processes, processMessage(process))
	}

	previews, err := commands.ask(ctx, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RecoverProcesses{RecoverProcesses: request},
	})
	if err != nil {
		return nil, err
	}

	requested := make(map[string]sessionwire.OutputPreview, len(processes))
	for _, process := range processes {
		if preview, exists := previews[process.ID]; exists {
			requested[process.ID] = preview
		}
	}

	return requested, nil
}

func (c *control) ask(ctx context.Context,
	message *agentv1.AttachResponse,
) (map[string]sessionwire.OutputPreview, error) {
	pending := c.requestAnswer(message)

	select {
	case err := <-pending.done:
		return pending.previews, err
	case <-ctx.Done():
		c.forget(message.GetRequestId())

		return nil, ctx.Err()
	}
}
