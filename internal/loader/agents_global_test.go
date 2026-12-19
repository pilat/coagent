package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoadAgentsMD_RendersGlobalProjectAndLocal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	workDir := filepath.Join(home, "project")
	require.NoError(t, os.MkdirAll(workDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "AGENTS.md"), []byte(" \nProject instructions.\n"), 0o600))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(workDir, "AGENTS.local.md"), []byte("\tLocal instructions.\r\n"), 0o600),
	)

	const projectAndLocal = "[project] ~/project/AGENTS.md\n\nProject instructions." +
		"\n\n[local] ~/project/AGENTS.local.md\n\nLocal instructions."

	for _, test := range []struct {
		name   string
		global sessionwire.SourceFile
		want   string
	}{
		{
			name: "global project local",
			global: sessionwire.SourceFile{
				Path:    filepath.Join(home, ".coagent", "AGENTS.md"),
				Content: []byte(" \tGlobal instructions.\r\n \t"),
			},
			want: "[global] ~/.coagent/AGENTS.md\n\nGlobal instructions.\n\n" + projectAndLocal,
		},
		{
			name: "whitespace global",
			global: sessionwire.SourceFile{
				Path:    filepath.Join(home, ".coagent", "AGENTS.md"),
				Content: []byte("\n \t\r\n"),
			},
			want: projectAndLocal,
		},
		{
			name: "global without path",
			global: sessionwire.SourceFile{
				Content: []byte("Global instructions."),
			},
			want: projectAndLocal,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := New().LoadAgentsMD(test.global, workDir)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
