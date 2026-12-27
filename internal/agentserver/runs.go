package agentserver

import (
	"context"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Run holds one activation's rights until its end report; the server's run mutex guards its state.
type Run struct {
	calls   sync.WaitGroup
	choices []ModelChoice
	grant   *grant
	opening sessionwire.Opening
	control *control
	started bool
	end     chan sessionwire.RunEnd
	err     error
}

// Activate captures this run's opening before asking the tree's agent to open it.
func (s *Server) Activate(rootID int64, opening sessionwire.Opening, pending, settled bool) *Run {
	commands := s.treeControl(rootID)
	s.runMu.Lock()
	defer s.runMu.Unlock()

	run := s.runs[opening.Record.ID]
	run.opening = opening
	run.control = commands

	err := ErrAgentEnded
	if commands != nil {
		err = commands.send(&agentv1.AttachResponse{
			Message: &agentv1.AttachResponse_Activate{Activate: &agentv1.Activate{
				SessionId:         opening.Record.ID,
				InputPending:      pending,
				ActivationSettled: settled,
			}},
		})
	}

	if err != nil {
		s.closeRun(opening.Record.ID)

		run.err = err
		run.end <- sessionwire.RunEnd{}
	}

	return run
}

// Wait forwards cancellation once, then joins the end report before returning.
func (r *Run) Wait(ctx context.Context) (sessionwire.RunEnd, error) {
	var report sessionwire.RunEnd
	var timer *time.Timer

	select {
	case report = <-r.end:
	case <-ctx.Done():
		if r.control != nil {
			r.control.mu.Lock()

			switch {
			case r.control.unreachable():
				r.control.mark(errNotLaunched)
			case !r.control.ended:
				r.control.enqueue(&agentv1.AttachResponse{
					Message: &agentv1.AttachResponse_Stop{Stop: &agentv1.Stop{SessionId: r.opening.Record.ID}},
				})

				timer = r.control.watch(stopTimeout, ErrStopOverdue, 0)
			}
			r.control.mu.Unlock()
		}

		report = <-r.end
	}

	if timer != nil {
		timer.Stop()
	}

	r.calls.Wait()
	closeModels(r.choices)

	return report, r.err
}

// OpenSession returns only the facts of an activated run belonging to the caller.
func (s *Server) OpenSession(
	ctx context.Context,
	request *agentv1.OpenSessionRequest,
) (*agentv1.OpenSessionResponse, error) {
	if _, _, err := s.caller(ctx, request.GetSessionId()); err != nil {
		return nil, err
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()

	run, err := s.activated(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	data, err := encode(run.opening, nil)
	if err != nil {
		return nil, err
	}

	return &agentv1.OpenSessionResponse{Opening: data}, nil
}

// ReportRunStart accepts one start per activation before publishing its running state.
func (s *Server) ReportRunStart(ctx context.Context,
	request *agentv1.ReportRunStartRequest,
) (*agentv1.ReportRunStartResponse, error) {
	if _, _, err := s.caller(ctx, request.GetSessionId()); err != nil {
		return nil, err
	}

	s.runMu.Lock()

	run, err := s.activated(ctx, request.GetSessionId())
	if err != nil {
		s.runMu.Unlock()

		return nil, err
	}

	if run.started {
		s.runMu.Unlock()

		return nil, connect.Errorf(
			connect.CodePermissionDenied,
			"session %d has already started its run",
			request.GetSessionId(),
		)
	}

	run.started = true

	s.runMu.Unlock()
	s.events.RunStarted(request.GetSessionId())

	return &agentv1.ReportRunStartResponse{}, nil
}

// ReportRunEnd revokes rights before releasing the runner waiting for the report.
func (s *Server) ReportRunEnd(ctx context.Context,
	request *agentv1.ReportRunEndRequest,
) (*agentv1.ReportRunEndResponse, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	run, err := s.activated(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	run.control.mu.Lock()
	defer run.control.mu.Unlock()
	// A missed agent's cancelled report must not bypass the loss sweep with a session error.
	if run.control.missed {
		return nil, callError(ErrAgentEnded)
	}

	s.closeRun(request.GetSessionId())

	run.end <- sessionwire.RunEnd{
		Skipped:              request.GetSkipped(),
		OpenError:            logger.Redact(request.GetOpenError()),
		RunError:             logger.Redact(request.GetRunError()),
		Panicked:             request.GetPanicked(),
		Answered:             request.GetAnswered(),
		Suspended:            request.GetSuspended(),
		BudgetFired:          request.GetBudgetFired(),
		ErrorReported:        request.GetErrorReported(),
		DeferNoticeAnnounced: request.GetDeferNoticeAnnounced(),
	}

	return &agentv1.ReportRunEndResponse{}, nil
}

func (s *Server) activated(ctx context.Context, sessionID int64) (*Run, error) {
	run := s.runs[sessionID]
	if run == nil || run.control == nil || run.control != ctx.Value(controlKey{}) {
		return nil, connect.Errorf(connect.CodePermissionDenied, "session %d has no activated run", sessionID)
	}

	return run, nil
}
