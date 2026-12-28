package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRenderSkill_NameLengthLimitAppliesToCopies(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, copied := range []bool{false, true} {
		for _, length := range []int{238, 239} {
			name := strings.Repeat("n", length)
			source := sessionwire.SourceFile{Name: name, Path: "/global/SKILL.md", Content: []byte("instructions")}
			if copied {
				source.Files = []sessionwire.SkillFile{{Path: "reference", Content: []byte("reference")}}
			}
			service := New()
			require.NoError(t, service.LoadSkills([]sessionwire.SourceFile{source}, 7, t.TempDir()))
			skill := service.GetSkill(name)
			require.NotNil(t, skill)
			_, err := RenderSkill(t.Context(), skill, "")
			if copied && length == 239 {
				require.ErrorContains(t, err, "file name too long")
			} else {
				require.NoError(t, err)
			}
		}
	}
}

func TestLoadProjectSources_LeavesOutOversizeDocuments(t *testing.T) {
	project := t.TempDir()
	for _, kind := range []string{"skills", "agents"} {
		folder := filepath.Join(project, ".coagent", kind)
		require.NoError(t, os.MkdirAll(folder, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "large.md"), make([]byte, 2<<20+1), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "good.md"), []byte("instructions"), 0o600))
	}
	service := New()
	require.NoError(t, service.LoadSkills(nil, 7, project))
	require.NoError(t, service.LoadSubagents(nil, project))
	require.Len(t, service.ListSkills(), 1)
	require.Len(t, service.ListSubagents(), 1)
	require.Equal(t, "good", service.ListSkills()[0].Name)
	require.Equal(t, "good", service.ListSubagents()[0].Name)
}
