package projectpath

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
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
	// repoHashLen keeps the per-repo namespace segment short while still
	// separating same-basename repositories (e.g. two "api" clones).
	repoHashLen = 8
)

// RequireDirectory refuses paths that cannot be used as an existing directory.
func RequireDirectory(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("directory %q does not exist", dir)
	}

	if err != nil {
		return fmt.Errorf("inspect directory %q: %w", dir, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", dir)
	}

	return nil
}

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

// WorktreePath is the absolute directory a worktree named name gets under root
// for the repository rooted at repoRoot. The per-repo segment is
// <basename>-<hash(repoRoot)>, so two repositories sharing a basename never
// collide and the layout is always at least two levels below root.
func WorktreePath(root, repoRoot, name string) string {
	return filepath.Join(root, RepoNamespace(repoRoot), name)
}

// IsWorktreePath reports whether dir is exactly two levels below root,
// matching WorktreePath's namespace/name layout without inspecting the filesystem.
func IsWorktreePath(root, dir string) bool {
	root = filepath.Clean(root)
	parent := filepath.Dir(dir)

	return parent != root && filepath.Dir(parent) == root
}

// RepoNamespace returns the stable display and filesystem namespace for a repository.
func RepoNamespace(repoRoot string) string {
	clean := repoRoot
	if abs, err := filepath.Abs(repoRoot); err == nil {
		clean = abs
	}

	// Git reports canonical paths; aliases must share the same namespace.
	clean = canonicalPath(clean)
	sum := sha256.Sum256([]byte(clean))

	return filepath.Base(clean) + "-" + hex.EncodeToString(sum[:])[:repoHashLen]
}

// RepoDisplayName fits "<basename>-<hash>" into limit runes, keeping the hash
// suffix: truncated basenames of different repositories stay distinguishable.
func RepoDisplayName(repoRoot string, limit int) string {
	if limit <= 0 {
		return ""
	}

	namespace := RepoNamespace(repoRoot)
	base, hash := namespace[:len(namespace)-repoHashLen-1], namespace[len(namespace)-repoHashLen:]

	base = truncateRunes(base, limit-repoHashLen-1)
	if base == "" {
		return hash
	}

	return base + "-" + hash
}

func truncateRunes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}

	if utf8.RuneCountInString(s) <= limit {
		return s
	}

	return string([]rune(s)[:limit])
}

// ValidateNoOverlap rejects equal or nested paths.
func ValidateNoOverlap(left, right string) error {
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return errors.New("paths must not be empty")
	}

	leftClean := canonicalPath(left)

	rightClean := canonicalPath(right)
	if leftClean == rightClean || isNested(leftClean, rightClean) || isNested(rightClean, leftClean) {
		return fmt.Errorf("paths overlap: %q and %q", left, right)
	}

	return nil
}

// isNested reports whether child lies inside parent. filepath.Clean("/") is
// "/", which a plain prefix-scan would not report as a parent.
func isNested(parent, child string) bool {
	if parent == string(filepath.Separator) {
		return true
	}

	return strings.HasPrefix(child, parent+string(filepath.Separator))
}

// canonicalPath resolves symlinks along the deepest existing prefix of p, so
// not-yet-materialized roots still compare against their real targets.
func canonicalPath(p string) string {
	p = filepath.Clean(p)
	suffix := ""

	for {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(resolved, suffix)
		}

		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, suffix)
		}

		suffix = filepath.Join(filepath.Base(p), suffix)
		p = parent
	}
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
