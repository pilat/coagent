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
)

// Model is the provider capability retained by the server for one choice.
type Model interface {
	Chat(
		context.Context,
		string,
		[]llmwire.Message,
		[]llmwire.ToolSchema,
		...llmwire.ChatOption,
	) (*llmwire.Response, error)
	Close() error
}

// ModelChoice binds a model and effort to the client prepared for them.
type ModelChoice struct {
	Model  string
	Effort string
	Client Model
}

// OpenModel starts the model rights of one run, replacing any previous run.
func (s *Server) OpenModel(sessionID int64, choice ModelChoice) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	closeModels(s.models[sessionID])
	s.models[sessionID] = []ModelChoice{choice}
}

// SwitchModel grants a choice only while that session's run is still open.
func (s *Server) SwitchModel(sessionID int64, choice ModelChoice) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	choices, ok := s.models[sessionID]
	if !ok {
		closeModels([]ModelChoice{choice})

		return
	}

	s.models[sessionID] = append(choices, choice)
}

// CloseModel ends the rights of a run; repeated closes have no effect.
func (s *Server) CloseModel(sessionID int64) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	closeModels(s.models[sessionID])
	delete(s.models, sessionID)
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

	data, err := encode(client.Chat(ctx, input.System, input.Messages, input.Tools, func(options *llmwire.ChatOptions) {
		*options = input.Options
	}))
	if err != nil {
		return nil, err
	}

	return &agentv1.ChatResponse{Response: data}, nil
}

func (s *Server) chooseModel(sessionID int64, model, effort string) (Model, error) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	choices := s.models[sessionID]

	for i, choice := range slices.Backward(choices) {
		if choice.Model == model && choice.Effort == effort {
			closeModels(choices[:i])
			clear(choices[:i])
			s.models[sessionID] = choices[i:]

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
