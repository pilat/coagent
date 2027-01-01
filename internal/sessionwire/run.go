package sessionwire

// AgentTypeBrowser names the built-in type whose search policy is reserved.
const AgentTypeBrowser = "browser"

// AgentEndedText keeps stream loss distinct from a session error on either side.
const AgentEndedText = "the agent has ended"

// Opening is the server's activation snapshot, independent of project file reads.
type Opening struct {
	Record                   *SessionRecord    `json:"record"`
	Instructions             string            `json:"instructions"`
	Memories                 []Memory          `json:"memories"`
	Model                    string            `json:"model"`
	Effort                   string            `json:"effort"`
	ModelPriced              bool              `json:"model_priced"`
	ExternalCalls            map[string]string `json:"external_calls"`
	Schedules                string            `json:"schedules"`
	Status                   string            `json:"status"`
	ActiveSubagents          []ActiveSubagent  `json:"active_subagents"`
	OrchestratorMode         bool              `json:"orchestrator_mode"`
	ProjectChat              bool              `json:"project_chat"`
	CompactionDeferAnnounced bool              `json:"compaction_defer_announced"`
	PreserveStopped          bool              `json:"preserve_stopped"`
	RootKilled               bool              `json:"root_killed"`
}

// ActiveSubagent captures an in-flight child at activation start.
type ActiveSubagent struct {
	ChildID  int64  `json:"child_id"`
	Blocking bool   `json:"blocking"`
	State    string `json:"state"`
}

// RunEnd carries the outcome after a run and its session have closed.
type RunEnd struct {
	Skipped              bool   `json:"skipped"`
	OpenError            string `json:"open_error"`
	RunError             string `json:"run_error"`
	Panicked             bool   `json:"panicked"`
	Answered             bool   `json:"answered"`
	Suspended            bool   `json:"suspended"`
	BudgetFired          bool   `json:"budget_fired"`
	ErrorReported        bool   `json:"error_reported"`
	DeferNoticeAnnounced bool   `json:"defer_notice_announced"`
}

// AssemblyErrorText keeps construction errors identical on both sides of the wall.
func AssemblyErrorText(reason string) string {
	return "assemble session: " + reason
}
