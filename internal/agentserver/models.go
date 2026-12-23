package agentserver

import (
	"context"
	"encoding/json"
	"slices"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Model is the provider capability retained by the server for one choice.
type Model interface {
	Chat(
		ctx context.Context,
		system string,
		messages []llmwire.Message,
		tools []llmwire.ToolSchema,
		options ...llmwire.ChatOption,
	) (*llmwire.Response, error)
	Close() error
}

// ModelChoice binds a model and effort to the client prepared for them.
type ModelChoice struct {
	Model  string
	Effort string
	Client Model
}

// OpenRun starts a run's model choices and command authority, replacing any previous run.
func (s *Server) OpenRun(sessionID int64, choice ModelChoice) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	if previous := s.runs[sessionID]; previous != nil {
		closeModels(previous.choices)
	}

	s.runs[sessionID] = &Run{
		choices: []ModelChoice{choice},
		end:     make(chan sessionwire.RunEnd, 1),
	}
}

// DiscardRun revokes a prepared run when its tree cannot be activated.
func (s *Server) DiscardRun(sessionID int64) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	s.closeRun(sessionID)
}

// SwitchModel grants a choice only while that session's run is still open.
func (s *Server) SwitchModel(sessionID int64, choice ModelChoice) <-chan error {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	r, ok := s.runs[sessionID]
	if !ok {
		closeModels([]ModelChoice{choice})

		return nil
	}

	r.choices = append(r.choices, choice)

	return r.control.requestWithin(modelTimeout, errAnswerOverdue, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_SetModel{SetModel: &agentv1.SetModel{
			SessionId: sessionID,
			Model:     choice.Model,
			Effort:    choice.Effort,
		}},
	})
}

func (s *Server) Chat(ctx context.Context, request *agentv1.ChatRequest) (*agentv1.ChatResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var input llmwire.Request
	if err := json.Unmarshal(request.GetRequest(), &input); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	slots := input.ImageSlots()
	if len(slots) != len(request.GetImages()) {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"image count %d does not match %d slots",
			len(request.GetImages()),
			len(slots),
		)
	}

	for i, slot := range slots {
		slot.Data = request.GetImages()[i]
	}

	client, err := s.chooseModel(id, input.Model, input.Effort)
	if err != nil {
		return nil, err
	}

	response, err := client.Chat(ctx, input.System, input.Messages, input.Tools, func(options *llmwire.ChatOptions) {
		*options = input.Options
	})
	if err != nil {
		return nil, maskedCallError(err)
	}

	data, err := encode(response, nil)
	if err != nil {
		return nil, err
	}

	return &agentv1.ChatResponse{Response: data}, nil
}

func (s *Server) closeRun(sessionID int64) {
	r := s.runs[sessionID]
	if r == nil {
		return
	}

	if r.control == nil {
		closeModels(r.choices)
		r.choices = nil
	}

	delete(s.runs, sessionID)
}

func (s *Server) chooseModel(sessionID int64, model, effort string) (Model, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	r := s.runs[sessionID]
	var choices []ModelChoice

	if r != nil {
		choices = r.choices
	}

	for i, choice := range slices.Backward(choices) {
		if choice.Model == model && choice.Effort == effort {
			closeModels(choices[:i])
			clear(choices[:i])
			r.choices = choices[i:]

			return choice.Client, nil
		}
	}

	return nil, connect.Errorf(
		connect.CodePermissionDenied,
		"session %d may not call model %s with effort %s",
		sessionID,
		model,
		effort,
	)
}

func closeModels(choices []ModelChoice) {
	log := logger.Named("agentserver.models")

	for _, choice := range choices {
		if err := choice.Client.Close(); err != nil {
			log.Warn("model_close_failed", zap.Error(err))
		}
	}
}
