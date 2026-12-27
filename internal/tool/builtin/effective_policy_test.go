package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestEffectivePolicy_IsTheStacksPolicy(t *testing.T) {
	for _, name := range []string{"plain", "worktree", "neighbor"} {
		t.Run(name, func(t *testing.T) {
			fixture := newPolicyBytesFixture(t, name)
			missing := filepath.Join(fixture.home, "not-created", "cache")
			fixture.section.Rules = append(fixture.section.Rules, sandboxpolicy.Rule{
				Allow: missing,
				Mode:  sandboxpolicy.ModeReadWrite,
			})
			tree := configuredStackTree(t, fixture.project, fixture.repo,
				&config.UnifiedConfig{Sandbox: fixture.section})
			tree.ProjectID = 7
			policy, err := EffectivePolicy(tree)
			require.NoError(t, err)
			stack := compilePolicyBytesFixture(t, fixture)
			assert.Equal(t, stack.Digest, policy.Digest)
			_, err = os.Stat(missing)
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
	t.Run("disabled does not touch the directory", func(t *testing.T) {
		policy, err := EffectivePolicy(disabledStackTree(filepath.Join(t.TempDir(), "missing")))
		require.NoError(t, err)
		assert.Empty(t, policy.Entries)
	})
}

func TestEffectivePolicy_RefusesATreeWithoutAWorkDirectory(t *testing.T) {
	t.Parallel()
	for _, tree := range []sessionwire.Tree{
		{},
		{Sandbox: &sessionwire.Sandbox{}},
		{Sandbox: &sessionwire.Sandbox{Enabled: true}},
		{WorkDir: t.TempDir()},
	} {
		_, err := EffectivePolicy(tree)
		require.Error(t, err)
	}
}
