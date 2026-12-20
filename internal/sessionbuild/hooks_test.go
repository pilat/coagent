package sessionbuild

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestLoadHooksWithoutSettingsReturnsNil(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	workDir := t.TempDir()
	stack, err := builtin.BuildStack(t.Context(), builtin.StackConfig{Tree: testTree(workDir)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })
	in := BuildInput{
		Record: &sessionwire.SessionRecord{ID: 42},
		Tree:   testTree(workDir),
	}
	assert.Nil(t, loadHooks(t.Context(), in, stack))
}
