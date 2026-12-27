package projectpath

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

func TestIsWorktreePath(t *testing.T) {
	t.Parallel()

	root := "/wt"
	for _, tc := range []struct {
		name string
		dir  string
		want bool
	}{
		{"worktree", "/wt/repo-0a1b2c3d/fix", true},
		{"direct child", filepath.Join(root, "repo"), false},
		{"deeper path", filepath.Join(root, "repo", "fix", "subdir"), false},
		{"look-alike outside root", "/wt-other/repo/fix", false},
		{"root itself", root, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsWorktreePath(root, tc.dir))
		})
	}
}

func TestResolveWorktreesRoot_Default(t *testing.T) {
	t.Setenv("HOME", "/fake/home")

	assert.Equal(t,
		filepath.Join("/fake/home", coagenthome.DirName, coagenthome.WorktreesDirName),
		ResolveWorktreesRoot(nil))
}

func TestResolveWorktreesRoot_ConfigOverride(t *testing.T) {
	assert.Equal(t, "/custom/wt",
		ResolveWorktreesRoot(&config.UnifiedConfig{WorktreesRoot: "/custom/wt"}))
}
