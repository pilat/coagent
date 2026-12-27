package sessionbuild

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/registry"
)

func TestBuildPrompt_DescribesTheProjectBox(t *testing.T) {
	for _, kind := range []string{"directory", "file", "absent"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			workDir := t.TempDir()
			git := filepath.Join(workDir, ".git")
			switch kind {
			case "directory":
				require.NoError(t, os.Mkdir(git, 0o700))
			case "file":
				require.NoError(t, os.WriteFile(git, []byte("gitdir: /outside/main/.git\n"), 0o600))
			}
			in := BuildInput{Tree: testTree(workDir)}
			prompt := buildPrompt(in, registry.AgentTypeConfig{}, nil,
				modelFacts(in.Tree.Models, in.ModelID, "medium")).SystemPrompt()
			assert.Contains(t, prompt, boxPrompt)
			if kind == "directory" {
				assert.NotContains(t, prompt, partialRepositoryPrompt)
			} else {
				assert.Contains(t, prompt, partialRepositoryPrompt)
			}
		})
	}
}
