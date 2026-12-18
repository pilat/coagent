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
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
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
	defer unlock()

	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load session for model switch: %w", err)
	}

	if err := s.checkBudgetModel(ctx, sessionRootID(record), model); errors.Is(err, errUnpricedModel) {
		return errors.New("cannot switch an armed budget tree to a model without catalog pricing")
	} else if err != nil {
		return fmt.Errorf("load budget for model switch: %w", err)
	}

	workDir, err := s.store.GetProjectWorkDir(ctx, record.ProjectID)
	if err != nil {
		return fmt.Errorf("resolve model-switch project: %w", err)
	}

	facts, choice, err := s.constructModel(ctx, record, workDir, model, reasoningLevel)
	if err != nil {
		return err
	}

	if err := s.store.UpdateSessionModel(ctx, sessionID, choice.Model, choice.Effort); err != nil {
		_ = choice.Client.Close()

		return fmt.Errorf("update session model: %w", err)
	}

	s.switchModel(sessionID, facts, choice)

	return nil
}

func newModels(cfg *config.Config) models {
	result := models{defaultModel: cfg.DefaultModel()}
	if cfg.UnifiedConfig != nil {
		result.entries = cfg.UnifiedConfig.Models
	}

	for _, entry := range result.entries {
		if len(entry.Tags) != 0 {
			result.candidates = append(result.candidates, entry)
		}
	}

	return result
}

func (s *Service) constructModel(
	ctx context.Context,
	record *sessionwire.SessionRecord,
	workDir, model, reasoningLevel string,
) (session.ModelFacts, agentserver.ModelChoice, error) {
	in := s.build
	in.Record, in.WorkDir, in.Loader = record, workDir, nil

	if in.Config == nil || in.Config.UnifiedConfig == nil {
		return session.ModelFacts{}, agentserver.ModelChoice{}, fmt.Errorf(
			"construct model %s: no models configured",
			model,
		)
	}

	level, err := config.ResolveReasoningLevel(in.Config.UnifiedConfig.Models, model, reasoningLevel)
	if err != nil {
		return session.ModelFacts{}, agentserver.ModelChoice{}, fmt.Errorf("construct model %s: %w", model, err)
	}

	in.ModelID, in.Effort = model, config.StoredEffort(level)

	facts, err := sessionbuild.ResolveModelFacts(ctx, in)
	if err != nil {
		return session.ModelFacts{}, agentserver.ModelChoice{}, fmt.Errorf("construct model %s: %w", model, err)
	}

	client, err := llm.NewClientWithModel(in.Config, model)
	if err != nil {
		return session.ModelFacts{}, agentserver.ModelChoice{}, fmt.Errorf(
			"construct model %s: build client: %w",
			model,
			err,
		)
	}

	return facts, newModelChoice(record, in.ModelID, in.Effort, client), nil
}

func (s *Service) switchModel(sessionID int64, facts session.ModelFacts, choice agentserver.ModelChoice) {
	rs, ok := s.runners.load(sessionID)
	if ok {
		if sess := rs.Service(); sess != nil {
			s.agents.server.SwitchModel(sessionID, choice)
			sess.SwitchModel(facts)

			return
		}
	}

	_ = choice.Client.Close()
}

func (s *Service) openModel(ctx context.Context, record *sessionwire.SessionRecord) (agentserver.ModelChoice, error) {
	model := config.RunningModel(s.build.Config, record.Model)

	client, err := llm.NewClientWithModel(s.build.Config, model)
	if err != nil {
		return agentserver.ModelChoice{}, fmt.Errorf("create LLM client: %w", err)
	}

	if record.Model != "" && model != record.Model {
		logger.Ctx(ctx).Named("session.model").Warn("recorded_model_not_configured",
			zap.Int64("session_id", record.ID),
			zap.String("recorded", record.Model), zap.String("running", model))
	}

	choice := newModelChoice(record, model, config.StoredEffort(record.ReasoningLevel), client)
	s.agents.server.OpenModel(record.ID, choice)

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
	if req.AgentType == string(registry.AgentTypeBrowser) && s.browser.Model != "" {
		return s.browser.Model, s.browser.Effort, nil
	}

	if req.Model != "" {
		if !s.models.candidate(req.Model) {
			return "", "", fmt.Errorf("model %q is not an advertised tagged subagent candidate", req.Model)
		}

		return req.Model, req.ReasoningLevel, nil
	}

	if req.AgentModel != "" && s.models.configured(req.AgentModel) == nil {
		return req.AgentModel, req.ReasoningLevel, nil
	}

	return config.RunningModel(s.build.Config, parent.Model), req.ReasoningLevel, nil
}
