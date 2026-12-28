package sessionwire

import (
	"fmt"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type trackingSourceFS struct {
	fs.FS
	opened map[string]bool
}

func TestReadSkillFiles_StopsAtTheSourceBudget(t *testing.T) {
	files := fstest.MapFS{}
	for index := range 13 {
		files[fmt.Sprintf("skill-%02d.md", index)] = &fstest.MapFile{Data: make([]byte, maxSourceFileBytes)}
	}
	tracked := trackingSourceFS{FS: files, opened: make(map[string]bool)}
	got, err := ReadSkillFiles(tracked, ".")
	require.ErrorContains(t, err, "sources exceed 16 MB")
	assert.Len(t, got, 7)
	assert.Equal(t, "skill-00", got[0].Name)
	require.ErrorContains(t, err, `"skill-07.md" and what follows it`)
	for index := 8; index < 13; index++ {
		name := fmt.Sprintf("skill-%02d.md", index)
		assert.False(t, tracked.opened[name], "reading must stop before %s", name)
	}
}

func TestLimitSources_PreservesTextsAndBothScopePriorities(t *testing.T) {
	content := make([]byte, maxSourceFileBytes)
	sources := Sources{
		Context: SourceFile{Content: content}, HookSettings: SourceFile{Content: content},
		Skills: []SourceFile{
			{Path: "market-skill", Plugin: "plug", Content: content},
			{Path: "global-skill", Content: content},
		},
		Subagents: []SourceFile{{Path: "market-agent", Plugin: "plug", Content: content}},
	}
	for index := range 5 {
		sources.Subagents = append(sources.Subagents, SourceFile{Path: fmt.Sprint(index), Content: content})
	}
	assert.Equal(t, []string{"market-skill", "market-agent", "global-skill"}, LimitSources(&sources))
	assert.Empty(t, sources.Skills)
	assert.Len(t, sources.Subagents, 5)
	assert.Equal(t, content, sources.Context.Content)
	assert.Equal(t, content, sources.HookSettings.Content)
}

func TestLimitSources_FilesNeverDisplaceTexts(t *testing.T) {
	content := make([]byte, maxSourceFileBytes)
	var sources Sources
	for index := range 7 {
		sources.Skills = append(sources.Skills, SourceFile{
			Path: fmt.Sprint(index), Content: content,
			Files: []SkillFile{{Path: "reference", Content: content}},
		})
	}
	assert.Empty(t, LimitSources(&sources))
	require.Len(t, sources.Skills, 7)
	for _, source := range sources.Skills {
		assert.Equal(t, content, source.Content)
	}
	assert.Empty(t, sources.Skills[0].Files)
}

func (s trackingSourceFS) Open(name string) (fs.File, error) {
	s.opened[name] = true
	return s.FS.Open(name)
}
