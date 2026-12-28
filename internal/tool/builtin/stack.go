package builtin

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/lsp"
	"github.com/pilat/coagent/internal/mcp"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/shellenv"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

// StackConfig configures a session-scoped local tool stack.
type StackConfig struct {
	ProjectID       int64
	SessionID       int64
	RootSessionID   int64 // 0 = this session is its own root
	Tree            sessionwire.Tree
	Servers         map[string]mcp.ServerConfig // resolved MCP definitions; empty = no MCP
	Loader          *loader.Service
	Todo            *todo.Service
	TodoReplacement TodoReplacement
	FileReadTracker FileReadTracker
	WaitGuard       *WaitGuard
	Provider        shellenv.Provider            // optional injected provider; nil creates a stack-owned provider
	Resources       *Resources                   // optional session owner across activations
	Processes       *processsupervisor.Processes // session-bound process lifecycle; may be nil
	SentFiles       SentFileChecker
}

// Stack owns activation-local tools and leases session resources until Close.
type Stack struct {
	Registry  *tool.Registry
	lspMgr    lsp.Manager
	mcpSvc    mcp.Service // nil when no MCP servers configured
	mcpSkills []MCPSkill
	frames    browserFrameRule
	resources *resourceLease
	closeOnce sync.Once
	closeErr  error
	provider  shellenv.Provider
	workDir   string
	sessionID int64
	web       *http.Client
}

// BuildStack assembles the local tool registry: core builtins plus MCP tools.
func BuildStack(ctx context.Context, cfg StackConfig) (*Stack, error) {
	canonicalRoot, err := canonicalProjectRoot(cfg.Tree.WorkDir)
	if err != nil {
		if cfg.Resources != nil {
			_ = cfg.Resources.Retire(cfg.SessionID)
		}

		return nil, fmt.Errorf("resolve project root: %w", err)
	}

	cfg.Tree.WorkDir = canonicalRoot

	resources, err := acquireToolResources(cfg)
	if err != nil {
		return nil, err
	}

	provider := resources.provider

	registry := tool.NewRegistry()
	lspMgr := lsp.NewManager(provider)

	webClient := registerCoreTools(
		registry,
		cfg.Tree.WorkDir,
		cfg.Loader,
		cfg.Todo,
		cfg.TodoReplacement,
		lspMgr,
		provider,
		cfg.Processes,
		cfg.FileReadTracker,
		cfg.WaitGuard,
	)

	registerSendFile(registry, cfg)

	mcpSvc, mcpSkills, frames := registerMCPTools(ctx, cfg, resources, registry)

	logger.Ctx(ctx).Named("tool.stack").Info("stack_started",
		zap.Int64("session_id", cfg.SessionID), zap.Int64("root_id", rootSessionID(cfg)))

	return &Stack{
		Registry:  registry,
		lspMgr:    lspMgr,
		mcpSvc:    mcpSvc,
		mcpSkills: mcpSkills,
		resources: resources,
		web:       webClient,
		frames:    frames,
		sessionID: cfg.SessionID,
		provider:  provider,
		workDir:   cfg.Tree.WorkDir,
	}, nil
}

// Close releases activation-local tools and the session resource lease.
func (s *Stack) Close() error {
	s.closeOnce.Do(func() { s.closeErr = s.close() })
	return s.closeErr
}

func stackProvider(cfg StackConfig) (shellenv.Provider, bool) {
	if cfg.Provider != nil {
		return cfg.Provider, false
	}

	return shellenv.New(), true
}

func acquireToolResources(cfg StackConfig) (*resourceLease, error) {
	if cfg.Resources == nil {
		return newResourceLease(cfg), nil
	}

	resources, err := cfg.Resources.acquire(cfg)
	if err != nil {
		return nil, fmt.Errorf("acquire session tool resources: %w", err)
	}

	return resources, nil
}

func registerMCPTools(
	ctx context.Context,
	cfg StackConfig,
	resources *resourceLease,
	registry *tool.Registry,
) (mcp.Service, []MCPSkill, browserFrameRule) {
	// A broken MCP server must not block sessions using the builtin tools.
	mcpSvc, err := resources.acquireMCP(ctx, cfg)
	if err != nil {
		logger.Ctx(ctx).Warn("mcp_acquire_failed", zap.Error(err))
	}

	frames := browserFrameRule{}
	var mcpSkills []MCPSkill
	var profiles map[string]mcp.Profile

	if cfg.Tree.Browser.MCPServer != "" {
		frames.serverName = cfg.Tree.Browser.MCPServer
		profiles = map[string]mcp.Profile{frames.serverName: browserProfile{}}
	}

	if mcpSvc != nil {
		mcpSvc.RegisterTools(
			registry,
			mcp.AttachmentSink(&mcpAttachmentSink{projectID: cfg.ProjectID, sessionID: cfg.SessionID}),
			profiles,
			mcpSearchOrder,
		)
		mcpSkills = offerMCPSkills(ctx, cfg.ProjectID, slices.Sorted(maps.Keys(cfg.Servers)), mcpSvc.Skills())
	}

	return mcpSvc, mcpSkills, frames
}

func (s *Stack) close() error {
	logger.Named("tool.stack").Info("stack_stopped",
		zap.Int64("session_id", s.sessionID))

	if s.web != nil {
		s.web.CloseIdleConnections()
	}

	if s.lspMgr != nil {
		s.lspMgr.Close()
	}

	if s.resources != nil {
		return s.resources.release()
	}

	return nil
}

// Registration order never reaches the wire: List sorts by ID for the prompt-cache key.
func registerCoreTools(
	registry *tool.Registry,
	workDir string,
	ldr *loader.Service,
	todoSvc *todo.Service,
	todoReplacement TodoReplacement,
	lspMgr lsp.Manager,
	provider shellenv.Provider,
	processes *processsupervisor.Processes,
	tracker FileReadTracker,
	waitGuard *WaitGuard,
) *http.Client {
	registry.Register(newReadTool(workDir, tracker))
	registry.Register(newWriteTool(workDir, lspMgr, tracker))
	registry.Register(newEditTool(workDir, lspMgr, tracker))
	registry.Register(newApplyPatchTool(workDir, tracker))

	registry.Register(newLsTool(workDir))
	registry.Register(newGlobTool(workDir))
	registry.Register(newGrepTool(workDir))

	registry.Register(newBashTool(
		workDir,
		provider,
		processes,
		waitGuard,
	))

	if processes != nil {
		registry.Register(newCancelProcessTool(processes))
	}

	registry.Register(newTailTool(workDir, processes))

	fetch := newWebFetchTool()
	registry.Register(fetch)

	registry.Register(NewSkillTool(ldr))
	registry.Register(newTodoReadTool(todoSvc))
	registry.Register(newTodoWriteTool(todoSvc, todoReplacement))

	registry.Register(NewBatchTool(registry))

	registry.Register(newLspTool(workDir, lspMgr))

	return fetch.client
}

func rootSessionID(cfg StackConfig) int64 {
	if cfg.RootSessionID != 0 {
		return cfg.RootSessionID
	}

	return cfg.SessionID
}

// canonicalProjectRoot resolves the folder every tool of the session works in.
func canonicalProjectRoot(workDir string) (string, error) {
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return "", fmt.Errorf("resolve work dir: %w", err)
	}

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("canonicalize %q: %w", abs, err)
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("stat %q: %w", resolved, err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("project %q is not a directory", workDir)
	}

	return resolved, nil
}
