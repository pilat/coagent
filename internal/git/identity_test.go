package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGlobalIdentity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	client := New()
	identity, err := client.GlobalIdentity(t.Context())
	require.NoError(t, err)
	assert.Empty(t, identity)
	for _, settings := range []struct {
		name    string
		content string
	}{
		{name: "set", content: "[user]\nname = Operator\nemail = operator@example.com\n"},
		{name: "included", content: "[include]\npath = identity.conf\n"},
	} {
		t.Run(settings.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(filepath.Join(home, "identity.conf"),
				[]byte("[user]\nname = Operator\nemail = operator@example.com\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(settings.content), 0o600))
			repo := t.TempDir()
			cmd := exec.Command("git", "init", "--quiet", repo)
			require.NoError(t, cmd.Run())
			require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "config"),
				[]byte("[user]\nname = Project\nemail = project@example.com\n"), 0o600))
			t.Chdir(repo)
			identity, err := client.GlobalIdentity(t.Context())
			require.NoError(t, err)
			assert.Equal(t, Identity{Name: "Operator", Email: "operator@example.com"}, identity)
		})
	}
}
