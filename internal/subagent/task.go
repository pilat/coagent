package subagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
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
	loader           *loader.Service
	models           []ModelInfo
	modelCatalog     []ModelInfo
	skillCatalog     loader.SkillCatalog
	browser          registry.BrowserSettings
	browserAvailable bool
}

var (
	_ tool.Tool              = (*taskTool)(nil)
	_ tool.HookNamed         = (*taskTool)(nil)
	_ tool.FrameAvailability = (*taskTool)(nil)
)

func (t *taskTool) SetFramesAvailable(available bool) { t.browserAvailable = available }

// NewTaskTool observes the loader after session assembly has loaded project artifacts.
func NewTaskTool(
	sp Spawner, parentID int64, ldr *loader.Service, models []ModelInfo, browser registry.BrowserSettings,
) tool.Tool {
	t := &taskTool{
		spawner:      sp,
		parentID:     parentID,
		loader:       ldr,
		models:       models,
		modelCatalog: Candidates(models),
		browser:      browser,
	}
	if ldr != nil {
		t.skillCatalog = ldr
	}

	return t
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

func (t *taskTool) Description() string {
	types := t.agentTypes()
	models := t.modelCatalog

	var typeList strings.Builder
	for _, info := range types {
		fmt.Fprintf(&typeList, "- %s: %s\n", info.Name, info.Description)
	}

	var b strings.Builder
	b.WriteString("\nAvailable models for subagents:\n- inherit (default): use the current session model\n")

	for _, m := range models {
		fmt.Fprintf(&b, "- %s: %s (tags: %s)\n", m.ID, m.Name, strings.Join(m.Tags, ", "))
	}

	modelList := b.String()
	browserGuidance := ""
	contextOmission := "built-in explore skips them"
	followupTypes := "general or custom"

	if t.browserAvailable {
		browserGuidance = "\nFor browser, provide a self-contained assignment with the goal, constraints, starting URL or site if known, and what to return. Start a browser subagent only when the user's request needs it, never on your own initiative. Run at most one browser subagent at a time because the browser profile cannot serve concurrent clients. For related browser follow-ups, launch a new browser task and include the previous result's findings (names, addresses, URLs, verdicts) along with the goal and constraints. Use send_to_subagent with the same browser child only to continue an unfinished multi-step flow that needs its action history.\n"
		if t.browser.Model != "" {
			browserGuidance += "Browser runs on a fixed model; model and effort parameters for it are ignored.\n"
		}

		contextOmission = "built-in explore and browser skip them"
		followupTypes = "general or custom"
	}

	return fmt.Sprintf(`Launch a subagent to work autonomously with its own context and tools.

Available subagent types:
%s
When to use task:
- Bounded research whose raw searches and file reads would add noise to the parent context
- A coherent implementation slice with clear ownership that can proceed independently
- Multiple independent work items that can run in parallel

When NOT to use task:
- Small or tightly coupled work already understood from the current context
- Work that blocks the parent's immediate next decision and is faster to do directly
- A task another subagent is already covering

Launch independent tasks together in one response when useful. Keep dependent work sequential.
Set effort only when the user explicitly names a reasoning level; otherwise omit it to inherit.

Provide exactly one opening input:
- prompt: a free-form assignment written for the subagent
- skill: the canonical name of a model-invocable skill from Available Skills; optional skill_args replace its $ARGUMENTS placeholder
Never send prompt and skill together, and never send skill_args without skill. The parent resolves and renders the skill before spawn; the child does not invoke it by name.

Choose the execution mode deliberately:
- Foreground (background omitted or false): use when you need the answer before continuing. The task call waits and returns the subagent's answer as its result. Multiple independent foreground task calls issued together wait for all of their results.
- Background (background=true): use only when you can continue useful independent work without the answer. The call returns an id immediately; you receive the result automatically in a later turn.

Never use sleep, schedule, or repeated get_subagent_result calls to wait for subagents. get_subagent_result is a diagnostic snapshot only.


The subagent does not receive the parent conversation. general and project-defined subagents load the same context files (global, project, and local) and curated memories as you; %s, so restate any constraints that matter for the task in the prompt. State the question or outcome, known facts, paths, constraints, whether to MODIFY code or RESEARCH only, and what to return. For implementation, include relevant verification requirements.

For explore, request one self-contained answer with file:line evidence and material gaps. State the question's boundaries; simple lookups need less detail than a cross-package trace. Use its supported findings directly; do not duplicate the subagent's work. Resolve small gaps locally, or start a new bounded exploration for a substantial unanswered question. Do not routinely resume explore or ask it to confirm its answer.

Example research prompt: "Trace refresh-token deletion and session persistence in internal/auth/service.go and store.go. Determine their order and what happens if persistence fails. Return the answer, file:line evidence, and any gaps. Do not edit code."

For related follow-up work on a %s subagent's assignment, use send_to_subagent with the numeric subagent_id shown in the task result to retain its context. Use stop_subagent to end a background subagent that is no longer needed or runs away. Review changed code and relevant verification before integrating its work.%s%s`, typeList.String(), contextOmission, followupTypes, modelList, browserGuidance)
}

func (t *taskTool) Parameters() json.RawMessage {
	typeNames := make([]string, len(t.agentTypes()))
	for i, info := range t.agentTypes() {
		typeNames[i] = fmt.Sprintf("%q", info.Name)
	}

	enumStr := "[" + strings.Join(typeNames, ", ") + "]"

	return json.RawMessage(fmt.Sprintf(`{
		"type": "object",
		"properties": {
			"prompt": {
				"type": "string",
				"description": "The detailed task description for the subagent. Use exactly one of prompt or skill."
			},
			"skill": {"type": "string", "description": "A model-invocable skill to seed the subagent. Use exactly one of prompt or skill."},
			"skill_args": {"type": "string", "description": "Optional arguments for skill; only valid when skill is set"},
			"description": {
				"type": "string",
				"description": "A short (3-5 word) description of the task"
			},
			"subagent_type": {
				"type": "string",
				"enum": %s,
				"description": "The type of subagent to spawn"
			},
			"model": {
				"type": "string",
				"description": "Optional tagged model ID from the available candidates. If omitted, inherits current session model."
			},
			"effort": {
				"type": "string",
				"description": "Optional reasoning effort for the subagent. Set only when the user explicitly names a level; omit to inherit. If the model rejects it, the error lists accepted levels."
			},
			"background": {
				"type": "boolean",
				"description": "When false or omitted, wait for the answer before continuing. Set true only when you can continue useful independent work without the answer: the call returns a numeric subagent_id immediately, and the parent receives the result automatically in a later turn. Never use sleep or get_subagent_result polling to wait for it."
			}
		},
		"required": ["description", "subagent_type"]
	}`, enumStr))
}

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

	if p.Model != "" && !t.pinnedModel(p.SubagentType) && !IsCandidate(t.models, p.Model) {
		return fmt.Errorf("model %q is not an advertised tagged subagent candidate", p.Model)
	}

	for _, info := range t.agentTypes() {
		if info.Name == p.SubagentType {
			return nil
		}
	}

	typeNames := make([]string, 0, len(t.agentTypes()))
	for _, info := range t.agentTypes() {
		typeNames = append(typeNames, info.Name)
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

// A pinned type keeps its configured model and effort despite per-call overrides.
func (t *taskTool) spawnRequest(p TaskParams, blocking bool, callID string) SpawnRequest {
	req := SpawnRequest{
		ParentID:       t.parentID,
		AgentType:      p.SubagentType,
		Prompt:         p.Prompt,
		Model:          p.Model,
		Blocking:       blocking,
		TaskCallID:     callID,
		ReasoningLevel: p.Effort,
	}

	cfg, ok := t.agentSet().Get(registry.AgentType(p.SubagentType))
	if !ok {
		return req
	}

	req.AgentModel, req.ReasoningLevel = cfg.Model, cfg.ReasoningLevel
	if cfg.PinnedModel {
		req.Model = ""
	} else if p.Effort != "" {
		req.ReasoningLevel = p.Effort
	}

	return req
}

func (t *taskTool) pinnedModel(subagentType string) bool {
	cfg, ok := t.agentSet().Get(registry.AgentType(subagentType))

	return ok && cfg.PinnedModel
}

func taskMetadata(id int64) string {
	return fmt.Sprintf("\n\n<task_metadata>\nsubagent_id: %d\n</task_metadata>", id)
}

func (t *taskTool) agentTypes() []agentInfo {
	configs := t.agentSet().ListSubagents()
	if !t.browserAvailable {
		configs = slices.DeleteFunc(
			configs,
			func(cfg registry.AgentTypeConfig) bool { return cfg.Name == registry.AgentTypeBrowser },
		)
	}

	types := make([]agentInfo, 0, len(configs))
	for _, cfg := range configs {
		types = append(types, agentInfo{Name: string(cfg.Name), Description: cfg.Description})
	}

	return types
}

func (t *taskTool) agentSet() *registry.Set {
	var configs []registry.AgentTypeConfig

	if t.loader != nil {
		for _, agent := range t.loader.ListSubagents() {
			if registry.Reserved(agent.Name) {
				continue
			}

			model := agent.Model
			if model != "" && len(t.models) != 0 {
				found := false
				for _, candidate := range t.models {
					found = found || candidate.ID == model
				}

				if !found {
					model = ""
				}
			}

			configs = append(configs, registry.AgentTypeConfig{
				Name: registry.AgentType(agent.Name), Description: agent.Description,
				Mode: registry.ModeSubagent, Model: model,
			})
		}
	}

	return registry.NewSet(configs, t.browser)
}
