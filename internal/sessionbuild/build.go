package sessionbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

// Agent keeps a tree's protocol capabilities available across activations.
type Agent interface {
	session.Store
	processsupervisor.Ledger
	builtin.Spawner
	builtin.Ledgers
	builtin.Configuration
	builtin.WebSearcher
	builtin.SentFileChecker
	orchestrator.Host
	Events(sessionID int64) session.Events
	Model(sessionID int64) session.Model
}

// BuildInput combines construction dependencies with one activation snapshot.
type BuildInput struct {
	Record                   *sessionwire.SessionRecord
	Config                   *config.Config
	Secrets                  config.Secrets
	MemoryStore              memory.CuratedStore
	Store                    session.Store
	Model                    session.Model
	ModelPriced              bool
	Ledgers                  builtin.Ledgers
	Configuration            builtin.Configuration
	WebSearch                builtin.WebSearcher
	SentFiles                builtin.SentFileChecker
	ModelID                  string
	Effort                   string
	GitClient                git.Client
	MCPStore                 mcpstore.Store
	MarketplaceCache         *loader.MarketplaceCache
	Supervisor               *processsupervisor.Supervisor
	ProcessLedger            processsupervisor.Ledger
	Subagents                builtin.Spawner
	SubagentCandidates       []config.ModelEntry
	Orchestrator             orchestrator.Host
	OrchestratorMode         bool
	WaitGuard                *builtin.WaitGuard
	Resources                *builtin.Resources
	Loader                   *loader.Service
	ExternalCalls            map[string]string
	Events                   session.Events
	WorkDir                  string
	RepoRoot                 string
	ExtraSkills              []*loader.Skill
	Schedules                string
	Status                   string
	OutputEnabled            bool
	PreserveStoppedStatus    bool
	ActiveSubagents          []sessionprompt.ActiveSubagentInfo
	CompactionDeferAnnounced bool
}

// WithAgent binds the activation's capabilities to one tree connection.
func (in BuildInput) WithAgent(agent Agent, sessionID int64) BuildInput {
	in.Store = agent
	in.Events = agent.Events(sessionID)
	in.Model = agent.Model(sessionID)
	in.ProcessLedger = agent
	in.Subagents = agent
	in.Ledgers = agent
	in.Configuration = agent
	in.WebSearch = agent
	in.SentFiles = agent
	in.WaitGuard = builtin.NewWaitGuard(in.Ledgers, sessionID)
	in.Orchestrator = agent

	return in
}

// Build assembles a run around its server-provided model capability.
func Build(ctx context.Context, in BuildInput) (*session.Session, func(), error) {
	if in.Record == nil || in.Record.ID == 0 || in.WorkDir == "" || in.Store == nil || in.Config == nil {
		return nil, nil, errors.New("session record, workdir and store are required")
	}

	set, agentConfig, err := prepareInput(ctx, &in)
	if err != nil {
		return nil, nil, err
	}

	return build(ctx, in, set, agentConfig)
}

// RetireToolResources releases cached tools after a stopped session joins.
func RetireToolResources(resources *builtin.Resources, sessionID int64) error {
	if resources == nil {
		return nil
	}

	if err := resources.Retire(sessionID); err != nil {
		return fmt.Errorf("retire session tool resources: %w", err)
	}

	return nil
}

// CloseToolResources releases the shared cache after all runners join.
func CloseToolResources(resources *builtin.Resources) error {
	if resources == nil {
		return nil
	}

	if err := resources.Close(); err != nil {
		return fmt.Errorf("close session tool resources: %w", err)
	}

	return nil
}

func build(
	ctx context.Context,
	in BuildInput,
	set *registry.Set,
	agentConfig registry.AgentTypeConfig,
) (*session.Session, func(), error) {
	openingContext, skills := loadOpeningContext(ctx, in, agentConfig)

	todos, err := restoreTodos(in.Record.TodoItems)
	if err != nil {
		return nil, nil, err
	}

	reg, stack, err := buildRegistry(ctx, in, todos)
	if err != nil {
		return nil, nil, err
	}
	var once sync.Once
	cleanup := func() { once.Do(func() { _ = stack.Close() }) }

	facts := modelFacts(in.Config, in.ModelID, in.Effort)
	framesAvailable := slices.ContainsFunc(reg.IDs(), stack.Frames().Owns)
	registerSessionTools(reg, in, set, framesAvailable)

	unfiltered := reg

	reg = filterRegistryForAgent(set, reg, agentConfig, stack.Frames().Owns)
	if reg.Get("batch") != nil {
		reg.Register(builtin.NewBatchTool(reg))
	}

	registerMCPSkills(ctx, in.Loader, stack.MCPSkills(), unfiltered, reg)
	prompt := preparePrompt(in, agentConfig, skills, todos, reg, stack, facts)

	var frames tool.FrameRule
	if agentConfig.FrameSession {
		frames = stack.Frames()
	}

	input := session.Input{
		Record:                   in.Record,
		Model:                    in.Model,
		ModelFacts:               facts,
		Loader:                   in.Loader,
		Registry:                 reg,
		Frames:                   frames,
		Prompt:                   prompt,
		Store:                    in.Store,
		Events:                   in.Events,
		ExternalCalls:            in.ExternalCalls,
		OpeningContext:           openingContext,
		OutputEnabled:            in.OutputEnabled,
		PreserveStopped:          in.PreserveStoppedStatus,
		Schedules:                in.Schedules,
		Status:                   in.Status,
		BackgroundSnapshot:       in.backgroundSnapshot(ctx),
		RunningProcesses:         in.runningProcesses,
		CompactionDeferAnnounced: in.CompactionDeferAnnounced,
		ImageAuthorizer:          imageAuthorizer(stack),
	}
	if loaded := loadHooks(ctx, in, stack); loaded != nil {
		input.CallHooks = loaded
		input.StopHook = loaded
	}

	sess, err := session.New(ctx, input)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("build: %w", err)
	}

	return sess, cleanup, nil
}

func loadOpeningContext(ctx context.Context, in BuildInput, cfg registry.AgentTypeConfig) (string, []*loader.Skill) {
	if cfg.OmitProjectContext {
		return "", nil
	}

	openingContext := loadProjectInstructions(ctx, in, in.WorkDir)
	if in.MemoryStore != nil && in.Record.ProjectID != 0 {
		openingContext += sessionprompt.BuildMemoriesSection(ctx, in.MemoryStore, in.Record.ProjectID)
	}

	for _, skill := range in.ExtraSkills {
		in.Loader.RegisterSkill(skill)
	}

	return openingContext, in.ExtraSkills
}

func restoreTodos(raw string) (*todo.Service, error) {
	todos := todo.New()
	if raw == "" {
		return todos, nil
	}

	var items []*todo.Item
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("restore todo items: %w", err)
	}

	todos.Replace(items)

	return todos, nil
}

func buildRegistry(ctx context.Context, in BuildInput, todos *todo.Service) (*tool.Registry, *builtin.Stack, error) {
	rootID := in.Record.RootID
	if rootID == 0 {
		rootID = in.Record.ID
	}

	stack, err := builtin.BuildStack(ctx, builtin.StackConfig{
		ProjectID:       in.Record.ProjectID,
		SessionID:       in.Record.ID,
		RootSessionID:   rootID,
		WorkDir:         in.WorkDir,
		RepoRoot:        in.RepoRoot,
		Servers:         resolveMCPServers(ctx, in.MCPStore, in.Secrets, in.Record.ProjectID),
		Unified:         in.Config.UnifiedConfig,
		Loader:          in.Loader,
		Todo:            todos,
		TodoReplacement: &todoReplacement{memory: todos},
		FileReadTracker: &fileReadTracker{
			store:     in.Store,
			sessionID: in.Record.ID,
		},
		Processes: in.processes(),
		WaitGuard: in.WaitGuard,
		Resources: in.Resources,
		SentFiles: in.SentFiles,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("build tool stack: %w", err)
	}

	return stack.Registry, stack, nil
}

func filterRegistryForAgent(
	set *registry.Set,
	reg *tool.Registry,
	cfg registry.AgentTypeConfig,
	isFrame func(string) bool,
) *tool.Registry {
	return reg.Filter(set.FilterTools(reg.IDs(), cfg.Name, isFrame))
}

func imageAuthorizer(stack *builtin.Stack) session.ImageAuthorizer {
	var authorizer session.ImageAuthorizer
	if access := stack.Access(); access != nil {
		authorizer = access
	}

	return authorizer
}
