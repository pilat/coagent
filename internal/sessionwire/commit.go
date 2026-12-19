package sessionwire

import (
	"encoding/json"
	"time"

	"github.com/pilat/coagent/internal/transcript"
)

const (
	CommitLoop CommitMode = iota
	CommitLifecycle
)

type CommitMode int

// Commit applies one atomic session step; fired budgets suppress Unfired parts.
type Commit struct {
	SessionID     int64                 `json:"session_id"`
	RootID        int64                 `json:"root_id"`
	At            time.Time             `json:"at"`
	Mode          CommitMode            `json:"mode"`
	Accept        []Accept              `json:"accept"`
	Messages      []*transcript.Message `json:"messages"`
	ToolResults   []*transcript.Message `json:"tool_results"`
	Replace       *Replace              `json:"replace"`
	ObserveBudget bool                  `json:"observe_budget"`
	Unfired       Parts                 `json:"unfired"`
	State         StatePatch            `json:"state"`
	Outputs       []Output              `json:"outputs"`
	ToolOutputs   []ToolOutput          `json:"tool_outputs"`
	ClosesRun     bool                  `json:"closes_run"`
}

type Accept struct {
	InputID              int64      `json:"input_id"`
	State                InputState `json:"state"`
	Content              string     `json:"content"`
	Reason               string     `json:"reason"`
	SkillName            string     `json:"skill_name"`
	Answer               string     `json:"answer"`
	LinkRef              int        `json:"link_ref"`
	ModelBound           bool       `json:"model_bound"`
	InvalidateCompletion bool       `json:"invalidate_completion"`
}

type Parts struct {
	Messages []*transcript.Message `json:"messages"`
	State    StatePatch            `json:"state"`
	Outputs  []Output              `json:"outputs"`
}

type Replace struct {
	HeadIDs []int64           `json:"head_ids"`
	Entries []CompactionEntry `json:"entries"`
}

type CandidateChange struct {
	Expected int64 `json:"expected"`
	Next     int64 `json:"next"`
	NextRef  int   `json:"next_ref"`
}

type StatePatch struct {
	Iteration            *int             `json:"iteration"`
	Status               *SessionStatus   `json:"status"`
	TodoItems            *json.RawMessage `json:"todo_items"`
	ContextBaseline      *ContextBaseline `json:"context_baseline"`
	ClearContextBaseline bool             `json:"clear_context_baseline"`
	ContextOverhead      *ContextOverhead `json:"context_overhead"`
	Candidate            *CandidateChange `json:"candidate"`
	MarkCompletionNudge  bool             `json:"mark_completion_nudge"`
	ConfirmedAnswerID    *int64           `json:"confirmed_answer_id"`
	EmptyStopStreak      *int             `json:"empty_stop_streak"`
	ResetContext         bool             `json:"reset_context"`
}

type Output struct {
	// PersistOnly outputs reach the manager through the outbox only, never as live events.
	PersistOnly   bool           `json:"persist_only"`
	Type          OutputType     `json:"type"`
	Content       string         `json:"content"`
	Attributes    map[string]any `json:"attributes"`
	Key           string         `json:"key"`
	MessageRef    int            `json:"message_ref"`
	Phase         string         `json:"phase"`
	ReleasesInput bool           `json:"releases_input"`
	Session       int64          `json:"session"`
}

type CommitResult struct {
	MessageIDs  []int64         `json:"message_ids"`
	Outputs     []*OutputCommit `json:"outputs"`
	BudgetFired bool            `json:"budget_fired"`
	OpenCommand string          `json:"open_command"`
}

// ToolOutput groups direct messages and sent files under one call's output budget.
type ToolOutput struct {
	CallID   string     `json:"call_id"`
	Messages []string   `json:"messages"`
	Files    []SentFile `json:"files"`
}

// SentFile carries the copy's metadata and the tool's chat wording.
type SentFile struct {
	File File   `json:"file"`
	Text string `json:"text"`
}

// CompactionEntry is either an existing active row or a new message in rebuilt transcript order.
type CompactionEntry struct {
	ExistingID int64               `json:"existing_id"`
	Message    *transcript.Message `json:"message"`
}

type OutputCommit struct {
	PersistOnly bool   `json:"persist_only"`
	OutputID    int64  `json:"output_id"`
	Existing    bool   `json:"existing"`
	Content     string `json:"content"`
	LiveContent string `json:"live_content"`
}
