package agentserver

import (
	"context"
	"encoding/json"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Commit derives host rows and run authority from stored input before exposing output.
func (s *Server) Commit(ctx context.Context, request *agentv1.CommitRequest) (*agentv1.CommitResponse, error) {
	id, root, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var commit sessionwire.Commit
	if err := json.Unmarshal(request.GetCommit(), &commit); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	if err := checkOutputs(id, commit.Outputs, commit.Unfired.Outputs); err != nil {
		return nil, err
	}

	commit.SessionID = id
	commit.RootID = root
	commit.Mode = sessionwire.CommitLoop

	inputs, err := s.acceptInputs(ctx, commit)
	if err != nil {
		return nil, err
	}

	s.composeRows(&commit, inputs)

	if err := s.joinTrails(ctx, &commit); err != nil {
		return nil, err
	}

	result, err := s.store.Commit(ctx, commit)
	if err != nil {
		return nil, callError(err)
	}

	result.OpenCommand = s.finishGrant(commit, inputs)

	data, err := encode(result, nil)
	if err != nil {
		return nil, err
	}

	return &agentv1.CommitResponse{Result: data}, nil
}

func (s *Server) composeRows(commit *sessionwire.Commit, inputs map[int64]*sessionwire.InboxInput) {
	var rows []sessionwire.Output

	for _, accept := range commit.Accept {
		if row := inputRow(inputs[accept.InputID], accept); row != nil {
			row.Content = logger.Redact(row.Content)
			rows = append(rows, *row)
		}
	}

	rows = append(rows, toolRows(commit.ToolOutputs)...)
	maskOutputs(commit.Outputs)
	maskOutputs(commit.Unfired.Outputs)
	rows = append(rows, commit.Outputs...)

	if commit.ClosesRun {
		if g := s.currentGrant(commit.SessionID); g != nil {
			row := hostRow(g.inputID, "activation:expired", g.command+" was not changed", false, true)
			row.Content = logger.Redact(row.Content)
			rows = append(rows, row)
		}
	}

	commit.Outputs = rows

	for i := range commit.Accept {
		commit.Accept[i].Reason = logger.Redact(commit.Accept[i].Reason)
		commit.Accept[i].SkillName = logger.Redact(commit.Accept[i].SkillName)
	}
}

func checkOutputs(sessionID int64, groups ...[]sessionwire.Output) error {
	for _, outputs := range groups {
		for i := range outputs {
			output := &outputs[i]
			if output.Type != sessionwire.OutputMessage {
				return connect.Errorf(
					connect.CodePermissionDenied,
					"output type %q is not written by the agent loop",
					output.Type,
				)
			}

			if output.Session != 0 && output.Session != sessionID {
				return connect.Errorf(
					connect.CodePermissionDenied,
					"output session %d is outside the calling session",
					output.Session,
				)
			}

			if !loopKey(output.Key) {
				return connect.Errorf(
					connect.CodePermissionDenied,
					"output key %q is not written by the agent loop",
					output.Key,
				)
			}

			output.Attributes = nil
		}
	}

	return nil
}

func loopKey(key string) bool {
	if key == "" {
		return true
	}

	for _, prefix := range []string{"compaction:", "empty:", "integrity:", "projection-error:", "run:"} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}

	parts := strings.SplitN(key, ":", 4)
	if len(parts) != 4 || parts[0] != "input" || parts[1] == "" || parts[2] != "compact" {
		return false
	}

	switch parts[3] {
	case "deferred", "started", "succeeded", "parked", "nothing", "failed":
		return true
	default:
		return false
	}
}

func (s *Server) acceptInputs(
	ctx context.Context,
	commit sessionwire.Commit,
) (map[int64]*sessionwire.InboxInput, error) {
	inputs := make(map[int64]*sessionwire.InboxInput)
	if len(commit.Accept) == 0 {
		return inputs, nil
	}

	pending, err := s.store.ListPending(ctx, commit.SessionID)
	if err != nil {
		return nil, callError(err)
	}

	for _, input := range pending {
		inputs[input.ID] = input
	}

	for _, accept := range commit.Accept {
		input := inputs[accept.InputID]
		if input == nil {
			return nil, callError(sessionwire.ErrInputResolved)
		}

		if !acceptStateAllowed(input, accept.State) {
			return nil, connect.Errorf(connect.CodePermissionDenied, "input %d must be accepted", input.ID)
		}
	}

	return inputs, nil
}

func acceptStateAllowed(input *sessionwire.InboxInput, state sessionwire.InputState) bool {
	if input.Source == sessionwire.InputSourceCallResult || state == sessionwire.InputStateAccepted {
		return true
	}

	command := input.Command()
	if state == sessionwire.InputStateRejected {
		return input.Source == sessionwire.InputSourceUser && command != ""
	}

	if state == sessionwire.InputStateHandled {
		return command == "/help" || command == "/status" || command == "/schedules" || command == "/compact"
	}

	return false
}
