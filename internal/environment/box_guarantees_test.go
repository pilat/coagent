package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_TheTokenIsInNoDockerCall(t *testing.T) {
	f := newBoxFixture(t)
	script := "sleep 300 # private-tree-token"
	token := "sh:" + script
	f.marker(t, "forbidden-token", token)
	a := f.start(t, script)
	boxStarted(t, a)
	a.Kill()
	boxDone(t, a)
	calls, err := os.ReadFile(filepath.Join(f.state, "calls"))
	require.NoError(t, err)
	assert.NotContains(t, string(calls), token)
	checks, err := os.ReadFile(filepath.Join(f.state, "environment-checks"))
	require.NoError(t, err)
	checked := 0
	for line := range strings.Lines(string(checks)) {
		if !strings.HasSuffix(line, "\n") {
			break
		}

		var result struct{ Checked, Exposed bool }
		require.NoError(t, json.Unmarshal([]byte(line), &result))
		assert.False(t, result.Exposed, "a Docker client received its token in the environment")
		if result.Checked {
			checked++
		}
	}
	assert.Positive(t, checked)
	assert.Equal(t, strings.Count(string(calls), "\n"), strings.Count(string(checks), "\n"))
}

func TestBox_StaleOnlyAfterAReplacement(t *testing.T) {
	for _, change := range []string{"contents", "missing", "replacement"} {
		t.Run(change, func(t *testing.T) {
			f := newBoxFixture(t)
			a := f.start(t, "sleep 300")
			boxStarted(t, a)
			if change == "contents" {
				require.NoError(t, os.WriteFile(filepath.Join(f.folder, "changed"), []byte("new"), 0o600))
			} else {
				require.NoError(t, os.Rename(f.folder, f.folder+".old"))
				if change == "replacement" {
					require.NoError(t, os.Mkdir(f.folder, 0o700))
				}
			}
			assert.Equal(t, change == "replacement", a.Stale())
		})
	}
}
