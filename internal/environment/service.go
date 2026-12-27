package environment

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ Service = (*svc)(nil)

// Service creates and checks the environments session trees work in.
type Service interface {
	// CheckFolder follows symlinks and wraps ErrFolderMissing or ErrNotFolder;
	// other errors wrap the filesystem cause once, for callers with their own refusal text.
	CheckFolder(ctx context.Context, workDir string) error
	CreateProject(ctx context.Context, name string) (Environment, error)
	CreateTemporaryProject(ctx context.Context, name string) (Environment, error)
	StartAgent(tree sessionwire.Tree, token string) Agent
	Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error)
}

type svc struct {
	cfg *config.UnifiedConfig
}

// New uses the configured roots, or their defaults when cfg is nil.
func New(cfg *config.UnifiedConfig) Service {
	return &svc{
		cfg: cfg,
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
