package builtin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestBuildStack_RequiresExplicitSandbox(t *testing.T) {
	t.Parallel()
	stack, err := BuildStack(t.Context(), StackConfig{
		Tree: sessionwire.Tree{WorkDir: t.TempDir()},
	})
	require.EqualError(t, err, "compile sandbox policy: tree sandbox is required")
	assert.Nil(t, stack)
}
