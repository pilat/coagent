package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

type models struct {
	defaultModel string
	entries      []config.ModelEntry
	candidates   []config.ModelEntry
}

// SetModel keeps client construction and the persisted model choice consistent under the tree fence.
func (s *Service) SetModel(ctx context.Context, sessionID int64, model, reasoningLevel string) error {
	if err := s.models.configured(model); err != nil {
		return err
	}

	unlock, err := s.lockSessionTree(ctx, sessionID)
	if err != nil {
		return err
	}

	answer, err := s.setModelLocked(ctx, sessionID, model, reasoningLevel)

	unlock()

	if err != nil {
		return err
	}

	if answer == nil {
		return nil
	}

	if err := <-answer; err != nil {
		return fmt.Errorf("switch session model: %w", err)
	}

	return nil
}

func (s *Service) setModelLocked(
	ctx context.Context,
	sessionID int64,
	model, reasoningLevel string,
) (<-chan error, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session for model switch: %w", err)
	}

	if err := s.checkBudgetModel(ctx, sessionRootID(record), model); errors.Is(err, errUnpricedModel) {
		return nil, errors.New("cannot switch an armed budget tree to a model without catalog pricing")
	} else if err != nil {
		return nil, fmt.Errorf("load budget for model switch: %w", err)
	}

	choice, err := s.constructModel(record, model, reasoningLevel)
	if err != nil {
		return nil, err
	}

	if err := s.store.UpdateSessionModel(ctx, sessionID, choice.Model, choice.Effort); err != nil {
		_ = choice.Client.Close()

		return nil, fmt.Errorf("update session model: %w", err)
	}

	return s.agents.server.SwitchModel(sessionID, choice), nil
}

func newModels(cfg *config.Config) models {
	result := models{defaultModel: cfg.DefaultModel()}
	if cfg.UnifiedConfig != nil {
		result.entries = cfg.UnifiedConfig.Models
	}

	result.candidates = config.SubagentCandidates(cfg.UnifiedConfig)

	return result
}

func (s *Service) constructModel(
	record *sessionwire.SessionRecord,
	model, reasoningLevel string,
) (agentserver.ModelChoice, error) {
	if s.config == nil || s.config.UnifiedConfig == nil {
		return agentserver.ModelChoice{}, fmt.Errorf(
			"construct model %s: no models configured",
			model,
		)
	}

	level, err := config.ResolveReasoningLevel(s.config.UnifiedConfig.Models, model, reasoningLevel)
	if err != nil {
		return agentserver.ModelChoice{}, fmt.Errorf("construct model %s: %w", model, err)
	}

	client, err := llm.NewClientWithModel(s.config, model)
	if err != nil {
		return agentserver.ModelChoice{}, fmt.Errorf(
			"construct model %s: build client: %w",
			model,
			err,
		)
	}

	return newModelChoice(record, model, config.StoredEffort(level), client), nil
}

func (s *Service) openModel(ctx context.Context, record *sessionwire.SessionRecord) (agentserver.ModelChoice, error) {
	model := config.RunningModel(s.config, record.Model)

	client, err := llm.NewClientWithModel(s.config, model)
	if err != nil {
		return agentserver.ModelChoice{}, fmt.Errorf("create LLM client: %w", err)
	}

	if record.Model != "" && model != record.Model {
		logger.Ctx(ctx).Named("session.model").Warn("recorded_model_not_configured",
			zap.Int64("session_id", record.ID),
			zap.String("recorded", record.Model), zap.String("running", model))
	}

	choice := newModelChoice(record, model, config.StoredEffort(record.ReasoningLevel), client)
	s.agents.server.OpenRun(record.ID, choice)

	return choice, nil
}

func newModelChoice(
	record *sessionwire.SessionRecord,
	model, effort string,
	client llm.Client,
) agentserver.ModelChoice {
	client.SetReasoningLevel(effort)

	sessionID := strconv.FormatInt(record.ID, 10)
	if record.RootID != 0 && record.RootID != record.ID {
		sessionID = fmt.Sprintf("%d:%d", record.RootID, record.ID)
	}

	client.SetSessionID(sessionID)

	return agentserver.ModelChoice{Model: model, Effort: effort, Client: client}
}

func (m models) configured(id string) error {
	if len(m.entries) == 0 {
		return nil
	}

	for _, entry := range m.entries {
		if entry.ID == id {
			return nil
		}
	}

	return fmt.Errorf("unknown model: %s", id)
}

func (m models) priced(id string) bool {
	for _, model := range m.entries {
		if model.ID == id {
			return model.Pricing != nil
		}
	}

	return false
}

// Explicit effort must fit the model; inherited effort can fall back to its default.
// Errors name only the model; callers add any operation context.
func (m models) effort(model, requested, inherited string) (string, error) {
	if len(m.entries) == 0 {
		return cmp.Or(requested, inherited), nil
	}

	if requested != "" {
		for _, entry := range m.entries {
			if entry.ID == model && len(entry.EffortLevels) == 0 {
				return "", fmt.Errorf("model %s accepts no reasoning level; omit effort", model)
			}
		}

		level, err := config.ResolveReasoningLevel(m.entries, model, requested)
		if err != nil {
			return "", fmt.Errorf("%w", err)
		}

		return level, nil
	}

	if level, err := config.ResolveReasoningLevel(m.entries, model, inherited); err == nil {
		return level, nil
	}

	level, err := config.ResolveReasoningLevel(m.entries, model, "")
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	return level, nil
}

func (m models) candidate(id string) bool {
	for _, entry := range m.candidates {
		if entry.ID == id {
			return true
		}
	}

	return false
}

// childModel returns the model and the effort to ask of it. A configured browser pin beats the call;
// a type's model comes from a file, so one that is not configured falls back to the parent's.
func (s *Service) childModel(req sessionwire.SubagentSpawn, parent *sessionwire.SessionRecord) (string, string, error) {
	if req.AgentType == sessionwire.AgentTypeBrowser && s.config.UnifiedConfig != nil {
		if browser := s.config.UnifiedConfig.Browser; browser != nil && browser.Model != "" {
			return browser.Model, browser.Effort, nil
		}
	}

	if req.Model != "" {
		if !s.models.candidate(req.Model) {
			return "", "", errors.New(sessionwire.SubagentModelRefusalText(req.Model))
		}

		return req.Model, req.ReasoningLevel, nil
	}

	if req.AgentModel != "" && s.models.configured(req.AgentModel) == nil {
		return req.AgentModel, req.ReasoningLevel, nil
	}

	return config.RunningModel(s.config, parent.Model), req.ReasoningLevel, nil
}
