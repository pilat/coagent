package agentserver

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
)

// RegisterProcess accepts launch facts; the checked caller determines ownership and the output path.
func (s *Server) RegisterProcess(
	ctx context.Context,
	request *agentv1.RegisterProcessRequest,
) (*agentv1.RegisterProcessResponse, error) {
	owner, root, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	if err := validateProcessRegistration(request); err != nil {
		return nil, err
	}

	name, err := coagenthome.ProcessOutputName(owner.ProjectID, owner.ID, request.GetProcessId())
	if err != nil {
		return nil, callError(err)
	}

	path, err := coagenthome.Join(coagenthome.ProcessesDirName, name)
	if err != nil {
		return nil, callError(err)
	}

	process := sessionwire.Process{
		ID:            request.GetProcessId(),
		SessionID:     owner.ID,
		RootSessionID: root,
		ToolCallID:    request.GetToolCallId(),
		OutputPath:    path,
		CreatedAt:     request.GetCreatedAt().AsTime(),
		Deadline:      request.GetDeadline().AsTime(),
		State:         sessionwire.ProcessStateRunning,
	}

	if request.GetAdvertised() {
		process.AdvertisedAt = &process.CreatedAt
	}

	if err := s.processes.InsertProcess(ctx, process); err != nil {
		return nil, callError(err)
	}

	return &agentv1.RegisterProcessResponse{}, nil
}

// UpdateProcessOutput changes only a process owned by the checked calling session.
func (s *Server) UpdateProcessOutput(
	ctx context.Context,
	request *agentv1.UpdateProcessOutputRequest,
) (*agentv1.UpdateProcessOutputResponse, error) {
	if _, err := s.ownProcess(ctx, request.GetSessionId(), request.GetProcessId()); err != nil {
		return nil, err
	}

	if err := s.processes.UpdateOutputSize(ctx, request.GetProcessId(), request.GetOutputSize()); err != nil {
		return nil, callError(err)
	}

	return &agentv1.UpdateProcessOutputResponse{}, nil
}

// AdvertiseProcess returns false when the candidate has ended or was already advertised.
func (s *Server) AdvertiseProcess(
	ctx context.Context,
	request *agentv1.AdvertiseProcessRequest,
) (*agentv1.AdvertiseProcessResponse, error) {
	if _, err := s.ownProcess(ctx, request.GetSessionId(), request.GetProcessId()); err != nil {
		return nil, err
	}

	advertised, err := s.processes.Advertise(ctx, request.GetProcessId(), time.Now())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.AdvertiseProcessResponse{Advertised: advertised}, nil
}

// FinalizeProcess returns the stored winner; an earlier recorded cause takes precedence.
func (s *Server) FinalizeProcess(
	ctx context.Context,
	request *agentv1.FinalizeProcessRequest,
) (*agentv1.FinalizeProcessResponse, error) {
	if _, err := s.ownProcess(ctx, request.GetSessionId(), request.GetProcessId()); err != nil {
		return nil, err
	}

	if !sessionwire.ValidProcessEndState(sessionwire.ProcessState(request.GetState())) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid terminal process state %q", request.GetState())
	}

	end := sessionwire.ProcessEnd{
		State:      sessionwire.ProcessState(request.GetState()),
		HostIntent: sessionwire.ProcessIntent(request.GetHostIntent()),
		OutputSize: request.GetOutputSize(),
		Preview:    sessionwire.OutputPreview{Status: request.GetPreviewStatus(), Text: request.GetPreview()},
	}

	if request.ExitCode != nil {
		exitCode := int(*request.ExitCode)
		end.ExitCode = &exitCode
	}

	process, _, err := s.processes.Finalize(ctx, request.GetProcessId(), end)
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.FinalizeProcessResponse{Process: processMessage(process)}, nil
}

// ListRunningProcesses includes only the caller's advertised running processes, which the session was told about.
func (s *Server) ListRunningProcesses(
	ctx context.Context,
	request *agentv1.ListRunningProcessesRequest,
) (*agentv1.ListRunningProcessesResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	processes, err := s.processes.ListRunningBySessions(ctx, []int64{id})
	if err != nil {
		return nil, callError(err)
	}

	response := &agentv1.ListRunningProcessesResponse{}

	for _, process := range processes {
		if process.AdvertisedAt == nil {
			continue
		}

		response.Processes = append(response.Processes, processMessage(process))
	}

	return response, nil
}

// GetProcess returns NotFound for both missing rows and processes owned by another session.
func (s *Server) GetProcess(
	ctx context.Context,
	request *agentv1.GetProcessRequest,
) (*agentv1.GetProcessResponse, error) {
	process, err := s.ownProcess(ctx, request.GetSessionId(), request.GetProcessId())
	if err != nil {
		return nil, err
	}

	return &agentv1.GetProcessResponse{Process: processMessage(process)}, nil
}

func validateProcessRegistration(request *agentv1.RegisterProcessRequest) error {
	if !sessionwire.ValidProcessID(request.GetProcessId()) {
		return connect.Errorf(connect.CodeInvalidArgument, "invalid process id %q", request.GetProcessId())
	}

	if err := request.GetCreatedAt().CheckValid(); err != nil {
		return connect.Errorf(connect.CodeInvalidArgument, "process created at: %s", err)
	}

	if err := request.GetDeadline().CheckValid(); err != nil {
		return connect.Errorf(connect.CodeInvalidArgument, "process deadline: %s", err)
	}

	return nil
}

func (s *Server) ownProcess(ctx context.Context, sessionID int64, processID string) (sessionwire.Process, error) {
	id, _, err := s.caller(ctx, sessionID)
	if err != nil {
		return sessionwire.Process{}, err
	}

	process, err := s.processes.GetProcess(ctx, processID)
	if errors.Is(err, sessionwire.ErrProcessNotFound) {
		return sessionwire.Process{}, callError(sessionwire.ErrProcessNotFound)
	}

	if err != nil {
		return sessionwire.Process{}, callError(err)
	}

	if process.SessionID != id {
		return sessionwire.Process{}, callError(sessionwire.ErrProcessNotFound)
	}

	return process, nil
}

func processMessage(process sessionwire.Process) *agentv1.Process {
	message := &agentv1.Process{
		Id:            process.ID,
		SessionId:     process.SessionID,
		RootSessionId: process.RootSessionID,
		ToolCallId:    process.ToolCallID,
		OutputPath:    process.OutputPath,
		Deadline:      timestamppb.New(process.Deadline),
		CreatedAt:     timestamppb.New(process.CreatedAt),
		OutputSize:    process.OutputSize,
		HostIntent:    string(process.HostIntent),
		State:         string(process.State),
	}

	if process.AdvertisedAt != nil {
		message.AdvertisedAt = timestamppb.New(*process.AdvertisedAt)
	}

	if process.FinishedAt != nil {
		message.FinishedAt = timestamppb.New(*process.FinishedAt)
	}

	if process.ExitCode != nil {
		exitCode := int64(*process.ExitCode)
		message.ExitCode = &exitCode
	}

	return message
}
