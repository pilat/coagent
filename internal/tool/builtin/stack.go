package builtin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/lsp"
	"github.com/pilat/coagent/internal/mcp"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sandboxpolicy"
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
	access    *safefile.Access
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

	policy, err := sandboxPolicy(cfg)
	if err != nil {
		if cfg.Resources != nil {
			_ = cfg.Resources.Retire(cfg.SessionID)
		}

		return nil, fmt.Errorf("compile sandbox policy: %w", err)
	}

	resources, access, err := acquireToolAccess(cfg, policy)
	if err != nil {
		return nil, err
	}

	provider := resources.provider

	registry := tool.NewRegistry()
	lspMgr := lsp.NewManagerWithAccess(provider, access)

	webClient := registerCoreTools(
		registry,
		cfg.Tree.WorkDir,
		access,
		cfg.Loader,
		cfg.Todo,
		cfg.TodoReplacement,
		lspMgr,
		provider,
		directFileMutator{},
		cfg.Processes,
		cfg.FileReadTracker,
		cfg.WaitGuard,
	)

	registerSendFile(registry, cfg, access)

	mcpSvc, mcpSkills, frames := registerMCPTools(ctx, cfg, resources, registry, access)

	logger.Ctx(ctx).Named("tool.stack").Info("stack_started",
		zap.Int64("session_id", cfg.SessionID), zap.Int64("root_id", rootSessionID(cfg)))

	return &Stack{
		Registry:  registry,
		lspMgr:    lspMgr,
		mcpSvc:    mcpSvc,
		access:    access,
		mcpSkills: mcpSkills,
		resources: resources,
		web:       webClient,
		frames:    frames,
		sessionID: cfg.SessionID,
		provider:  provider,
		workDir:   cfg.Tree.WorkDir,
	}, nil
}

func stackProvider(cfg StackConfig) (shellenv.Provider, bool) {
	if cfg.Provider != nil {
		return cfg.Provider, false
	}

	return shellenv.New(), true
}

func acquireToolAccess(cfg StackConfig, policy sandboxpolicy.Policy) (*resourceLease, *safefile.Access, error) {
	var resources *resourceLease

	var err error
	if cfg.Resources != nil {
		resources, err = cfg.Resources.acquire(cfg, policy)
		if err != nil {
			return nil, nil, fmt.Errorf("acquire session tool resources: %w", err)
		}
	} else {
		resources = newResourceLease(cfg)
	}

	access, err := safefile.New(policy, cfg.Tree.WorkDir)
	if err != nil {
		if cfg.Resources != nil {
			_ = cfg.Resources.Retire(cfg.SessionID)
		}

		_ = resources.release()

		return nil, nil, fmt.Errorf("create filesystem access: %w", err)
	}

	return resources, access, nil
}

func registerMCPTools(
	ctx context.Context,
	cfg StackConfig,
	resources *resourceLease,
	registry *tool.Registry,
	access *safefile.Access,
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
			mcp.AttachmentSink(&mcpAttachmentSink{projectID: cfg.ProjectID, sessionID: cfg.SessionID, access: access}),
			profiles,
			mcpSearchOrder,
		)
		mcpSkills = offerMCPSkills(ctx, cfg.ProjectID, slices.Sorted(maps.Keys(cfg.Servers)), mcpSvc.Skills())
	}

	return mcpSvc, mcpSkills, frames
}

// Access returns the stack's rooted filesystem authority, or nil when the stack
// has none.
func (s *Stack) Access() *safefile.Access {
	if s == nil {
		return nil
	}

	return s.access
}

// Close releases activation-local tools and the session resource lease.
func (s *Stack) Close() error {
	s.closeOnce.Do(func() { s.closeErr = s.close() })
	return s.closeErr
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

	var err error
	if s.access != nil {
		err = errors.Join(err, s.access.Close())
	}

	if s.resources != nil {
		err = errors.Join(err, s.resources.release())
	}

	return err
}

// registerCoreTools registers the filesystem/shell/skill builtins. Registration
// order never reaches the wire — List() sorts by ID and that sorted membership
// is what feeds the LLM prompt-cache key.
func registerCoreTools(
	registry *tool.Registry,
	workDir string,
	access *safefile.Access,
	ldr *loader.Service,
	todoSvc *todo.Service,
	todoReplacement TodoReplacement,
	lspMgr lsp.Manager,
	provider shellenv.Provider,
	fileMutator fileMutator,
	processes *processsupervisor.Processes,
	tracker FileReadTracker,
	waitGuard *WaitGuard,
) *http.Client {
	registry.Register(newReadToolWithAccess(workDir, access, tracker))
	registry.Register(newWriteToolWithAccess(workDir, access, lspMgr, fileMutator, tracker))
	registry.Register(newEditToolWithAccess(workDir, access, lspMgr, fileMutator, tracker))
	registry.Register(newApplyPatchToolWithAccess(workDir, access, fileMutator, tracker))

	registry.Register(newLsTool(workDir, access))
	registry.Register(newGlobToolWithAccess(workDir, access))
	registry.Register(newGrepToolWithAccess(workDir, access))

	registry.Register(newBashToolWithAccess(
		workDir,
		provider,
		processes,
		access,
		waitGuard,
	))

	if processes != nil {
		registry.Register(newCancelProcessTool(processes))
	}

	registry.Register(newTailTool(workDir, access, processes))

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

// canonicalProjectRoot resolves the session's canonical project root: the
// policy's project identity and the file tools' read root.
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

func sandboxPolicy(cfg StackConfig) (sandboxpolicy.Policy, error) {
	if cfg.Tree.Sandbox == nil {
		return sandboxpolicy.Policy{}, errors.New(sessionwire.TreeSandboxRequired)
	}

	if !cfg.Tree.Sandbox.Enabled {
		return sandboxpolicy.Policy{}, nil
	}

	outputRoot, err := prepareProcessOutputRoot(cfg.ProjectID)
	if err != nil {
		return sandboxpolicy.Policy{}, err
	}

	tree := cfg.Tree
	tree.ProjectID = cfg.ProjectID

	compiled, err := sandboxpolicy.Compile(tree.PolicyRequest(outputRoot))
	if err != nil {
		return sandboxpolicy.Policy{}, fmt.Errorf("compile sandbox policy: %w", err)
	}

	return compiled, nil
}

func prepareProcessOutputRoot(projectID int64) (string, error) {
	if projectID <= 0 {
		return "", nil
	}

	root, err := coagenthome.ProcessProjectDir(projectID)
	if err != nil {
		return "", fmt.Errorf("resolve process output root: %w", err)
	}

	// Policy compilation requires the process-output directory to exist.
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("create process output root: %w", err)
	}

	return root, nil
}
