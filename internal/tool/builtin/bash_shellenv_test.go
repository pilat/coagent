//go:build linux

package builtin

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/shellenv"
	"github.com/pilat/coagent/internal/tool"
)

// The rc file keys off the working directory, the way mise and direnv do.
func TestBashTool_ShellEnvActivation(t *testing.T) {
	bash, err := exec.LookPath("bash")
	require.NoError(t, err)

	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(". ~/.bashrc\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".bashrc"), []byte(`
[ -f ./marker ] && export COAGENT_MARKER="$(cat ./marker)"
from_function() { printf 'function '; }
alias from_alias="printf alias"
`), 0o600))

	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("SHELL", bash)

	provider := shellenv.New()
	t.Cleanup(func() { _ = provider.Close() })

	wd := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(wd, "marker"), []byte("PINNED"), 0o600))
	params, err := json.Marshal(bashParams{Command: "printf '%s ' \"$COAGENT_MARKER\"; from_function\nfrom_alias"})
	require.NoError(t, err)

	service, _ := newTestProcessService(t)
	for name, impl := range map[string]*bashTool{
		"supervised": newBashToolWithAccess(wd, provider, service.Processes, nil, nil),
		"direct":     newBashToolWithAccess(wd, provider, nil, nil, nil),
	} {
		t.Run(name, func(t *testing.T) {
			res, err := impl.Execute(tool.WithCallID(t.Context(), "call_test"), params)
			require.NoError(t, err)
			assert.Equal(t, "PINNED function alias", res.Output, "bash tool must see the per-cwd activated env")
		})
	}
}
