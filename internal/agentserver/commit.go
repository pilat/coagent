package agentserver

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// Commit derives host rows and run authority from stored input before exposing output.
func (s *Server) Commit(ctx context.Context, request *agentv1.CommitRequest) (*agentv1.CommitResponse, error) {
	record, root, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var commit sessionwire.Commit
	if err := json.Unmarshal(request.GetCommit(), &commit); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	if err := checkLoopStatuses(commit.State, commit.Unfired.State); err != nil {
		return nil, err
	}

	if err := checkOutputs(record.ID, commit.Outputs, commit.Unfired.Outputs); err != nil {
		return nil, err
	}

	dropOutputAttributes(commit.Outputs, commit.Unfired.Outputs)
	commit.SessionID = record.ID
	commit.RootID = root
	commit.Mode = sessionwire.CommitLoop

	inputs, err := s.acceptInputs(ctx, record, commit)
	if err != nil {
		return nil, err
	}

	maskOutputs(commit.Outputs)
	maskOutputs(commit.Unfired.Outputs)
	s.composeRows(&commit, inputs)
	maskAccepts(commit.Accept)

	if err := s.joinTrails(ctx, record, &commit); err != nil {
		return nil, err
	}

	result, err := s.store.Commit(ctx, commit)
	if err != nil {
		return nil, callError(err)
	}

	s.openAcceptedGrant(commit, inputs)
	s.endRunGrant(commit)
	result.OpenCommand = s.openCommand(commit.SessionID)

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
			rows = append(rows, *row)
		}
	}

	rows = append(rows, toolRows(commit.ToolOutputs)...)
	rows = append(rows, commit.Outputs...)

	if commit.ClosesRun {
		if g := s.currentGrant(commit.SessionID); g != nil {
			row := releasingNotice(g.inputID, "activation:expired", g.command+" was not changed")
			rows = append(rows, row)
		}
	}

	commit.Outputs = rows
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

			if !sessionwire.LoopOutputKey(output.Key) {
				return connect.Errorf(
					connect.CodePermissionDenied,
					"output key %q is not written by the agent loop",
					output.Key,
				)
			}
		}
	}

	return nil
}

func checkLoopStatuses(states ...sessionwire.StatePatch) error {
	for _, state := range states {
		if state.Status != nil && !state.Status.LoopOwned() {
			return connect.Errorf(
				connect.CodePermissionDenied,
				"session status %q is not set by the agent loop",
				*state.Status,
			)
		}
	}

	return nil
}

func dropOutputAttributes(groups ...[]sessionwire.Output) {
	for _, outputs := range groups {
		for i := range outputs {
			outputs[i].Attributes = nil
		}
	}
}

func maskAccepts(accepts []sessionwire.Accept) {
	for i := range accepts {
		accepts[i].Reason = logger.Redact(accepts[i].Reason)
		accepts[i].SkillName = logger.Redact(accepts[i].SkillName)
	}
}

func (s *Server) acceptInputs(
	ctx context.Context,
	record *sessionwire.SessionRecord,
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

		if accept.SkillName != "" && !skillReceiptAllowed(record, input, accept) {
			return nil, connect.Errorf(connect.CodePermissionDenied, "input %d cannot activate a skill", input.ID)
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
		return sessionwire.IsLoopCommand(command)
	}

	return false
}

func skillReceiptAllowed(
	record *sessionwire.SessionRecord,
	input *sessionwire.InboxInput,
	accept sessionwire.Accept,
) bool {
	return accept.State == sessionwire.InputStateAccepted && input.Source == sessionwire.InputSourceUser &&
		record.ParentID == 0 && input.Command() == tool.SkillCommand
}
