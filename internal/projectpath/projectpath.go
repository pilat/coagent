package projectpath

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

const (
	defaultRoot          = "~/" + coagenthome.DirName + "/" + coagenthome.ProjectsDirName
	defaultWorktreesRoot = "~/" + coagenthome.DirName + "/" + coagenthome.WorktreesDirName
	maxProjectNameRunes  = 64
	// TemporaryDirName holds temporary projects under the projects root; the dot keeps
	// it from colliding with a sanitized project name or listing as a direct child.
	TemporaryDirName = ".temporary"
)

func ResolveRoot(unified *config.UnifiedConfig) string {
	root := defaultRoot
	if unified != nil && strings.TrimSpace(unified.ProjectsRoot) != "" {
		root = strings.TrimSpace(unified.ProjectsRoot)
	}

	return resolveRoot(root)
}

// ResolveTemporaryRoot is the directory whose direct children are temporary projects.
func ResolveTemporaryRoot(unified *config.UnifiedConfig) string {
	return filepath.Join(ResolveRoot(unified), TemporaryDirName)
}

// IsTemporaryPath reports whether dir is a direct child of the temporary root.
func IsTemporaryPath(temporaryRoot, dir string) bool {
	return filepath.Dir(filepath.Clean(dir)) == filepath.Clean(temporaryRoot)
}

// ResolveWorktreesRoot resolves the root under which /gwt materializes worktrees,
// defaulting to ~/.coagent/worktrees. It is deliberately distinct from the
// projects root so worktree projects never land as direct children of it and thus
// never surface in the /new picker.
func ResolveWorktreesRoot(unified *config.UnifiedConfig) string {
	root := defaultWorktreesRoot
	if unified != nil && strings.TrimSpace(unified.WorktreesRoot) != "" {
		root = strings.TrimSpace(unified.WorktreesRoot)
	}

	return resolveRoot(root)
}

// IsWorktreePath reports whether dir is exactly two levels below root,
// matching the namespace/name layout without inspecting the filesystem.
func IsWorktreePath(root, dir string) bool {
	root = filepath.Clean(root)
	parent := filepath.Dir(dir)

	return parent != root && filepath.Dir(parent) == root
}

func resolveRoot(root string) string {
	if strings.HasPrefix(root, "~/") {
		if home, err := coagenthome.UserHome(); err == nil {
			root = filepath.Join(home, root[2:])
		}
	}

	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}

	return filepath.Clean(root)
}

func SanitizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)

	if name == "" {
		return "", errors.New("project name is empty")
	}

	if strings.ContainsAny(name, "/\\:\x00") {
		return "", errors.New(`project name must not contain "/", "\", ":", or a NUL byte`)
	}

	if strings.HasPrefix(name, ".") {
		return "", errors.New(`project name must not start with "."`)
	}

	if utf8.RuneCountInString(name) > maxProjectNameRunes {
		return "", fmt.Errorf("project name must be at most %d characters", maxProjectNameRunes)
	}

	return name, nil
}
