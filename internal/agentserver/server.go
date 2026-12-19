package agentserver

import (
	"context"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// Store owns the durable state visible through the agent protocol.
type Store interface {
	Commit(context.Context, sessionwire.Commit) (*sessionwire.CommitResult, error)
	ListPending(context.Context, int64) ([]*sessionwire.InboxInput, error)
	LoadActiveMessages(context.Context, int64) ([]*transcript.Message, error)
	LoadCompletionCheckState(context.Context, int64) (*sessionwire.CompletionCheckState, error)
	HasBackgroundWakeSource(context.Context, int64) (bool, error)
	HasPendingBackgroundWait(ctx context.Context, sessionID int64) (bool, error)
	HasOutstandingResponseRecovery(context.Context, int64) (bool, error)
	GetChildSessionStats(context.Context, int64) (int, int, error)
	GetSessionTreeUsage(context.Context, int64) (int, int, float64, error)
	LookupRead(context.Context, int64, string) (sessionwire.FileReadRecord, bool, error)
	RecordRead(context.Context, int64, string, sessionwire.FileReadRecord) error
	GetSession(context.Context, int64) (*sessionwire.SessionRecord, error)
}

// Events handles a session's live notifications before the call returns.
type Events interface {
	Emit(sessionID int64, notification sessionevent.Notification)
}

// Processes supplies ledger transactions after the handlers have checked the calling session.
type Processes interface {
	InsertProcess(context.Context, sessionwire.Process) error
	GetProcess(context.Context, string) (sessionwire.Process, error)
	ListRunningBySessions(context.Context, []int64) ([]sessionwire.Process, error)
	Advertise(context.Context, string, time.Time) (bool, error)
	Finalize(context.Context, string, sessionwire.ProcessEnd) (sessionwire.Process, bool, error)
	UpdateOutputSize(context.Context, string, int64) error
}

// Subagents supplies the server-owned link and runner operations for a checked caller.
type Subagents interface {
	Spawn(ctx context.Context, req sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error)
	Result(ctx context.Context, callerID, childID int64) (sessionwire.SubagentResult, error)
	SendToChild(ctx context.Context, callerID, childID int64, callID, msg string) (int64, error)
	StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error)
	LinkPending(ctx context.Context, parentID int64, taskCallID string) (bool, error)
}

// Server checks tree identity before calling the owners of state and events.
// Token and model mutexes are never held together.
type Server struct {
	store         Store
	events        Events
	processes     Processes
	subagents     Subagents
	orchestrator  orchestrator.Host
	schedules     Schedules
	memories      Memories
	mcpServers    MCPServers
	budgets       Budgets
	configuration Configuration
	search        WebSearch
	server        *connect.Server
	mu            sync.Mutex
	tokens        map[[32]byte]int64
	modelMu       sync.Mutex
	models        map[int64][]ModelChoice
}

// New checks every protocol call before dispatching it to the owner of its state.
func New(
	store Store,
	events Events,
	processes Processes,
	subagents Subagents,
	host orchestrator.Host,
	schedules Schedules,
	memories Memories,
	mcpServers MCPServers,
	budgets Budgets,
	configuration Configuration,
	search WebSearch,
) *Server {
	s := &Server{
		store:         store,
		events:        events,
		processes:     processes,
		subagents:     subagents,
		orchestrator:  host,
		schedules:     schedules,
		memories:      memories,
		mcpServers:    mcpServers,
		budgets:       budgets,
		configuration: configuration,
		search:        search,
		tokens:        make(map[[32]byte]int64),
		models:        make(map[int64][]ModelChoice),
	}
	s.server = connect.NewServer(s.authenticate)
	s.registerServices()

	return s
}

// Transport starts no listener or background goroutine.
func (s *Server) Transport() connect.Transport { return connectinprocess.New(s.server) }

func (s *Server) registerServices() {
	var sessions agentv1connect.SessionServiceHandler = s

	agentv1connect.RegisterSessionServiceHandler(s.server, sessions)

	var models agentv1connect.ModelServiceHandler = s

	agentv1connect.RegisterModelServiceHandler(s.server, models)

	var processes agentv1connect.ProcessServiceHandler = s

	agentv1connect.RegisterProcessServiceHandler(s.server, processes)

	var subagents agentv1connect.SubagentServiceHandler = s

	agentv1connect.RegisterSubagentServiceHandler(s.server, subagents)

	var orchestratorHandler agentv1connect.OrchestratorServiceHandler = s

	agentv1connect.RegisterOrchestratorServiceHandler(s.server, orchestratorHandler)

	var schedules agentv1connect.ScheduleServiceHandler = s

	agentv1connect.RegisterScheduleServiceHandler(s.server, schedules)

	var memories agentv1connect.MemoryServiceHandler = s

	agentv1connect.RegisterMemoryServiceHandler(s.server, memories)

	var mcpRegistry agentv1connect.McpRegistryServiceHandler = s

	agentv1connect.RegisterMcpRegistryServiceHandler(s.server, mcpRegistry)

	var budgets agentv1connect.BudgetServiceHandler = s

	agentv1connect.RegisterBudgetServiceHandler(s.server, budgets)

	var configuration agentv1connect.ConfigServiceHandler = s

	agentv1connect.RegisterConfigServiceHandler(s.server, configuration)

	var search agentv1connect.WebSearchServiceHandler = s

	agentv1connect.RegisterWebSearchServiceHandler(s.server, search)
}
