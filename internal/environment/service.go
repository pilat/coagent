package environment

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	// CreateBox makes and checks a stopped box where there is none; it downloads a missing image.
	CreateBox(ctx context.Context, ref BoxRef) error
	// ReplaceBox makes a box anew from its image; the home volume stays.
	ReplaceBox(ctx context.Context, ref BoxRef) error
	// StopBox stops the container of a box with nothing inside, if it still runs.
	StopBox(ctx context.Context, ref BoxRef) error
	// RemoveBox removes a box with no agent inside. withHome also removes the project's home volume, and is refused
	// while the project has another box.
	RemoveBox(ctx context.Context, ref BoxRef, withHome bool) error
	StartAgent(tree sessionwire.Tree, token string) Agent
	// RunCommand returns the script's status after its marked processes are gone; entry failures are errors.
	// The writers receive unmasked output from separate goroutines.
	RunCommand(
		ctx context.Context,
		tree sessionwire.Tree,
		token string,
		command Command,
		stdout, stderr io.Writer,
	) (int, error)
}

type svc struct {
	cfg      *config.UnifiedConfig
	boxFiles map[string][]byte
	docker   docker
	mu       sync.Mutex
	boxes    map[boxKey]*box
}

// New uses configured roots, or defaults when cfg is nil, and keeps public runtime files.
// Neither the supplied map nor its contents are modified.
func New(cfg *config.UnifiedConfig, boxFiles map[string][]byte) Service {
	return &svc{
		cfg:      cfg,
		boxFiles: boxFiles,
		boxes:    make(map[boxKey]*box),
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
