package agentserver

import (
	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

var grantedCalls = map[string]string{
	agentv1connect.ConfigServiceReadConfigProcedure:           tool.ConfigCommand,
	agentv1connect.ConfigServiceEditConfigProcedure:           tool.ConfigCommand,
	agentv1connect.McpRegistryServiceChangeMcpServerProcedure: tool.ConfigCommand,
	agentv1connect.BudgetServiceChangeBudgetProcedure:         tool.BudgetCommand,
}

type grant struct {
	inputID int64
	command string
	taken   bool
}

func (s *Server) openGrant(sessionID, inputID int64, command string) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	for _, declared := range grantedCalls {
		if declared == command {
			if r := s.runs[sessionID]; r != nil {
				r.grant = &grant{
					inputID: inputID,
					command: command,
				}
			}

			return
		}
	}
}

func (s *Server) currentGrant(sessionID int64) *grant {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	if r := s.runs[sessionID]; r != nil && r.grant != nil && !r.grant.taken {
		return &grant{
			inputID: r.grant.inputID,
			command: r.grant.command,
		}
	}

	return nil
}

func (s *Server) requireGrant(sessionID int64, procedure string) error {
	command := grantedCalls[procedure]
	g := s.currentGrant(sessionID)

	if g == nil || g.command != command {
		return connect.Errorf(connect.CodePermissionDenied, "%s", sessionwire.CommandTurnRefusalText(command))
	}

	return nil
}

func (s *Server) spendGrant(sessionID int64, procedure string, change func(inputID int64) (bool, error)) error {
	command := grantedCalls[procedure]

	s.runMu.Lock()
	r := s.runs[sessionID]

	if r == nil || r.grant == nil || r.grant.taken || r.grant.command != command {
		s.runMu.Unlock()

		return connect.Errorf(connect.CodePermissionDenied, "%s", sessionwire.CommandTurnRefusalText(command))
	}

	g := r.grant
	g.taken = true
	s.runMu.Unlock()

	applied, err := change(g.inputID)
	if !applied {
		s.runMu.Lock()
		g.taken = false
		s.runMu.Unlock()
	}

	return err
}

func (s *Server) openAcceptedGrant(commit sessionwire.Commit, inputs map[int64]*sessionwire.InboxInput) {
	for _, accept := range commit.Accept {
		input := inputs[accept.InputID]
		if opensGrant(commit, input, accept) {
			s.openGrant(commit.SessionID, input.ID, input.Command())
		}
	}
}

func opensGrant(commit sessionwire.Commit, input *sessionwire.InboxInput, accept sessionwire.Accept) bool {
	return input.Source == sessionwire.InputSourceUser && accept.State == sessionwire.InputStateAccepted &&
		commit.SessionID == commit.RootID
}

func (s *Server) endRunGrant(commit sessionwire.Commit) {
	if !commit.ClosesRun {
		return
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()

	if r := s.runs[commit.SessionID]; r != nil {
		r.grant = nil
	}
}

func (s *Server) openCommand(sessionID int64) string {
	if g := s.currentGrant(sessionID); g != nil {
		return g.command
	}

	return ""
}
