//go:build integration && linux

package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxEngine_MakesReplacesAndRemovesABox(t *testing.T) {
	f := newEngineFixture(t)
	projectFile := filepath.Join(f.folder, "operator-file")
	require.NoError(t, os.WriteFile(projectFile, []byte("keep"), 0o600))
	checkProject := func() {
		t.Helper()
		data, err := os.ReadFile(projectFile)
		require.NoError(t, err)
		assert.Equal(t, "keep", string(data))
	}
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
	checkProject()
	first := f.start(t, "sleep 300")
	f.shell(t, "touch \"$HOME/installed\"")
	first.Kill()
	engineDone(t, first)
	require.NoError(t, f.service.ReplaceBox(t.Context(), 7, f.folder))
	assert.Equal(t, "false", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.name))
	checkProject()
	second := f.start(t, "sleep 300")
	assert.Equal(t, "kept", f.shell(t, "test -f \"$HOME/installed\" && echo kept"))
	second.Kill()
	engineDone(t, second)
	require.NoError(t, f.service.RemoveBox(t.Context(), 7, f.folder, true))
	assert.Empty(t, f.docker(t, "ps", "--all", "--quiet", "--filter", boxHomeFilter(f.box.home)))
	assert.Empty(t, f.docker(t, "volume", "ls", "--quiet", "--filter", boxHomeFilter(f.box.home)))
	checkProject()
	third := f.start(t, "sleep 300")
	assert.Equal(t, "gone", f.shell(t, "test ! -e \"$HOME/installed\" && echo gone"))
	checkProject()
	third.Kill()
	engineDone(t, third)
}
