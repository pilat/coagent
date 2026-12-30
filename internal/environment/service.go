package environment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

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
	// PrepareBoxes must run before any agent starts; it ends the agents an earlier server left.
	PrepareBoxes(ctx context.Context) error
	// ListBoxes asks Docker for the boxes that exist; it starts, stops and creates nothing.
	ListBoxes(ctx context.Context) ([]BoxState, error)
	// CreateBox makes and checks a stopped box for a project that has none; it downloads a missing image.
	CreateBox(ctx context.Context, projectID int64, workDir string) error
	// ReplaceBox makes a project's box anew from the image for new boxes; the home volume stays.
	ReplaceBox(ctx context.Context, projectID int64, workDir string) error
	// RemoveBox removes a box with no agent inside; its volume goes too when withHome is set.
	RemoveBox(ctx context.Context, projectID int64, workDir string, withHome bool) error
	StartAgent(tree sessionwire.Tree, token string) Agent
}

type svc struct {
	cfg      *config.UnifiedConfig
	boxFiles map[string][]byte
	docker   docker
	mu       sync.Mutex
	boxes    map[int64]*box
}

// New uses configured roots, or defaults when cfg is nil, and keeps public runtime files.
// Neither the supplied map nor its contents are modified.
func New(cfg *config.UnifiedConfig, boxFiles map[string][]byte) Service {
	return &svc{
		cfg:      cfg,
		boxFiles: boxFiles,
		boxes:    make(map[int64]*box),
	}
}

// CheckFolder refuses a missing or non-directory path and follows directory symlinks.
func (*svc) CheckFolder(_ context.Context, workDir string) error {
	return checkFolder(workDir)
}

func checkFolder(workDir string) error {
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
