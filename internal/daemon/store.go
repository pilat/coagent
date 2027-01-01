package daemon

import (
	"context"
	"database/sql"
	"time"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Store is the persistence view required by daemon.
type Store interface { //nolint:interfacebloat // Lifecycle commands share atomic session, inbox and output state.
	agentserver.Store
	WithTx(context.Context, func(*sql.Tx) error) error
	ObserveBudget(context.Context, int64, time.Time, string) (*budget.Record, bool, error)
	StopFiredBudgetRoot(ctx context.Context, rootID int64) (bool, error)
	CallMessages(context.Context, []int64, []string) ([]sessionstore.CallMessage, error)
	CallResult(context.Context, int64, string) (string, string, error)
	OutputFile(context.Context, int64, int64) (*sessionwire.File, error)
	ActiveMessagesMark(ctx context.Context, sessionID int64) (count, newest int64, err error)
	UpdateSessionModel(ctx context.Context, id int64, model, reasoningLevel string) error
	ListAllSessions(ctx context.Context) ([]*sessionwire.SessionRecord, error)
	ListTree(ctx context.Context, rootID int64) ([]*sessionwire.SessionRecord, error)
	UpdateSessionStatus(ctx context.Context, id int64, status sessionwire.SessionStatus) error
	Enqueue(context.Context, sessionstore.Input) (*sessionstore.Enqueued, error)
	Woken() <-chan struct{}
	TakeWoken() []int64
	PeekPending(context.Context, int64) (*sessionwire.InboxInput, error)
	CancelPendingInput(ctx context.Context, inputID int64, reason string) error
	CancelPendingInputsForStop(context.Context, []int64, string) (int64, error)
	HasAcceptedInput(context.Context, int64) (bool, error)
	Answer(ctx context.Context, sessionID int64) (string, bool, error)
	LatestMessage(ctx context.Context, sessionID int64) (string, error)
	ListSessionsWithRecoverableInput(context.Context) ([]int64, error)
	EnqueueOutput(ctx context.Context, draft sessionstore.OutputDraft) (*sessionwire.OutputCommit, error)
	CreateRoot(
		ctx context.Context,
		create sessionstore.RootCreate,
	) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error)
	ReplaceRoot(
		ctx context.Context,
		oldSessionID int64,
		name, workDir string,
	) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error)
	ReplaceRootForInput(
		ctx context.Context,
		oldSessionID, inputID int64,
		name, workDir string,
	) (*sessionwire.SessionRecord, *sessionwire.OutputCommit, error)
	ResolveReplacement(ctx context.Context, sessionID int64) (int64, error)
	NewestRoot(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error)
	ReplacementChain(ctx context.Context, sessionID int64) ([]int64, error)
	ReadWatch(context.Context, sessionstore.WatchRead) (*sessionstore.WatchPage, error)
	ArmWatch(context.Context, int64, int64, bool) (bool, error)
	Unsubscribe(context.Context, int64, int64) (bool, error)
	WatchStates(context.Context, int64) (map[int64]sessionstore.WatchState, error)
	FireWatches(context.Context, sessionstore.WatchFire) (int, error)
	RecordSessionStartFailure(context.Context, int64, string) (bool, error)
	BeginLifecycleInput(ctx context.Context, inputID int64, command, content string) (*sessionwire.OutputCommit, error)
	MarkSessionKilledWithOutput(
		ctx context.Context,
		sessionID int64,
		cancelledProcesses int,
	) (*sessionwire.OutputCommit, error)
	CompleteExplicitStop(
		ctx context.Context,
		rootID, inputID int64,
		cancelledProcesses int,
	) (*sessionwire.OutputCommit, error)
	SelectInterruptedExplicitStops(ctx context.Context) ([]sessionstore.InterruptedExplicitStop, error)
	Get(ctx context.Context, rootID int64) (*budget.Record, error)
	Arm(ctx context.Context, mutation budget.Mutation) (*budget.Record, error)
	Clear(ctx context.Context, mutation budget.Mutation) (*budget.Record, error)
	HasBackgroundObligationByRoot(ctx context.Context, rootID int64) (bool, error)
	GetProjectWorkDir(ctx context.Context, projectID int64) (string, error)
	GetProjectName(ctx context.Context, projectID int64) (string, error)
	ChatSessions(context.Context) ([]sessionstore.ChatSession, error)
	ListProjects(context.Context) ([]sessionstore.ProjectRow, error)
	OpenProjectChat(context.Context, sessionstore.RootCreate) (int64, error)
	ChatProject(context.Context, int64) (sessionstore.ProjectRow, bool, error)
	ReactivateForSchedule(context.Context, int64) (bool, error)
}
