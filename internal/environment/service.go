package environment

import (
	"context"
	"errors"
	"fmt"
	"os"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/worktree"
)

var _ Service = (*svc)(nil)

// Service creates and checks the environments session trees work in.
type Service interface {
	// CheckFolder follows symlinks and wraps ErrFolderMissing or ErrNotFolder;
	// other errors wrap the filesystem cause once, for callers with their own refusal text.
	CheckFolder(ctx context.Context, workDir string) error
	CreateProject(ctx context.Context, name string) (Environment, error)
	CreateTemporaryProject(ctx context.Context, name string) (Environment, error)
	ForkWorktree(ctx context.Context, sourceDir, name string, noExecution bool) (Environment, error)
	StartAgent(transport connect.Transport, token string) *Agent
	Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error)
}

type svc struct {
	cfg     *config.UnifiedConfig
	program AgentProgram
}

// New uses the configured roots, or their defaults when cfg is nil.
func New(cfg *config.UnifiedConfig, program AgentProgram) Service {
	return &svc{
		cfg:     cfg,
		program: program,
	}
}

// CheckFolder refuses a missing or non-directory path and follows directory symlinks.
func (*svc) CheckFolder(_ context.Context, workDir string) error {
	info, err := os.Stat(workDir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("directory %q %w", workDir, ErrFolderMissing)
	}

	if err != nil {
		return fmt.Errorf("inspect directory %q: %w", workDir, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%q %w", workDir, ErrNotFolder)
	}

	return nil
}

// ForkWorktree forks the remote default and retains rollback for a failed root creation.
func (s *svc) ForkWorktree(ctx context.Context, sourceDir, name string, noExecution bool) (Environment, error) {
	created, err := worktree.Create(ctx, s.cfg, sourceDir, name, noExecution)
	if err != nil {
		return Environment{}, err //nolint:wrapcheck // worktree words the refusal the caller shows.
	}

	return Environment{
		WorkDir:  created.Path,
		Name:     created.DisplayName,
		repoRoot: created.RepoRoot,
		remove:   created.Remove,
	}, nil
}
