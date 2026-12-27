package builtin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

var _ fileMutator = directFileMutator{}

// fileMutator replaces file content and optionally creates missing parents.
type fileMutator interface {
	WriteFile(ctx context.Context, path string, content []byte, createParents bool) error
}

type directFileMutator struct{}

func (directFileMutator) WriteFile(
	_ context.Context,
	path string,
	content []byte,
	createParents bool,
) error {
	if createParents {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create parent directories: %w", err)
		}
	}

	if err := rejectNonRegular(path); err != nil {
		return err
	}

	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}
