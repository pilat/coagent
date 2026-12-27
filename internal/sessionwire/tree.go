package sessionwire

import (
	"path/filepath"

	"github.com/pilat/coagent/internal/sandboxpolicy"
)

// TreeSandboxRequired keeps launch and tool-assembly refusals consistent.
const TreeSandboxRequired = "tree sandbox is required"

// Tree carries only the facts an agent needs for its own environment.
type Tree struct {
	ProjectID int64          `json:"project_id"`
	WorkDir   string         `json:"work_dir"`
	RepoRoot  string         `json:"repo_root"` // Main repository of a worktree tree, empty otherwise.
	Sandbox   *Sandbox       `json:"sandbox"`
	WebSearch bool           `json:"web_search"`
	Browser   Browser        `json:"browser"`
	Models    []CatalogModel `json:"models"`
}

// Sandbox distinguishes an explicit opt-out from an absent confinement decision.
type Sandbox struct {
	Enabled      bool                 `json:"enabled"`
	Rules        []sandboxpolicy.Rule `json:"rules"`
	ProjectRules []sandboxpolicy.Rule `json:"project_rules"`
	Masked       []string             `json:"masked"`
}

// Browser carries the configured type without exposing its server's launch settings.
type Browser struct {
	MCPServer string   `json:"mcp_server"`
	Model     string   `json:"model"`
	Effort    string   `json:"effort"`
	Tools     []string `json:"tools"`
}

// CatalogModel preserves display labels, including provider identifiers, without
// exposing provider settings, credentials or prices.
type CatalogModel struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	DisplayName     string   `json:"display_name"`
	Tags            []string `json:"tags"`
	ContextWindow   int      `json:"context_window"`
	InputModalities []string `json:"input_modalities"`
	EffortLevels    []string `json:"effort_levels"`
	AcceptedEfforts []string `json:"accepted_efforts"`
	NativeSearch    bool     `json:"native_search"`
}

// PolicyRequest keeps the inner and outer boxes on the same authority mapping.
func (t Tree) PolicyRequest(processOutputRoot string) sandboxpolicy.Request {
	gitDir := ""
	if t.RepoRoot != "" {
		gitDir = filepath.Join(t.RepoRoot, ".git")
	}

	return sandboxpolicy.Request{
		ProjectRoot:       t.WorkDir,
		ProjectID:         t.ProjectID,
		WorkDir:           t.WorkDir,
		GlobalRules:       t.Sandbox.Rules,
		ProjectRules:      t.Sandbox.ProjectRules,
		WorktreeGitDir:    gitDir,
		ProcessOutputRoot: processOutputRoot,
		Masked:            t.Sandbox.Masked,
	}
}
