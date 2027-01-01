package controllerapi

import (
	"context"
	"time"

	"github.com/pilat/coagent/internal/sessionevent"
)

// ChatFocusController binds chat state to one manager without widening Controller.
//
//nolint:iface,interfacebloat // optional capability asserted by the local API server.
type ChatFocusController interface {
	BindChat(ctx context.Context, chatID string) error
	ChatFocus(ctx context.Context, chatID string) (int64, error)
	ChatCursor(ctx context.Context, chatID string) (int64, int64, bool, error)
	ChatEntry(ctx context.Context, chatID string, sessionID int64, limit int) ([]ChatOutput, int64, error)
	EnterChat(ctx context.Context, chatID string, sessionID, newest int64) (bool, error)
	AdvanceChat(ctx context.Context, chatID string, sessionID, id int64) (bool, error)
	SetChatFocus(ctx context.Context, chatID string, sessionID int64) error
	SetSessionTitle(ctx context.Context, chatID string, sessionID int64, title string) error
	Orchestrator(ctx context.Context, chatID string, sessionID int64) (bool, error)
	SetOrchestrator(ctx context.Context, chatID string, sessionID int64, on bool) (bool, error)
	ResetChatFocus(ctx context.Context, chatID string, from int64) (bool, error)
	ChatOutputs(ctx context.Context, chatID string, sessionID, after int64, limit int) ([]ChatOutput, error)
	// ChatOutputsBefore returns the newest limit rows below before, or of the whole log when before is 0,
	// oldest first, and whether older rows remain.
	ChatOutputsBefore(ctx context.Context, sessionID, before int64, limit int) ([]ChatOutput, bool, error)
	ChatSessions(ctx context.Context, chatID string) ([]ChatSessionInfo, error)
	SessionKilled(ctx context.Context, sessionID int64) (bool, error)
	Subagents(ctx context.Context, rootID int64) ([]SubagentInfo, error)
	SessionStatus(ctx context.Context, rootID int64) (SessionStatusInfo, error)
	OutputFile(ctx context.Context, sessionID, outputID, offset int64, maxBytes int) (OutputFileContent, error)
	BackgroundProcesses(
		ctx context.Context,
		sessionID int64,
		before string,
		limit int,
	) ([]BackgroundProcessInfo, bool, error)
	BackgroundProcessOutput(
		ctx context.Context,
		sessionID int64,
		processID string,
		maxBytes int,
	) (BackgroundProcessOutput, error)
	// SessionInputs returns the newest limit sent inputs below before, or of all when before is 0,
	// oldest first, and whether older ones remain.
	SessionInputs(ctx context.Context, rootID, before int64, limit int) ([]SessionInputInfo, bool, error)
	// SubagentMessages returns the newest limit entries of a subagent's conversation below before, or of
	// all when before is 0, oldest first, and whether older ones remain. It is authorized as its root's reads.
	SubagentMessages(ctx context.Context, subagentID, before int64, limit int) ([]SubagentMessageInfo, bool, error)

	// ToolCall reads a call made by the exact root or subagent session, authorized as its root's reads.
	// An absent or ambiguous call id reads as not found.
	ToolCall(ctx context.Context, sessionID int64, callID string, maxBytes int) (ToolCallDetail, error)
}

type ChatOutput struct {
	ID        int64     `json:"id"`
	SessionID int64     `json:"session_id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	// Kind is "step", "answer" or another output-log row kind; empty when unknown.
	Kind      string         `json:"kind,omitempty"`
	ToolCalls []ToolCallInfo `json:"tool_calls,omitempty"`
	// SignalSessionID is the watched root an outcome signal row reports on; 0 for other rows.
	SignalSessionID int64 `json:"signal_session_id,omitempty"`
	// SignalRunID is the run whose end the signal reports to its project's chat.
	SignalRunID int64 `json:"signal_run_id,omitempty"`
	// InputID is the inbox input a sent-message copy row mirrors; 0 for other rows.
	InputID int64 `json:"input_id,omitempty"`
	// File is the file the row announces; nil for other rows.
	File *FileInfo `json:"file,omitempty"`
}

// ChatSessionInfo describes a live root as a session list shows it.
type ChatSessionInfo struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Scheduled bool   `json:"scheduled"`
	// ProjectName is the project the root runs in.
	ProjectName    string         `json:"project_name"`
	Title          string         `json:"title,omitempty"`
	WorkDir        string         `json:"work_dir"`
	Model          string         `json:"model,omitempty"`
	ReasoningLevel string         `json:"reasoning_level,omitempty"`
	Status         string         `json:"status,omitempty"`
	Orchestrator   bool           `json:"orchestrator"`
	Attributes     map[string]any `json:"attributes,omitempty"`
	Activity       time.Time      `json:"activity"`
	// Latest previews the newest output's text, type and kind. Row metadata is read from the log.
	Latest   *ChatOutput        `json:"latest,omitempty"`
	State    sessionevent.State `json:"state"`
	TurnOver bool               `json:"turn_over"`
	// ContextTokens is the last measured request on the current model, ContextWindow that model's window; 0 when unknown.
	ContextTokens int `json:"context_tokens,omitempty"`
	ContextWindow int `json:"context_window,omitempty"`
	// Temporary reports that the root's project lives under the temporary root.
	Temporary bool `json:"temporary,omitempty"`
	// LastAskSender is the InputSender* of the newest pending or model-accepted sent input; empty when none.
	LastAskSender string `json:"last_ask_sender,omitempty"`
	// LastAskSenderSessionID is that input's orchestrator root when LastAskSender is InputSenderSession.
	LastAskSenderSessionID int64 `json:"last_ask_sender_session_id,omitempty"`
	// RunID is the run whose block the root carries out; 0 for a session of its own.
	RunID int64 `json:"run_id,omitempty"`
	// ProjectChat marks the root that is its project's chat.
	ProjectChat bool `json:"project_chat,omitempty"`
}

// Subagent states as served to clients: link states, with a killed child session reading as killed.
const (
	SubagentQueued    = "queued"
	SubagentRunning   = "running"
	SubagentCompleted = "completed"
	SubagentFailed    = "failed"
	SubagentStopped   = "stopped"
	SubagentKilled    = "killed"
)

// SubagentInfo describes one subagent of a root.
type SubagentInfo struct {
	SessionID     int64           `json:"session_id"`
	ParentID      int64           `json:"parent_id"`
	TaskCallID    string          `json:"task_call_id,omitempty"`
	Depth         int             `json:"depth"`
	Description   string          `json:"description"`
	AgentType     string          `json:"agent_type"`
	Model         string          `json:"model"`
	State         string          `json:"state"`
	Background    bool            `json:"background"`
	CreatedAt     time.Time       `json:"created_at"`
	ResultPreview string          `json:"result_preview,omitempty"`
	Rounds        []SubagentRound `json:"rounds"`
	// LatestToolCall is a running subagent's newest tool call; nil otherwise.
	LatestToolCall *ToolCallInfo `json:"latest_tool_call,omitempty"`
}

// Subagent conversation entry roles as served to clients.
const (
	MessageRoleUser      = "user"
	MessageRoleAssistant = "assistant"
	MessageRoleTool      = "tool"
	MessageRoleSummary   = "summary"
)

// SubagentMessageInfo is one entry of a subagent's conversation.
type SubagentMessageInfo struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	// Clipped reports that Text was cut short.
	Clipped    bool           `json:"clipped,omitempty"`
	ToolCalls  []ToolCallInfo `json:"tool_calls,omitempty"`
	ToolName   string         `json:"tool_name,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	ToolError  bool           `json:"tool_error,omitempty"`
	Reasoning  bool           `json:"reasoning,omitempty"`
	Compacted  bool           `json:"compacted,omitempty"`
	// Round is the subagent round the entry belongs to; 0 when unknown.
	Round int64 `json:"round"`
}

// Subagent round starts and ends as served to clients; unrecorded marks a fact lost before rounds were recorded.
const (
	RoundStartSpawn      = "spawn"
	RoundStartFollowUp   = "follow_up"
	RoundStartWake       = "wake"
	RoundStartUnrecorded = "unrecorded"
	RoundEndCompleted    = "completed"
	RoundEndFailed       = "error"
	RoundEndStopped      = "stopped"
	RoundEndKilled       = "killed"
	RoundEndUnrecorded   = "unrecorded"
)

// SubagentRound is one round of a subagent; anchors are 0 and times nil when unknown or not applicable.
type SubagentRound struct {
	Seq           int64      `json:"seq"`
	Background    bool       `json:"background"`
	Reconstructed bool       `json:"reconstructed"`
	Start         string     `json:"start"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FromSessionID int64      `json:"from_session_id,omitempty"`
	FromOutputID  int64      `json:"from_output_id,omitempty"`
	FromRound     int64      `json:"from_round,omitempty"`
	// End is empty while the round is open.
	End         string     `json:"end,omitempty"`
	Incomplete  bool       `json:"incomplete,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	ToOutputID  int64      `json:"to_output_id,omitempty"`
	ToRound     int64      `json:"to_round,omitempty"`
}

// SessionStatusInfo is what /status renders for a root, as data, plus its environment.
type SessionStatusInfo struct {
	SessionID           int64                   `json:"session_id"`
	Context             *ContextUsageInfo       `json:"context,omitempty"`
	PromptTokens        int                     `json:"prompt_tokens"`
	CompletionTokens    int                     `json:"completion_tokens"`
	CacheReadTokens     int                     `json:"cache_read_tokens"`
	CacheWriteTokens    int                     `json:"cache_write_tokens"`
	CostUSD             float64                 `json:"cost_usd"`
	Budget              *BudgetInfo             `json:"budget,omitempty"`
	SubagentsActive     int                     `json:"subagents_active"`
	SubagentsBackground int                     `json:"subagents_background"`
	SubagentsTotal      int                     `json:"subagents_total"`
	BackgroundProcesses []BackgroundProcessInfo `json:"background_processes,omitempty"`
	Todos               []TodoInfo              `json:"todos,omitempty"`
	Waits               int                     `json:"waits"`
	RootIteration       int                     `json:"root_iteration"`
	ChildIterations     int                     `json:"child_iterations"`
	EpisodeStartedAt    *time.Time              `json:"episode_started_at,omitempty"`
	ObservedAt          time.Time               `json:"observed_at"`
	Environment         SessionEnvironmentInfo  `json:"environment"`
}

// Context part names, as ContextUsageInfo.Parts keys them.
const (
	ContextPartSystemPrompt = "system_prompt"
	ContextPartTools        = "tool_definitions"
	ContextPartSummary      = "summary"
	ContextPartUser         = "user_messages"
	ContextPartAssistant    = "assistant_messages"
	ContextPartToolCalls    = "tool_calls"
	ContextPartToolResults  = "tool_results"
	ContextPartImages       = "images"
	// ContextPartRemainder stands for the never-remembered system prompt and tool definitions.
	ContextPartRemainder = "remainder"
)

// ContextUsageInfo is in tokens. Live is false for an idle root's last measured request.
type ContextUsageInfo struct {
	Used          int            `json:"used"`
	Window        int            `json:"window"`
	OutputReserve int            `json:"output_reserve"`
	CompactionAt  int            `json:"compaction_at"`
	Approximate   bool           `json:"approximate"`
	Live          bool           `json:"live"`
	Parts         map[string]int `json:"parts,omitempty"`
	// RememberedAt dates an idle root's system-prompt and tool-definition parts.
	RememberedAt *time.Time `json:"remembered_at,omitempty"`
}

type BudgetInfo struct {
	State             string         `json:"state"`
	Generation        int64          `json:"generation"`
	CostLimitUSD      *float64       `json:"cost_limit_usd,omitempty"`
	CostSpentUSD      float64        `json:"cost_spent_usd"`
	CostRemainingUSD  *float64       `json:"cost_remaining_usd,omitempty"`
	DurationLimit     *time.Duration `json:"duration_limit,omitempty"`
	Elapsed           *time.Duration `json:"elapsed,omitempty"`
	DurationRemaining *time.Duration `json:"duration_remaining,omitempty"`
	FiredReason       string         `json:"fired_reason,omitempty"`
}

type TodoInfo struct {
	Content  string `json:"content"`
	Status   string `json:"status"`
	Priority string `json:"priority,omitempty"`
}

type SessionEnvironmentInfo struct {
	WorkDir        string   `json:"work_dir"`
	Model          string   `json:"model"`
	Effort         string   `json:"effort,omitempty"`
	AgentType      string   `json:"agent_type"`
	Orchestrator   bool     `json:"orchestrator"`
	SandboxEnabled bool     `json:"sandbox_enabled"`
	MCPServers     []string `json:"mcp_servers,omitempty"`
	Branch         string   `json:"branch,omitempty"`
}

// Input senders as served to clients.
const (
	InputSenderHuman    = "human"
	InputSenderApp      = "app"
	InputSenderSession  = "session"
	InputSenderSchedule = "schedule"
)

// SessionInputInfo is one input a root received, in the inbox's own id space.
type SessionInputInfo struct {
	ID              int64      `json:"id"`
	SessionID       int64      `json:"session_id"`
	Text            string     `json:"text"`
	ReceivedAt      time.Time  `json:"received_at"`
	Sender          string     `json:"sender"`
	SenderID        string     `json:"sender_id,omitempty"`
	SenderSessionID int64      `json:"sender_session_id,omitempty"`
	SenderName      string     `json:"sender_name,omitempty"`
	State           string     `json:"state"`
	Files           []FileInfo `json:"files,omitempty"`
}
