package sessionbuild

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionprompt"
)

// ResolveModelFacts applies the agent's prompt and search policy to a server choice.
func ResolveModelFacts(ctx context.Context, in BuildInput, model, effort string) (session.ModelFacts, error) {
	if in.Config == nil || in.Config.UnifiedConfig == nil {
		return session.ModelFacts{}, errors.New("no models configured")
	}

	if in.Record == nil {
		return session.ModelFacts{}, errors.New("session record is required")
	}

	if _, _, err := prepareInput(ctx, &in); err != nil {
		return session.ModelFacts{}, err
	}

	return modelFacts(in.Config, model, effort), nil
}

// BrowserSettings is the registry's view of the config's browser section.
func BrowserSettings(uc *config.UnifiedConfig) registry.BrowserSettings {
	if uc == nil || uc.Browser == nil {
		return registry.BrowserSettings{}
	}

	return registry.BrowserSettings{
		Model:  uc.Browser.Model,
		Effort: uc.Browser.Effort,
		Tools:  slices.Clone(uc.Browser.Tools),
	}
}

func modelFacts(cfg *config.Config, model, effort string) session.ModelFacts {
	facts := session.ModelFacts{ID: model, Effort: effort, PromptSection: modelSection(cfg, model, effort)}
	if cfg.UnifiedConfig == nil {
		return facts
	}

	facts.NativeSearch = cfg.UnifiedConfig.SearchNativeActive(model)

	for _, entry := range cfg.UnifiedConfig.Models {
		if entry.ID == model {
			facts.ContextWindow = entry.ContextWindow
			facts.InputModalities = slices.Clone(entry.InputModalities)

			break
		}
	}

	return facts
}

func modelSection(cfg *config.Config, id, level string) string {
	if cfg.UnifiedConfig != nil {
		for _, entry := range cfg.UnifiedConfig.Models {
			if entry.ID != id {
				continue
			}

			if len(entry.EffortLevels) == 0 {
				level = ""
			} else if entry.Reasoning != nil {
				level = config.ClampEffort(level, entry.Reasoning.Efforts)
			}

			return sessionprompt.BuildModelsSection(entry.Label(), id, level)
		}
	}

	return sessionprompt.BuildModelsSection("", id, "")
}

func prepareInput(ctx context.Context, in *BuildInput) (*registry.Set, registry.AgentTypeConfig, error) {
	cfg := *in.Config
	cfg.WorkDir, cfg.RepoRoot = in.WorkDir, in.RepoRoot

	cfg.Model = config.RunningModel(&cfg, in.Record.Model)
	if in.Record.Model != "" && cfg.Model != in.Record.Model {
		logger.Ctx(ctx).Named("session.model").Warn("recorded_model_not_configured",
			zap.Int64("session_id", in.Record.ID),
			zap.String("recorded", in.Record.Model), zap.String("running", cfg.Model))
	}

	in.Config = &cfg
	if in.Loader == nil {
		in.Loader = loader.New(in.MarketplaceCache)
	}

	set := registry.NewSet(loadProjectSubagents(ctx, *in, in.WorkDir), BrowserSettings(cfg.UnifiedConfig))

	agentType := registry.AgentType(in.Record.AgentType)
	if agentType == "" {
		agentType = registry.AgentTypeBuild
	}

	agent, ok := set.Get(agentType)
	if !ok {
		return nil, registry.AgentTypeConfig{}, fmt.Errorf("unknown agent type: %s", agentType)
	}

	if agent.DisableIntegratedSearch && cfg.UnifiedConfig != nil {
		unified := *cfg.UnifiedConfig
		disabled := false
		unified.Tools.Search.Enabled = &disabled
		cfg.UnifiedConfig = &unified
	}

	return set, agent, nil
}
