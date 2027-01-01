package agentserver

import (
	"context"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/projectchat"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// FileReads is the file-read ledger behind the write guard.
type FileReads interface {
	LookupRead(ctx context.Context, sessionID int64, path string) (sessionwire.FileReadRecord, bool, error)
	RecordRead(ctx context.Context, sessionID int64, path string, record sessionwire.FileReadRecord) error
}

// Store owns the durable state visible through the agent protocol.
type Store interface {
	FileReads
	Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error)
	ListPending(ctx context.Context, sessionID int64) ([]*sessionwire.InboxInput, error)
	LoadActiveMessages(ctx context.Context, sessionID int64) ([]*transcript.Message, error)
	LoadCompletionCheckState(ctx context.Context, sessionID int64) (*sessionwire.CompletionCheckState, error)
	HasBackgroundWakeSource(ctx context.Context, sessionID int64) (bool, error)
	HasPendingBackgroundWait(ctx context.Context, sessionID int64) (bool, error)
	HasOutstandingResponseRecovery(ctx context.Context, sessionID int64) (bool, error)
	GetChildSessionStats(ctx context.Context, sessionID int64) (int, int, error)
	GetSessionTreeUsage(ctx context.Context, sessionID int64) (int, int, float64, error)
	GetSession(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error)
	GetProjectWorkDir(ctx context.Context, projectID int64) (string, error)
}

// Events handles a session's live notifications before the call returns.
type Events interface {
	Emit(sessionID int64, notification sessionevent.Notification)
	RunStarted(sessionID int64)
}

// Processes supplies ledger transactions after the handlers have checked the calling session.
type Processes interface {
	InsertProcess(ctx context.Context, process sessionwire.Process) error
	GetProcess(ctx context.Context, processID string) (sessionwire.Process, error)
	ListRunningBySessions(ctx context.Context, sessionIDs []int64) ([]sessionwire.Process, error)
	Advertise(ctx context.Context, processID string, at time.Time) (bool, error)
	Finalize(ctx context.Context, processID string, end sessionwire.ProcessEnd) (sessionwire.Process, bool, error)
	UpdateOutputSize(ctx context.Context, processID string, size int64) error
}

// Subagents supplies the server-owned link and runner operations for a checked caller.
type Subagents interface {
	Spawn(ctx context.Context, req sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error)
	Result(ctx context.Context, callerID, childID int64) (sessionwire.SubagentResult, error)
	SendToChild(ctx context.Context, callerID, childID int64, callID, msg string) (int64, error)
	StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error)
	LinkPending(ctx context.Context, parentID int64, taskCallID string) (bool, error)
}

// ProjectTools answers model-facing calls after checking the caller is still its project's chat.
type ProjectTools interface {
	ListPipelines(ctx context.Context, callerID int64) (string, error)
	ReadPipeline(ctx context.Context, callerID int64, pipeline string) (string, error)
	SavePipeline(ctx context.Context, callerID int64, save projectchat.Save) (string, error)
	ListRuns(ctx context.Context, callerID int64, pipeline, state string) (string, error)
	ReadRun(ctx context.Context, callerID, runID int64, block string) (string, error)
	StartRun(ctx context.Context, callerID int64, pipeline string, inputs map[string]string) (string, error)
	StopRun(ctx context.Context, callerID, runID int64) (string, error)
	SendToBlock(ctx context.Context, callerID, sessionID int64, message string) (string, error)
}

// Hosts answers the tools that reach beyond the caller's own tree.
type Hosts interface {
	orchestrator.Host
	ProjectTools
}

// Server checks tree identity before calling the owners of state and events.
// Token and run mutexes are never held together.
type Server struct {
	store         Store
	events        Events
	processes     Processes
	subagents     Subagents
	orchestrator  orchestrator.Host
	project       ProjectTools
	schedules     Schedules
	memories      Memories
	mcpServers    MCPServers
	budgets       Budgets
	configuration Configuration
	search        WebSearch
	sources       *Sources
	server        *connect.Server
	http          *http.Server
	mu            sync.Mutex
	tokens        map[[32]byte]int64
	controls      map[[32]byte]*control
	current       map[int64]*control
	runMu         sync.Mutex
	runs          map[int64]*Run
}

// New checks every protocol call before dispatching it to the owner of its state.
func New(
	store Store,
	events Events,
	processes Processes,
	subagents Subagents,
	hosts Hosts,
	schedules Schedules,
	memories Memories,
	mcpServers MCPServers,
	budgets Budgets,
	configuration Configuration,
	search WebSearch,
	sources *Sources,
) *Server {
	s := &Server{
		store:         store,
		events:        events,
		processes:     processes,
		subagents:     subagents,
		orchestrator:  hosts,
		project:       hosts,
		schedules:     schedules,
		memories:      memories,
		mcpServers:    mcpServers,
		budgets:       budgets,
		configuration: configuration,
		search:        search,
		sources:       sources,
		tokens:        make(map[[32]byte]int64),
		controls:      make(map[[32]byte]*control),
		current:       make(map[int64]*control),
		runs:          make(map[int64]*Run),
	}
	s.server = connect.NewServer(s.authenticate)
	s.registerSessionServices()
	s.registerToolServices()
	s.http = newAgentHTTPServer(s.server)

	return s
}

func (s *Server) registerSessionServices() {
	var agents agentv1connect.AgentServiceHandler = s

	agentv1connect.RegisterAgentServiceHandler(s.server, agents)

	var sessions agentv1connect.SessionServiceHandler = s

	agentv1connect.RegisterSessionServiceHandler(s.server, sessions)

	var models agentv1connect.ModelServiceHandler = s

	agentv1connect.RegisterModelServiceHandler(s.server, models)

	var processes agentv1connect.ProcessServiceHandler = s

	agentv1connect.RegisterProcessServiceHandler(s.server, processes)

	var subagents agentv1connect.SubagentServiceHandler = s

	agentv1connect.RegisterSubagentServiceHandler(s.server, subagents)

	var sentFiles agentv1connect.SentFileServiceHandler = s

	agentv1connect.RegisterSentFileServiceHandler(s.server, sentFiles)
}

func (s *Server) registerToolServices() {
	var orchestratorHandler agentv1connect.OrchestratorServiceHandler = s

	agentv1connect.RegisterOrchestratorServiceHandler(s.server, orchestratorHandler)

	var project agentv1connect.ProjectServiceHandler = s

	agentv1connect.RegisterProjectServiceHandler(s.server, project)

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
