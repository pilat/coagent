package controllerapi

import (
	"time"

	"github.com/pilat/coagent/internal/sessionevent"
)

// These wire values mirror sessionstore; the daemon's vocabulary test pins them.
const (
	OutputMessage         = "message"
	OutputSessionOpened   = "session_opened"
	OutputSessionReplaced = "session_replaced"
	OutputSessionClosed   = "session_closed"
)

// Runtime session states (not persisted, derived from in-memory map).
const (
	StateRunning = sessionevent.StateRunning
	StateIdle    = sessionevent.StateIdle
	StateError   = sessionevent.StateError
)

const (
	SessionAttributeOrchestrator = "orchestrator"
	SessionAttributeSpawnedBy    = "spawned_by"
	SessionAttributeSpawnedByApp = "spawned_by_app"
	// SessionAttributeWorktreeOrigin attests that the daemon created the root's
	// worktree; it is not accepted from a manager or ordinary session attributes.
	SessionAttributeWorktreeOrigin = "coagent_worktree_origin"
	WorktreeOriginController       = "controller-created-v1"
)

// State aliases the notification-layer runtime state for controller clients.
// The alias keeps one vocabulary owner while preserving controllerapi's public
// surface.
type State = sessionevent.State

// SessionCreateData defines input for creating a session.
type SessionCreateData struct {
	WorkDir    string         `json:"work_dir"`
	Prompt     string         `json:"prompt"`
	Model      string         `json:"model,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
	// WorktreeName, when set, forks WorkDir's repository into a new git worktree
	// of that name (branched off the repository's default branch pulled fresh
	// from its remote) and runs the session there instead of in WorkDir.
	WorktreeName string `json:"worktree_name,omitempty"`
}

// SessionMessageData defines one durable normal message for a session.
type SessionMessageData struct {
	SessionID int64    `json:"session_id"`
	Message   string   `json:"message"`
	FilePaths []string `json:"file_paths,omitempty"`
	// A repeated key appends nothing to the same root; empty means unkeyed.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// SessionKillData defines input for killing a session.
type SessionKillData struct {
	SessionID int64 `json:"session_id"`
}

// SessionStopData defines input for stopping a session's active loop without
// killing the session — the conversation is preserved and the session can be
// resumed by sending a new message.
type SessionStopData struct {
	SessionID int64 `json:"session_id"`
}

// SessionClearData defines input for clearing a session.
type SessionClearData struct {
	SessionID int64 `json:"session_id"`
}

// SessionSetModelData defines input for changing a session model.
type SessionSetModelData struct {
	SessionID      int64  `json:"session_id"`
	Model          string `json:"model"`
	ReasoningLevel string `json:"reasoning_level,omitempty"` // defaults to "medium"
}

// ConfigSkillsData defines input for listing skills.
type ConfigSkillsData struct {
	SessionID int64 `json:"session_id,omitempty"`
}

// ProjectCreateData provisions a visible folder-project under the configured root.
// Temporary places it under the temporary root; an empty Name is then generated.
type ProjectCreateData struct {
	Name      string `json:"name"`
	Temporary bool   `json:"temporary,omitempty"`
}

// ProjectCreateResultData is the payload for a created-or-opened project.
type ProjectCreateResultData struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// ProjectListResultData holds eligible registered projects, ordered by most recent activity.
type ProjectListResultData struct {
	Projects []RecentProjectInfo `json:"projects"`
}

// RecentProjectInfo carries a listed project's directory, name, activity and path-derived flags.
// LastActivity is nil when the project has no sessions yet (sorts as newest).
type RecentProjectInfo struct {
	ID                int64      `json:"id"`
	Name              string     `json:"name"`
	Path              string     `json:"path"`
	LastActivity      *time.Time `json:"last_activity,omitempty"`
	Temporary         bool       `json:"temporary,omitempty"`
	UnderProjectsRoot bool       `json:"under_projects_root,omitempty"`
}

type SessionInfo struct {
	ID             int64          `json:"id"`
	Name           string         `json:"name"`
	WorkDir        string         `json:"work_dir"`
	ProjectID      int64          `json:"project_id,omitempty"`
	ProjectName    string         `json:"project_name,omitempty"`
	HasActiveLoop  bool           `json:"has_active_loop"`
	Model          string         `json:"model,omitempty"`
	ReasoningLevel string         `json:"reasoning_level,omitempty"`
	Status         string         `json:"status,omitempty"`
	Attributes     map[string]any `json:"attributes,omitempty"`
	UpdatedAt      time.Time      `json:"updated_at"`
	KilledAt       *time.Time     `json:"killed_at,omitempty"`
}

type ConfigModelsResultData struct {
	Models    []ConfigModelInfo `json:"models"`
	DefaultID string            `json:"default_id,omitempty"`
}

// ConfigModelInfo describes an available model. Everything but ID comes from the
// provider's catalog; prices are USD per 1M tokens.
type ConfigModelInfo struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	InputPrice  float64 `json:"input_price"`
	OutputPrice float64 `json:"output_price"`

	// EffortLevels are the reasoning levels this model accepts, weakest first.
	// Empty means the model exposes no effort choice — offer no effort step.
	EffortLevels []string `json:"effort_levels,omitempty"`
	// DefaultEffort is the level a switch to this model lands on; empty when
	// EffortLevels is.
	DefaultEffort string `json:"default_effort,omitempty"`
	// CatalogStale means the catalog no longer lists this model; the fields above are its last resolution.
	CatalogStale bool `json:"catalog_stale,omitempty"`
	// ContextWindow is in tokens; 0 when the catalog does not know it.
	ContextWindow int `json:"context_window,omitempty"`
}

type ConfigSkillsResultData struct {
	Skills []ConfigSkillInfo `json:"skills"`
}

type ConfigSkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ScheduleListData defines input for listing a session's schedules.
type ScheduleListData struct {
	SessionID int64 `json:"session_id"`
}

type ScheduleListResultData struct {
	Schedules []ScheduleInfo `json:"schedules"`
}

type ScheduleInfo struct {
	ID          int64      `json:"id"`
	Cron        string     `json:"cron,omitempty"`        // 5-field expr (TZ stripped); empty for one-shot
	Timezone    string     `json:"timezone,omitempty"`    // cron timezone, e.g. "Europe/Berlin"
	OneShotAt   *time.Time `json:"one_shot_at,omitempty"` // set for one-shot (sleep) schedules
	LastFiredAt *time.Time `json:"last_fired_at,omitempty"`
	Fresh       bool       `json:"fresh"`
	Prompt      string     `json:"prompt,omitempty"`
}

// OrchestratorMode accepts only the durable JSON boolean, never a string or number.
func OrchestratorMode(attrs map[string]any) bool {
	on, _ := attrs[SessionAttributeOrchestrator].(bool)

	return on
}

// SpawnedBy accepts only the durable JSON number, never a string or an in-memory integer.
func SpawnedBy(attrs map[string]any) int64 {
	id, _ := attrs[SessionAttributeSpawnedBy].(float64)

	return int64(id)
}

// SpawnedByApp accepts only the durable JSON string naming the app.
func SpawnedByApp(attrs map[string]any) string {
	id, _ := attrs[SessionAttributeSpawnedByApp].(string)

	return id
}

// WorktreeRepoRoot is the repository a coagent-created worktree root was forked from, read only under the
// daemon's origin attestation; empty for any other root.
func WorktreeRepoRoot(attrs map[string]any) string {
	if attrs[SessionAttributeWorktreeOrigin] != WorktreeOriginController {
		return ""
	}

	repo, _ := attrs["repo_root"].(string)

	return repo
}
