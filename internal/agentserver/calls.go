package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
)

type callKey struct{}

type handlerCall struct {
	control *control
	run     *Run
	skipRun bool
}

func (s *Server) joinRun(ctx context.Context, sessionID int64) {
	call, _ := ctx.Value(callKey{}).(*handlerCall)
	if call == nil || call.skipRun || call.run != nil {
		return
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()

	if run := s.runs[sessionID]; run != nil && run.control == call.control {
		run.calls.Add(1)
		call.run = run
	}
}

func newHandlerCall(commands *control, procedure string) *handlerCall {
	return &handlerCall{
		control: commands,
		skipRun: procedure == agentv1connect.SessionServiceLoadSourcesProcedure,
	}
}

func (c *handlerCall) done() {
	if c.run != nil {
		c.run.calls.Done()
	}

	c.control.calls.Done()
}
