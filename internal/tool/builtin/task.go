package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const (
	inheritModel = "inherit"
)

// TaskParams are the parameters for the task tool.
type TaskParams struct {
	Prompt       string `json:"prompt,omitempty"`
	Skill        string `json:"skill,omitempty"`
	SkillArgs    string `json:"skill_args,omitempty"`
	Description  string `json:"description"`
	SubagentType string `json:"subagent_type"`
	Model        string `json:"model,omitempty"` // model for the subagent
	Effort       string `json:"effort,omitempty"`
	Background   bool   `json:"background,omitempty"` // true: spawn and return immediately
}

// taskTool spawns subagents to handle complex tasks.
type taskTool struct {
	spawner          Spawner
	parentID         int64
	agentTypes       *registry.Set
	skillCatalog     loader.SkillCatalog
	candidates       []sessionwire.CatalogModel
	browserAvailable bool
}

var (
	_ tool.Tool      = (*taskTool)(nil)
	_ tool.HookNamed = (*taskTool)(nil)
)

// NewTaskTool keeps untagged catalog entries unavailable to explicit subagent selection.
func NewTaskTool(
	spawner Spawner,
	parentID int64,
	agentTypes *registry.Set,
	skills loader.SkillCatalog,
	models []sessionwire.CatalogModel,
	browserAvailable bool,
) tool.Tool {
	candidates := slices.DeleteFunc(slices.Clone(models), func(model sessionwire.CatalogModel) bool {
		return len(model.Tags) == 0
	})

	return &taskTool{
		spawner:          spawner,
		parentID:         parentID,
		agentTypes:       agentTypes,
		skillCatalog:     skills,
		candidates:       candidates,
		browserAvailable: browserAvailable,
	}
}

func (t *taskTool) ID() string { return tool.IDTask }

func (t *taskTool) HookName() tool.HookName {
	return tool.HookName{
		Name:    "Agent",
		Aliases: []string{"Task", "spawn_agent", "subagent"},
	}
}

// Foreground scatter/gather depends on sibling task calls running together.
func (t *taskTool) ParallelSafe() bool { return true }

func (t *taskTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p TaskParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.Model == inheritModel {
		p.Model = ""
	}

	if err := t.validateParams(p); err != nil {
		return nil, err
	}

	if p.Background {
		if err := t.renderOpeningInput(ctx, &p); err != nil {
			return nil, err
		}

		return t.executeBackground(ctx, p)
	}

	return t.executeBlocking(ctx, p)
}

// executeBackground spawns a child via the daemon and returns its id immediately.
// Completion arrives later as a durable user turn.
func (t *taskTool) executeBackground(ctx context.Context, p TaskParams) (*tool.Result, error) {
	if t.spawner == nil {
		return nil, errors.New("background subagents are not available in this context")
	}

	callID := tool.CallIDFromContext(ctx)
	if callID == "" {
		return nil, errors.New("background task requires a tool call id")
	}

	res, err := t.spawner.Spawn(ctx, t.spawnRequest(p, false, callID))
	if err != nil {
		return nil, fmt.Errorf("spawn background subagent: %w", err)
	}

	output := fmt.Sprintf(
		"Launched background subagent #%d (%s). Continue useful independent work. "+
			"Its result will arrive automatically in a new turn; do not poll for it. "+
			"Do not poll with sleep or schedule. "+
			"When no useful independent work remains, briefly report what is still running and end the response. ",
		res.ChildID, p.SubagentType,
	)

	return &tool.Result{
		Title:  p.Description,
		Output: output + taskMetadata(res.ChildID),
		Metadata: map[string]any{
			"subagentType": p.SubagentType,
			"id":           res.ChildID,
			"background":   true,
		},
	}, nil
}

// Suspending the parent releases its run slot so the child can make progress.
func (t *taskTool) executeBlocking(ctx context.Context, p TaskParams) (*tool.Result, error) {
	if t.spawner == nil {
		return nil, errors.New("subagents are not available in this context")
	}

	callID := tool.CallIDFromContext(ctx)
	if callID == "" {
		return nil, errors.New("blocking task requires a tool call id")
	}

	// A persisted link owns this exact call, so resumption must not fork again.
	if callID != "" {
		pending, err := t.spawner.LinkPending(ctx, t.parentID, callID)
		if err != nil {
			return nil, fmt.Errorf("check pending subagent: %w", err)
		}

		if pending {
			return nil, tool.ErrSuspend
		}
	}

	if err := t.renderOpeningInput(ctx, &p); err != nil {
		return nil, err
	}

	if _, err := t.spawner.Spawn(ctx, t.spawnRequest(p, true, callID)); err != nil {
		return nil, fmt.Errorf("spawn subagent: %w", err)
	}

	// Suspend: the parent's loop exits (releasing its slot); the child's
	// completion is injected as this task tool_use's result on resume.
	return nil, tool.ErrSuspend
}

func (t *taskTool) validateParams(p TaskParams) error {
	prompt := strings.TrimSpace(p.Prompt)

	skill := strings.TrimSpace(p.Skill)
	if strings.TrimSpace(p.SkillArgs) != "" && skill == "" {
		return errors.New("skill_args requires skill")
	}

	if (prompt == "") == (skill == "") {
		return errors.New("exactly one of prompt or skill is required")
	}

	if p.SubagentType == "" {
		return errors.New("subagent_type is required")
	}

	if p.Model != "" && !t.pinnedModel(p.SubagentType) && !slices.ContainsFunc(
		t.candidates, func(model sessionwire.CatalogModel) bool { return model.ID == p.Model },
	) {
		return errors.New(sessionwire.SubagentModelRefusalText(p.Model))
	}

	types := t.availableTypes()
	for _, info := range types {
		if string(info.Name) == p.SubagentType {
			return nil
		}
	}

	typeNames := make([]string, 0, len(types))
	for _, info := range types {
		typeNames = append(typeNames, string(info.Name))
	}

	return fmt.Errorf("invalid subagent_type: %s (available: %s)", p.SubagentType, strings.Join(typeNames, ", "))
}

func (t *taskTool) renderOpeningInput(ctx context.Context, p *TaskParams) error {
	if strings.TrimSpace(p.Skill) == "" {
		return nil
	}

	skill, err := loader.ResolveModelInvocableSkill(t.skillCatalog, p.Skill)
	if err != nil {
		return fmt.Errorf("resolve task skill: %w", err)
	}

	p.Prompt, err = loader.RenderSkill(ctx, skill, p.SkillArgs)
	if err != nil {
		return fmt.Errorf("render task skill: %w", err)
	}

	return nil
}

// The server settles model precedence from the call and the agent type definition.
func (t *taskTool) spawnRequest(p TaskParams, blocking bool, callID string) sessionwire.SubagentSpawn {
	req := sessionwire.SubagentSpawn{
		ParentID:       t.parentID,
		AgentType:      p.SubagentType,
		Prompt:         p.Prompt,
		Model:          p.Model,
		Blocking:       blocking,
		TaskCallID:     callID,
		ReasoningLevel: p.Effort,
	}

	cfg, ok := t.agentTypes.Get(registry.AgentType(p.SubagentType))
	if !ok {
		return req
	}

	req.AgentModel = cfg.Model

	return req
}

func (t *taskTool) pinnedModel(subagentType string) bool {
	cfg, ok := t.agentTypes.Get(registry.AgentType(subagentType))

	return ok && cfg.PinnedModel
}

func taskMetadata(id int64) string {
	return fmt.Sprintf("\n\n<task_metadata>\nsubagent_id: %d\n</task_metadata>", id)
}

func (t *taskTool) availableTypes() []registry.AgentTypeConfig {
	configs := t.agentTypes.ListSubagents()
	if !t.browserAvailable {
		configs = slices.DeleteFunc(
			configs,
			func(cfg registry.AgentTypeConfig) bool { return cfg.Name == registry.AgentTypeBrowser },
		)
	}

	return configs
}
