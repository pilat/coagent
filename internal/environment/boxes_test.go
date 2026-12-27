package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrepareBoxes_RenewsTheImageAndStopsWhatRuns(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	boxStarted(t, a)
	image := filepath.Join(f.home, ".coagent", "runtime", "coagent")
	require.NoError(t, os.Rename(image, image+".old"))
	require.NoError(t, New(nil).PrepareBoxes(t.Context()))
	boxDone(t, a)
	assert.FileExists(t, image)
	original, err := os.ReadFile("/proc/self/exe")
	require.NoError(t, err)
	current, err := os.ReadFile(image)
	require.NoError(t, err)
	assert.Equal(t, original, current)
	assert.NotZero(t, f.count(t, "stop"))
}

func TestPrepareBoxes_SurvivesAnUnreachableEngine(t *testing.T) {
	f := newBoxFixture(t)
	t.Setenv("PATH", t.TempDir())
	require.NoError(t, New(nil).PrepareBoxes(t.Context()))
	assert.FileExists(t, filepath.Join(f.home, ".coagent", "runtime", "coagent"))
}
