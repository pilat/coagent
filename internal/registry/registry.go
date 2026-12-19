package registry

import (
	"cmp"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	AgentTypeBuild      AgentType = "build"
	AgentTypeGeneral    AgentType = "general"
	AgentTypeExplore    AgentType = "explore"
	AgentTypeBrowser    AgentType = sessionwire.AgentTypeBrowser
	AgentTypeCompaction AgentType = "compaction"
)

const (
	browserDescriptionLead = "Drive the configured browser surface with its tools only. "
	browserDescriptionTail = "Receives no project context; supply a self-contained goal, constraints, starting URL or site, and the facts to return."
)

// Agent modes.
const (
	ModePrimary  = "primary"
	ModeSubagent = "subagent"
	ModeHidden   = "hidden"
)

var builtinAgentTypes = map[AgentType]AgentTypeConfig{
	AgentTypeBuild: {
		Name:        AgentTypeBuild,
		Description: "Primary build agent with full tool access",
		Mode:        ModePrimary,
		Tools:       []string{"*"},
		Prompt:      BuildAgentPrompt,
	},
	AgentTypeGeneral: {
		Name:        AgentTypeGeneral,
		Description: "General subagent for bounded implementation, testing, or research requiring commands or web access. Can modify files. Give a self-contained assignment and verification requirements; use the same session for related follow-up work.",
		Mode:        ModeSubagent,
		Tools:       []string{"*", "-todoread", "-todowrite"},
		Prompt:      GeneralAgentPrompt,
	},
	AgentTypeExplore: {
		Name:               AgentTypeExplore,
		Description:        "Read-only codebase research: trace behavior, locate usages, and answer bounded questions. Returns a concise answer with file:line evidence and material gaps. Has file search, read, and directory listing; no shell or web tools. Include relevant project constraints in the assignment.",
		Mode:               ModeSubagent,
		Tools:              []string{"read", "grep", "glob", "ls"},
		Prompt:             ExploreAgentPrompt,
		OmitProjectContext: true,
	},
	AgentTypeBrowser: {
		Name:                    AgentTypeBrowser,
		Description:             browserDescriptionLead + browserDescriptionTail,
		Mode:                    ModeSubagent,
		Tools:                   []string{"*"},
		Prompt:                  BrowserAgentPrompt,
		OmitProjectContext:      true,
		DisableIntegratedSearch: true,
		FrameSession:            true,
	},
	AgentTypeCompaction: {
		Name:        AgentTypeCompaction,
		Description: "Context compression agent",
		Mode:        ModeHidden,
		Tools:       []string{},
		Prompt:      sessionprompt.CompactionSummaryPrompt,
	},
}

// browserGrantable is every built-in browser.tools can grant; the order is the
// grant's display and filter order. Everything else is ignored.
var browserGrantable = []string{
	"read", "write", "edit", "apply_patch", "ls", "glob", "grep", "bash", "tail", "cancel_process", "webfetch", "sleep",
}

// AgentType defines different agent configurations.
type (
	AgentType string

	// AgentTypeConfig contains the configuration for a specific agent type.
	AgentTypeConfig struct {
		Name        AgentType
		Description string
		Mode        string   // "primary", "subagent", "hidden"
		Tools       []string // allowed tool IDs, "*" for all, "-toolname" to exclude
		Prompt      string
		Model       string // optional model override for this agent type
		// OmitProjectContext keeps a built-in specialist's startup prompt lean.
		// Project-defined subagents default to the full session context.
		OmitProjectContext      bool
		DisableIntegratedSearch bool
		// FrameSession applies the tool stack's frame rule to sessions of this type.
		// Such a type sees the rule's tools plus GrantedTools; every other type never sees the rule's.
		FrameSession bool
		// ReasoningLevel is the explicit effort for a spawn of this type.
		ReasoningLevel string
		// PinnedModel makes Model beat the model a task call asks for.
		PinnedModel bool
		// GrantedTools are the non-frame tools a frame session also sees.
		GrantedTools []string
	}

	// BrowserSettings is the daemon-wide configuration of the built-in browser.
	BrowserSettings struct {
		Model  string
		Effort string
		Tools  []string
	}
)

// Set is an immutable per-session agent-type catalog: built-ins overlaid with the
// session's project-local subagents. Safe for concurrent reads.
type Set struct {
	types map[AgentType]AgentTypeConfig
}

// NewSet seeds the built-in agent types and overlays the session's project-local
// subagents on top, normalizing each (subagent-mode todo exclusion, default tool
// inheritance). A project subagent may shadow a built-in of the same name except a
// Reserved one; the built-in browser takes the daemon-wide browser settings.
func NewSet(projectSubagents []AgentTypeConfig, browser BrowserSettings) *Set {
	types := make(map[AgentType]AgentTypeConfig, len(builtinAgentTypes)+len(projectSubagents))

	for name, cfg := range builtinAgentTypes {
		types[name] = cloneConfig(cfg)
	}

	types[AgentTypeBrowser] = applyBrowserSettings(types[AgentTypeBrowser], browser)

	for _, cfg := range projectSubagents {
		if Reserved(string(cfg.Name)) {
			continue
		}

		cfg = cloneConfig(cfg)
		types[cfg.Name] = normalizeSubagent(cfg)
	}

	return &Set{types: types}
}

// Reserved reports which names project subagents may not take.
func Reserved(name string) bool {
	return name == string(AgentTypeBrowser)
}

// Get returns the configuration for an agent type.
func (s *Set) Get(t AgentType) (AgentTypeConfig, bool) {
	cfg, ok := s.types[t]

	return cloneConfig(cfg), ok
}

// Has reports whether the set contains the given agent type.
func (s *Set) Has(t AgentType) bool {
	_, ok := s.types[t]

	return ok
}

// ListSubagents returns all subagent-mode configs in deterministic (name) order.
func (s *Set) ListSubagents() []AgentTypeConfig {
	out := make([]AgentTypeConfig, 0)

	for _, cfg := range s.types {
		if cfg.Mode == ModeSubagent {
			out = append(out, cloneConfig(cfg))
		}
	}

	slices.SortFunc(out, func(a, b AgentTypeConfig) int { return cmp.Compare(a.Name, b.Name) })

	return out
}

// FilterTools filters a tool list by the agent type's restrictions: "*" includes
// all, "-name" excludes, a bare name includes only that tool.
func (s *Set) FilterTools(allTools []string, t AgentType, isFrame func(toolID string) bool) []string {
	config, ok := s.types[t]
	if !ok {
		return nil
	}

	if len(config.Tools) == 0 {
		return []string{}
	}

	var excludes []string
	includeAll := false
	var includes []string

	for _, tl := range config.Tools {
		if tl == "*" {
			includeAll = true
		} else if tl != "" && tl[0] == '-' {
			excludes = append(excludes, tl[1:])
		} else {
			includes = append(includes, tl)
		}
	}

	var result []string

	for _, tl := range allTools {
		if isFrame(tl) != config.FrameSession {
			if config.FrameSession && slices.Contains(config.GrantedTools, tl) {
				result = append(result, tl)
			}

			continue
		}

		if slices.ContainsFunc(excludes, func(pattern string) bool { return toolPatternMatches(pattern, tl) }) {
			continue
		}

		if includeAll ||
			slices.ContainsFunc(includes, func(pattern string) bool { return toolPatternMatches(pattern, tl) }) {
			result = append(result, tl)
		}
	}

	return result
}

func toolPatternMatches(pattern, id string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(id, prefix)
	}

	return pattern == id
}

func cloneConfig(config AgentTypeConfig) AgentTypeConfig {
	config.Tools = slices.Clone(config.Tools)
	config.GrantedTools = slices.Clone(config.GrantedTools)

	return config
}

func applyBrowserSettings(config AgentTypeConfig, s BrowserSettings) AgentTypeConfig {
	config.Model = s.Model
	config.PinnedModel = s.Model != ""
	config.ReasoningLevel = s.Effort

	granted := slices.DeleteFunc(slices.Clone(browserGrantable), func(id string) bool {
		return !slices.Contains(s.Tools, id)
	})
	if len(granted) > 0 {
		config.GrantedTools = granted
		config.Description = "Drive the configured browser surface. Also has built-in tools: " +
			strings.Join(granted, ", ") + ". " + browserDescriptionTail
	}

	return config
}

// normalizeSubagent applies subagent defaults: an omitted tool list means
// "inherit everything", and todoread/todowrite are left to the primary agent.
func normalizeSubagent(config AgentTypeConfig) AgentTypeConfig {
	// nil is "no tools: key", []string{} is an author asking for nothing.
	if config.Tools == nil {
		config.Tools = []string{"*"}
	}

	if config.Mode == ModeSubagent {
		config.Tools = excludeTodoTools(config.Tools)
	}

	return config
}

// excludeTodoTools appends todo-tool exclusions when not already present, so
// subagents never see todoread/todowrite regardless of how Tools was specified.
func excludeTodoTools(tools []string) []string {
	for _, excl := range []string{"-todoread", "-todowrite"} {
		if !slices.Contains(tools, excl) {
			tools = append(tools, excl)
		}
	}

	return tools
}
