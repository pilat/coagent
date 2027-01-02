package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxSSH(t *testing.T) {
	t.Parallel()

	cfg, err := ParseAndResolve([]byte("box:\n  ssh: [nas, build_1, git.example.org, 192.0.2.7]\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"nas", "build_1", "git.example.org", "192.0.2.7"}, cfg.Box.SSH)
	for _, name := range []string{`""`, "-oProxyCommand=x", `"*"`, "deploy@nas", "nas:22", `"a b"`, `"a\nb"`, "ssh://nas", "$x", "a;b", `"!nas"`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndResolve([]byte("box:\n  ssh: ["+name+"]\n"), nil)
			require.ErrorContains(t, err, "box.ssh", name)
		})
	}
}
