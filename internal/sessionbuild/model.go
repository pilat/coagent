package sessionbuild

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ModelFacts applies the agent's prompt and search policy to a server choice.
func ModelFacts(models []sessionwire.CatalogModel, agentType, model, effort string) session.ModelFacts {
	facts := modelFacts(models, model, effort)
	if registry.IntegratedSearchDisabled(agentType) {
		facts.NativeSearch = false
	}

	return facts
}

func modelFacts(models []sessionwire.CatalogModel, model, effort string) session.ModelFacts {
	facts := session.ModelFacts{
		ID:            model,
		Effort:        effort,
		PromptSection: modelSection(models, model, effort),
	}
	for _, entry := range models {
		if entry.ID == model {
			facts.NativeSearch = entry.NativeSearch
			facts.ContextWindow = entry.ContextWindow
			facts.InputModalities = slices.Clone(entry.InputModalities)

			break
		}
	}

	return facts
}

func modelSection(models []sessionwire.CatalogModel, id, level string) string {
	for _, entry := range models {
		if entry.ID != id {
			continue
		}

		if len(entry.EffortLevels) == 0 {
			level = ""
		} else {
			level = config.ClampEffort(level, entry.AcceptedEfforts)
		}

		return sessionprompt.BuildModelsSection(cmp.Or(entry.DisplayName, entry.Name, entry.ID), id, level)
	}

	return sessionprompt.BuildModelsSection("", id, "")
}

func prepareInput(ctx context.Context, in *BuildInput) (*registry.Set, registry.AgentTypeConfig, error) {
	if in.ModelID == "" {
		return nil, registry.AgentTypeConfig{}, errors.New("model choice is required")
	}

	if in.Loader == nil {
		in.Loader = loader.New()
	}

	set := registry.NewSet(loadProjectSubagents(ctx, *in, in.Tree.WorkDir), in.Tree.Browser)

	agentType := registry.AgentType(in.Record.AgentType)
	if agentType == "" {
		agentType = registry.AgentTypeBuild
	}

	agent, ok := set.Get(agentType)
	if !ok {
		return nil, registry.AgentTypeConfig{}, fmt.Errorf("unknown agent type: %s", agentType)
	}

	return set, agent, nil
}
