package builtin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
)

// A pipe must be rejected before opening; a missing target may become a regular file.
func rejectNonRegular(path string) error {
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", path)
	}

	return nil
}

func replaceFile(path string, content []byte, createParents bool) error {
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

// resolveTarget gives every spelling of an existing file one path, for its lock and its read record.
func resolveTarget(workDir, name string) string {
	return canonicalExistingPath(resolvePath(workDir, name))
}

// resolvePath expands a leading ~ and makes relative paths start at workDir.
func resolvePath(workDir, path string) string {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, _ := coagenthome.UserHome()
		if home != "" {
			path = filepath.Join(home, path[1:])
		}
	}

	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}

	return filepath.Join(workDir, path)
}
