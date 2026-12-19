package agentclient

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

// Follow checks ordering while dispatching the control stream until it closes.
func (c *Client) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	stream, err := c.control.Attach(ctx, &agentv1.AttachRequest{BuildVersion: version.Version})
	if err != nil {
		return restoreError(err)
	}
	defer stream.Close()

	var sequence uint64

	for {
		message, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return restoreError(err)
		}

		sequence++
		if message.GetSequence() != sequence {
			return fmt.Errorf("agent control sequence %d, want %d", message.GetSequence(), sequence)
		}

		consume(message)
	}
}

// Answer returns one control request's outcome to the server.
func (c *Client) Answer(ctx context.Context, requestID uint64,
	previews map[string]sessionwire.OutputPreview, answerErr error,
) error {
	request := &agentv1.AnswerRequest{RequestId: requestID}
	if answerErr != nil {
		request.Error = answerErr.Error()
	}

	for id, preview := range previews {
		request.Previews = append(request.Previews, &agentv1.ProcessPreview{
			ProcessId: id,
			Text:      preview.Text,
			Status:    preview.Status,
		})
	}

	_, err := c.control.Answer(ctx, request)

	return restoreError(err)
}

// OpenSession loads the server's snapshot for this activated run.
func (c *Client) OpenSession(ctx context.Context, sessionID int64) (sessionwire.Opening, error) {
	response, err := c.sessions.OpenSession(ctx, &agentv1.OpenSessionRequest{SessionId: sessionID})
	if err != nil {
		return sessionwire.Opening{}, restoreError(err)
	}

	return decode[sessionwire.Opening](response.GetOpening())
}

// LoadSources refreshes the server-owned files and launch facts for one run.
func (c *Client) LoadSources(ctx context.Context, sessionID int64) (sessionwire.Sources, error) {
	response, err := c.sessions.LoadSources(ctx, &agentv1.LoadSourcesRequest{SessionId: sessionID})
	if err != nil {
		return sessionwire.Sources{}, restoreError(err)
	}

	return decode[sessionwire.Sources](response.GetSources())
}

// ReportRunStart marks this activation running once assembly has succeeded.
func (c *Client) ReportRunStart(ctx context.Context, sessionID int64) error {
	_, err := c.control.ReportRunStart(ctx, &agentv1.ReportRunStartRequest{SessionId: sessionID})

	return restoreError(err)
}

// ReportRunEnd releases this run's rights after its session has closed.
func (c *Client) ReportRunEnd(ctx context.Context, sessionID int64, report sessionwire.RunEnd) error {
	_, err := c.control.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId:            sessionID,
		Skipped:              report.Skipped,
		OpenError:            report.OpenError,
		RunError:             report.RunError,
		Panicked:             report.Panicked,
		Answered:             report.Answered,
		Suspended:            report.Suspended,
		BudgetFired:          report.BudgetFired,
		ErrorReported:        report.ErrorReported,
		DeferNoticeAnnounced: report.DeferNoticeAnnounced,
	})

	return restoreError(err)
}
