package agentclient

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// RegisterProcess sends launch facts; the server derives ownership, output path and initial state.
func (c *Client) RegisterProcess(ctx context.Context, sessionID int64, process sessionwire.Process) error {
	_, err := c.processes.RegisterProcess(ctx, &agentv1.RegisterProcessRequest{
		SessionId:  sessionID,
		ProcessId:  process.ID,
		ToolCallId: process.ToolCallID,
		CreatedAt:  timestamppb.New(process.CreatedAt),
		Deadline:   timestamppb.New(process.Deadline),
		Advertised: process.AdvertisedAt != nil,
	})

	return restoreError(err)
}

// UpdateProcessOutput can update only a process belonging to the calling session.
func (c *Client) UpdateProcessOutput(ctx context.Context, sessionID int64, processID string, size int64) error {
	_, err := c.processes.UpdateProcessOutput(ctx, &agentv1.UpdateProcessOutputRequest{
		SessionId: sessionID, ProcessId: processID, OutputSize: size,
	})

	return restoreError(err)
}

// AdvertiseProcess reports whether this call promoted a running foreground candidate.
func (c *Client) AdvertiseProcess(ctx context.Context, sessionID int64, processID string) (bool, error) {
	response, err := c.processes.AdvertiseProcess(ctx, &agentv1.AdvertiseProcessRequest{
		SessionId: sessionID, ProcessId: processID,
	})

	return response.GetAdvertised(), restoreError(err)
}

// FinalizeProcess returns the stored outcome, including any cause the server recorded first.
func (c *Client) FinalizeProcess(
	ctx context.Context,
	sessionID int64,
	processID string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	request := &agentv1.FinalizeProcessRequest{
		SessionId:     sessionID,
		ProcessId:     processID,
		State:         string(end.State),
		HostIntent:    string(end.HostIntent),
		OutputSize:    end.OutputSize,
		Preview:       end.Preview.Text,
		PreviewStatus: end.Preview.Status,
	}

	if end.ExitCode != nil {
		exitCode := int64(*end.ExitCode)
		request.ExitCode = &exitCode
	}

	response, err := c.processes.FinalizeProcess(ctx, request)
	if err != nil {
		return sessionwire.Process{}, restoreError(err)
	}

	return processRecord(response.GetProcess()), nil
}

// ListRunningProcesses omits foreground candidates that the calling session has not been told about.
func (c *Client) ListRunningProcesses(ctx context.Context, sessionID int64) ([]sessionwire.Process, error) {
	response, err := c.processes.ListRunningProcesses(ctx, &agentv1.ListRunningProcessesRequest{SessionId: sessionID})
	if err != nil {
		return nil, restoreError(err)
	}

	return ProcessRecords(response.GetProcesses()), nil
}

// GetProcess preserves ErrProcessNotFound for both missing and foreign-owned processes.
func (c *Client) GetProcess(ctx context.Context, sessionID int64, processID string) (sessionwire.Process, error) {
	response, err := c.processes.GetProcess(ctx, &agentv1.GetProcessRequest{SessionId: sessionID, ProcessId: processID})
	if err != nil {
		return sessionwire.Process{}, restoreError(err)
	}

	return processRecord(response.GetProcess()), nil
}

// ProcessRecords converts process facts received in either ledger replies or control requests.
func ProcessRecords(messages []*agentv1.Process) []sessionwire.Process {
	if len(messages) == 0 {
		return nil
	}

	processes := make([]sessionwire.Process, 0, len(messages))
	for _, message := range messages {
		processes = append(processes, processRecord(message))
	}

	return processes
}

func processRecord(message *agentv1.Process) sessionwire.Process {
	process := sessionwire.Process{
		ID:            message.GetId(),
		SessionID:     message.GetSessionId(),
		RootSessionID: message.GetRootSessionId(),
		ToolCallID:    message.GetToolCallId(),
		OutputPath:    message.GetOutputPath(),
		Deadline:      message.GetDeadline().AsTime(),
		CreatedAt:     message.GetCreatedAt().AsTime(),
		OutputSize:    message.GetOutputSize(),
		HostIntent:    sessionwire.ProcessIntent(message.GetHostIntent()),
		State:         sessionwire.ProcessState(message.GetState()),
	}

	if message.GetAdvertisedAt() != nil {
		advertisedAt := message.GetAdvertisedAt().AsTime()
		process.AdvertisedAt = &advertisedAt
	}

	if message.GetFinishedAt() != nil {
		finishedAt := message.GetFinishedAt().AsTime()
		process.FinishedAt = &finishedAt
	}

	if message.ExitCode != nil {
		exitCode := int(*message.ExitCode)
		process.ExitCode = &exitCode
	}

	return process
}
