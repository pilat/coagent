package loader

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRenderSkill_StoresTheSkillsFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	source := folderSkillSource("Run scripts/run.sh for $ARGUMENTS.", "#!/bin/sh\necho reference\n")
	source.Skipped = []string{".env (hidden)", "link<&> (a link or not a regular file)"}
	skill := loadFolderSkill(t, source)
	envelope, err := RenderSkill(t.Context(), skill, "the change")
	require.NoError(t, err)
	require.NotNil(t, skill.Folder)
	process := filepath.Join(home, coagenthome.DirName, coagenthome.ProcessesDirName, "project-7")
	assert.Equal(t, filepath.Join(process, coagenthome.SkillFilesDirName), filepath.Dir(skill.Folder.Dir))
	assert.True(t, filepath.IsAbs(skill.Folder.Dir))
	assert.Equal(t, fmt.Sprintf("<skill>\n<name>walk</name>\n<description>Run the reference</description>\n"+
		"<folder>\nThe skill's files are in %s. Relative paths in the text below start there.\n"+
		"Not copied there:\n.env (hidden)\nlink&lt;&amp;&gt; (a link or not a regular file)\n</folder>\n"+
		"---\nRun scripts/run.sh for the change.\n</skill>", html.EscapeString(skill.Folder.Dir)), envelope)
	for _, file := range append(source.Files, sessionwire.SkillFile{
		Path: sessionwire.SkillFileName, Content: source.Content,
	}) {
		path := filepath.Join(skill.Folder.Dir, filepath.FromSlash(file.Path))
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, file.Content, got)
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o500), info.Mode().Perm(), path)
	}
}

func TestRenderSkill_AChangedSkillGetsItsOwnFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first := folderSkillSource("Run scripts/run.sh.", "#!/bin/sh\necho original\n")
	original := loadFolderSkill(t, first)
	_, err := RenderSkill(t.Context(), original, "")
	require.NoError(t, err)
	for _, test := range []struct {
		name   string
		source sessionwire.SourceFile
	}{
		{name: "only text changed", source: folderSkillSource("Read and run scripts/run.sh.", "#!/bin/sh\necho original\n")},
		{name: "only script changed", source: folderSkillSource("Run scripts/run.sh.", "#!/bin/sh\necho changed\n")},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := loadFolderSkill(t, test.source)
			_, err := RenderSkill(t.Context(), changed, "")
			require.NoError(t, err)
			require.NotNil(t, changed.Folder)
			assert.NotEqual(t, original.Folder.Dir, changed.Folder.Dir)
			for _, file := range append(first.Files, sessionwire.SkillFile{
				Path: sessionwire.SkillFileName, Content: first.Content,
			}) {
				got, err := os.ReadFile(filepath.Join(original.Folder.Dir, file.Path))
				require.NoError(t, err)
				assert.Equal(t, file.Content, got, "original files must survive another version")
			}
		})
	}
	unchanged := loadFolderSkill(t, first)
	assert.Equal(t, original.Folder.Dir, unchanged.Folder.Dir)
}

func TestRenderSkill_RestoresAChangedCopy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	source := folderSkillSource("Run scripts/run.sh.", "#!/bin/sh\necho original\n")
	skill := loadFolderSkill(t, source)
	_, err := RenderSkill(t.Context(), skill, "")
	require.NoError(t, err)
	paths := []sessionwire.SkillFile{
		source.Files[0],
		{Path: sessionwire.SkillFileName, Content: source.Content},
	}
	for _, file := range paths {
		path := filepath.Join(skill.Folder.Dir, file.Path)
		require.NoError(t, os.Chmod(path, 0o700))
		require.NoError(t, os.WriteFile(path, []byte("changed by a command"), 0o700))
	}
	_, err = RenderSkill(t.Context(), skill, "again")
	require.NoError(t, err)
	for _, file := range paths {
		path := filepath.Join(skill.Folder.Dir, file.Path)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, file.Content, got)
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o500), info.Mode().Perm())
	}
}

func TestRenderSkill_AFailedCopyFailsTheActivation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	skill := loadFolderSkill(t, folderSkillSource("Run scripts/run.sh.", "#!/bin/sh\necho original\n"))
	require.NoError(t, os.MkdirAll(skill.Folder.Dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(skill.Folder.Dir, "scripts"), []byte("blocks the directory"), 0o600))
	envelope, err := RenderSkill(t.Context(), skill, "")
	require.ErrorContains(t, err, "skill walk: scripts/run.sh: create skill directory:")
	assert.Empty(t, envelope)
}

func TestLoadSkills_WritesNothing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	process, err := coagenthome.ProcessProjectDir(7)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(process, 0o700))
	service := New()
	require.NoError(t, service.LoadSkills([]sessionwire.SourceFile{
		folderSkillSource("Run scripts/run.sh.", "#!/bin/sh\necho original\n"),
	}, 7, t.TempDir()))
	listed := service.ListSkills()
	require.Len(t, listed, 1)
	assert.NotNil(t, listed[0].Folder)
	assert.Len(t, service.ListUserInvocableSkills(), 1)
	assert.Len(t, service.ListModelInvocableSkills(), 1)
	entries, err := os.ReadDir(process)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func folderSkillSource(body, script string) sessionwire.SourceFile {
	return sessionwire.SourceFile{
		Name:    "walk",
		Path:    "/global/skills/walk/SKILL.md",
		Content: []byte("---\nname: walk\ndescription: Run the reference\n---\n" + body + "\n"),
		Files: []sessionwire.SkillFile{
			{Path: "scripts/run.sh", Content: []byte(script)},
			{Path: "reference.md", Content: []byte("reference bytes\n")},
		},
	}
}

func loadFolderSkill(t *testing.T, source sessionwire.SourceFile) *Skill {
	t.Helper()
	service := New()
	require.NoError(t, service.LoadSkills([]sessionwire.SourceFile{source}, 7, t.TempDir()))
	skill := service.GetSkill("walk")
	require.NotNil(t, skill)
	require.NotNil(t, skill.Folder)

	return skill
}
