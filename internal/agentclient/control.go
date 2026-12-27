package agentclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

// Follow checks ordering while dispatching the control stream until it closes.
func (c *Client) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	shutdown := false
	defer func() {
		if !shutdown {
			c.lost.Store(true)
		}
	}()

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

		if message.GetShutdown() != nil {
			shutdown = true
		}

		consume(message)
	}
}

// Answer returns one control request's outcome to the server.
func (c *Client) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	request.Error = strings.ToValidUTF8(request.GetError(), "\uFFFD")
	request.Path = strings.ToValidUTF8(request.GetPath(), "\uFFFD")

	request.Branch = strings.ToValidUTF8(request.GetBranch(), "\uFFFD")
	for _, preview := range request.GetPreviews() {
		preview.ProcessId = strings.ToValidUTF8(preview.GetProcessId(), "\uFFFD")
		preview.Text = strings.ToValidUTF8(preview.GetText(), "\uFFFD")
		preview.Status = strings.ToValidUTF8(preview.GetStatus(), "\uFFFD")
	}

	for _, file := range request.GetFiles() {
		file.Refusal = strings.ToValidUTF8(file.GetRefusal(), "\uFFFD")
	}

	for _, skill := range request.GetSkills() {
		skill.Name = strings.ToValidUTF8(skill.GetName(), "\uFFFD")
		skill.Description = strings.ToValidUTF8(skill.GetDescription(), "\uFFFD")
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
	if c.lost.Load() {
		return errors.New(sessionwire.AgentEndedText)
	}

	_, err := c.control.ReportRunEnd(ctx, &agentv1.ReportRunEndRequest{
		SessionId:            sessionID,
		Skipped:              report.Skipped,
		OpenError:            strings.ToValidUTF8(report.OpenError, "\uFFFD"),
		RunError:             strings.ToValidUTF8(report.RunError, "\uFFFD"),
		Panicked:             report.Panicked,
		Answered:             report.Answered,
		Suspended:            report.Suspended,
		BudgetFired:          report.BudgetFired,
		ErrorReported:        report.ErrorReported,
		DeferNoticeAnnounced: report.DeferNoticeAnnounced,
	})

	return restoreError(err)
}
