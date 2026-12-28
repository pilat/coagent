package sessionbuild

import (
	"context"
	"slices"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Resolve the agent type before loading instructions that lean specialists omit.
func loadProjectSubagents(ctx context.Context, p BuildInput, workDir string) []registry.AgentTypeConfig {
	log := logger.Ctx(ctx).Named("session.setup")

	if err := p.Loader.LoadSubagents(p.Sources.Subagents, workDir); err != nil {
		log.Warn("loading_subagents", zap.Error(err))
	}

	return subagentConfigs(ctx, p.Loader, p.Tree.Models)
}

func loadProjectInstructions(ctx context.Context, p BuildInput, workDir string) string {
	log := logger.Ctx(ctx).Named("session.setup")

	agentsMD, err := p.Loader.LoadAgentsMD(p.Sources.Context, workDir)
	if err != nil {
		log.Warn("loading_agents_md", zap.Error(err))
	}

	if err := p.Loader.LoadSkills(p.Sources.Skills, p.Record.ProjectID, workDir); err != nil {
		log.Warn("loading_skills", zap.Error(err))
	}

	return agentsMD
}

// Unknown model overrides fall back to inheritance rather than failing later at spawn.
func subagentConfigs(
	ctx context.Context,
	ldr *loader.Service,
	models []sessionwire.CatalogModel,
) []registry.AgentTypeConfig {
	subs := ldr.ListSubagents()
	configs := make([]registry.AgentTypeConfig, 0, len(subs))

	for _, sa := range subs {
		if registry.Reserved(sa.Name) {
			logger.Ctx(ctx).Named("session.setup").Warn("subagent_"+sa.Name+"_reserved", zap.String("path", sa.Path))
			continue
		}

		model := sa.Model
		if !modelConfigured(models, model) {
			logger.Ctx(ctx).Named("session.setup").Warn(
				"subagent_model_unknown",
				zap.String("subagent", sa.Name),
				zap.String("model", model),
				zap.String("path", sa.Path),
			)

			model = ""
		}

		configs = append(configs, registry.AgentTypeConfig{
			Name:        registry.AgentType(sa.Name),
			Description: sa.Description,
			Mode:        registry.ModeSubagent,
			Tools:       sa.Tools,
			Prompt:      sa.Prompt,
			Model:       model,
		})
	}

	return configs
}

func modelConfigured(models []sessionwire.CatalogModel, id string) bool {
	if id == "" || len(models) == 0 {
		return true
	}

	return slices.ContainsFunc(models, func(entry sessionwire.CatalogModel) bool {
		return entry.ID == id
	})
}
