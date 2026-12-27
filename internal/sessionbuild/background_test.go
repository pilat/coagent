package sessionbuild

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildInput_WithoutSupervisorHasNoProcessView(t *testing.T) {
	t.Parallel()
	in := BuildInput{}
	assert.Nil(t, in.processes())
	running, err := in.runningProcesses(t.Context())
	require.NoError(t, err)
	assert.Empty(t, running)
}
