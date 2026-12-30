package environment

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDockerFixture_RefusesTheUnusedBoxListingFormat(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	out, err := exec.CommandContext(t.Context(), "docker", "ps", "--all",
		"--format", `{{.State}} {{.Label "coagent.shape"}}`).CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "unsupported fixture ps format")
}

func TestPrepareBoxes_OrphanRemovalUsesTheContainerID(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	id := f.box.containerID
	require.NotEqual(t, f.box.name, id)
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	removed := f.calls(t, "rm")
	require.Len(t, removed, 1)
	assert.Equal(t, [][]string{{"rm", "--force", id}}, removed)
	assert.NotContains(t, removed[0], f.box.name)
}
