package worktree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/git"
)

// repoHashLen separates repositories with the same basename.
const repoHashLen = 8

// WorktreePath places each branch two levels below root in a repository-specific namespace.
// Repositories with the same basename remain separate.
func WorktreePath(root, repoRoot, name string) string {
	return filepath.Join(root, RepoNamespace(repoRoot), name)
}

// RepoNamespace returns the stable display and filesystem namespace for a repository.
func RepoNamespace(repoRoot string) string {
	clean := repoRoot
	if abs, err := filepath.Abs(repoRoot); err == nil {
		clean = abs
	}

	// Git reports canonical paths; aliases must share the same namespace.
	clean = git.CanonicalPath(clean)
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

// ValidateNoOverlap rejects equal or nested paths.
func ValidateNoOverlap(left, right string) error {
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return errors.New("paths must not be empty")
	}

	leftClean := git.CanonicalPath(left)

	rightClean := git.CanonicalPath(right)
	if leftClean == rightClean || isNested(leftClean, rightClean) || isNested(rightClean, leftClean) {
		return fmt.Errorf("paths overlap: %q and %q", left, right)
	}

	return nil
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

// isNested reports whether child lies inside parent. filepath.Clean("/") is
// "/", which a plain prefix-scan would not report as a parent.
func isNested(parent, child string) bool {
	if parent == string(filepath.Separator) {
		return true
	}

	return strings.HasPrefix(child, parent+string(filepath.Separator))
}
