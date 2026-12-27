package builtin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/registry"
)

func (t *taskTool) Description() string {
	types := t.availableTypes()
	models := t.candidates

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
		if t.pinnedModel(string(registry.AgentTypeBrowser)) {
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
	types := t.availableTypes()
	typeNames := make([]string, len(types))

	for i, info := range types {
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
