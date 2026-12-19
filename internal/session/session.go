package session

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

const compactionThreshold = 80000

// Events receives live, non-durable notifications for the controller.
type Events interface {
	Emit(notification sessionevent.Notification)
}

// RunningProcesses renders the session's own advertised running processes.
type RunningProcesses func(context.Context) (string, error)

// Input carries the assembled dependencies and durable activation snapshot.
type Input struct {
	ImageAuthorizer          ImageAuthorizer
	Record                   *sessionwire.SessionRecord
	Model                    Model
	ModelFacts               ModelFacts
	Loader                   *loader.Service
	Registry                 *tool.Registry
	CallHooks                tool.CallHooks
	StopHook                 StopHook
	Frames                   tool.FrameRule
	Prompt                   *sessionprompt.Builder
	Store                    Store
	Events                   Events
	ExternalCalls            map[string]string
	OpeningContext           string
	OutputEnabled            bool
	PreserveStopped          bool
	Schedules                string
	Status                   string
	BackgroundSnapshot       string
	RunningProcesses         RunningProcesses
	CompactionDeferAnnounced bool
}

// Session executes one activation over an assembled tool and model stack.
type Session struct {
	imageAuthorizer ImageAuthorizer
	workDir         string
	projectID       int64
	model           Model
	modelFacts      ModelFacts
	loader          *loader.Service
	registry        *tool.Registry
	callHooks       tool.CallHooks
	stopHook        StopHook
	activationIndex map[string][]string
	openCommand     string
	agentsMD        string
	store           Store
	rootID          int64
	parentID        int64
	id              int64
	iterationOffset int
	// modelMu orders queued facts and context measurements with model adoption.
	modelMu         sync.RWMutex
	stamper         sessionprompt.Timestamper
	prompt          *sessionprompt.Builder
	events          Events
	schedules       string
	status          string
	outputEnabled   bool
	preserveStopped bool
	budgetFired     bool

	// Loop execution state
	ms                *messageStore
	loopDetector      *loopDetector
	compactionFocus   string // optional /compact focus, set for one compact() then cleared
	pendingCompaction bool
	compactionInput   *PendingInput
	// Summary row of the last auto compaction; keys its success output
	// (`compaction:<id>:succeeded`) so a replay is an idempotent no-op.
	compactionSummaryDBID int64
	compactionOutputs     []*sessionwire.OutputCommit
	// compactionDeferAnnounced survives the session object: the daemon rebuilds
	// this Session on every wake, so per-run state would re-announce per wake.
	compactionDeferAnnounced bool
	suspended                bool
	// stagedCalls are tool_call ids the daemon has already started outside work
	// for (call id → tool name). Loop-read only; set once at construction.
	stagedCalls              map[string]string
	activeBackgroundSnapshot string
	runningProcesses         RunningProcesses
	// Under modelMu with the model facts: a measurement describes one model's
	// window and tokenizer. nil baseline = nothing measured.
	baseline     *contextBaseline
	pendingModel *ModelFacts
	// overhead is the last remembered system-prompt and tool-definition size; loop-only.
	overhead   [2]int
	modelEpoch uint64
}

// Store is the persistence view required by session.
type Store interface {
	Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error)
	ListPending(ctx context.Context, sessionID int64) ([]*sessionwire.InboxInput, error)

	HasBackgroundWakeSource(ctx context.Context, sessionID int64) (bool, error)
	LoadActiveMessages(ctx context.Context, sessionID int64) ([]*transcript.Message, error)
	LoadCompletionCheckState(ctx context.Context, sessionID int64) (*sessionwire.CompletionCheckState, error)
	HasOutstandingResponseRecovery(ctx context.Context, sessionID int64) (bool, error)
	GetChildSessionStats(ctx context.Context, sessionID int64) (int, int, error)
	GetSessionTreeUsage(ctx context.Context, sessionID int64) (int, int, float64, error)
	LookupRead(ctx context.Context, sessionID int64, path string) (sessionwire.FileReadRecord, bool, error)
	RecordRead(ctx context.Context, sessionID int64, path string, record sessionwire.FileReadRecord) error
}

// New installs a prepared session and restores its durable transcript.
func New(ctx context.Context, in Input) (*Session, error) {
	r := in.Record

	s := &Session{
		imageAuthorizer:          in.ImageAuthorizer,
		workDir:                  in.Prompt.WorkDir,
		projectID:                r.ProjectID,
		id:                       r.ID,
		rootID:                   r.RootID,
		parentID:                 r.ParentID,
		model:                    in.Model,
		modelFacts:               in.ModelFacts,
		loader:                   in.Loader,
		registry:                 in.Registry,
		callHooks:                in.CallHooks,
		stopHook:                 in.StopHook,
		prompt:                   in.Prompt,
		agentsMD:                 in.OpeningContext,
		store:                    in.Store,
		stamper:                  sessionprompt.NewTimestamper(r.UpdatedAt),
		loopDetector:             newLoopDetector(),
		stagedCalls:              in.ExternalCalls,
		schedules:                in.Schedules,
		status:                   in.Status,
		events:                   in.Events,
		outputEnabled:            in.OutputEnabled,
		preserveStopped:          in.PreserveStopped,
		activeBackgroundSnapshot: in.BackgroundSnapshot,
		runningProcesses:         in.RunningProcesses,
		compactionDeferAnnounced: in.CompactionDeferAnnounced,
		iterationOffset:          r.Iteration,
	}
	if s.rootID == 0 {
		s.rootID = s.id
	}

	if remembered := r.ContextOverhead(); remembered != nil {
		s.overhead = [2]int{remembered.SystemPrompt, remembered.Tools}
	}

	s.ms = newMessageStore(in.Store, r.ID, in.Frames)
	if err := s.ms.reloadMessages(ctx); err != nil {
		return nil, fmt.Errorf("restore transcript: %w", err)
	}

	s.installPersistedBaseline(r.ContextBaseline())

	if len(s.ms.getMessages()) == 0 {
		if err := s.persistState(ctx, 0, sessionwire.SessionStatusActive); err != nil {
			return nil, err
		}
	}

	s.emit(sessionevent.Notification{Type: sessionevent.NotifyContextChanged})

	return s, nil
}

// RequestCompaction queues a forced checkpoint for the next boundary.
func (s *Session) RequestCompaction() {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	s.pendingCompaction = true
}

func (s *Session) PrepareUserMessage(ctx context.Context, message string) (string, error) {
	prepared, err := s.PrepareUserMessageDetailed(ctx, message)
	return prepared.Content, err
}

func (s *Session) PrepareUserMessageDetailed(
	ctx context.Context,
	message string,
) (sessionprompt.PreparedMessage, error) {
	prepared, err := sessionprompt.PrepareUserMessageDetailed(ctx, s.loader, message)
	if err != nil {
		return prepared, fmt.Errorf("prepare user message: %w", err)
	}

	return prepared, nil
}

func (s *Session) adoptOpenCommand(command string) {
	s.openCommand = ""

	if len(s.activationIndex[command]) > 0 {
		s.openCommand = command
	}
}

func (s *Session) compactionCommandInput() *PendingInput {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	if s.compactionInput == nil {
		return nil
	}

	input := *s.compactionInput

	return &input
}

func (s *Session) setCompactionCommandInput(input PendingInput) {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	s.compactionInput = &input
}

func (s *Session) clearCompactionCommandInput() {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	s.compactionInput = nil
}

// setCompactionFocus records (or clears) the one-shot /compact focus.
func (s *Session) setCompactionFocus(focus string) {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	s.compactionFocus = focus
}

// consumePendingCompaction atomically reads and clears the pending compaction request.
func (s *Session) consumePendingCompaction() bool {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	pending := s.pendingCompaction
	s.pendingCompaction = false

	return pending
}

func (s *Session) persistState(ctx context.Context, iteration int, status sessionwire.SessionStatus) error {
	raw, err := json.Marshal(s.prompt.Todos.List())
	if err != nil {
		return fmt.Errorf("persist state: %w", err)
	}

	data := json.RawMessage(raw)
	c := s.newCommit()
	c.State = sessionwire.StatePatch{Iteration: &iteration, Status: &status, TodoItems: &data}
	_, err = s.commit(ctx, c)

	return err
}
