//go:build linux

package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Relative to the project's .claude folder.
var linkedSources = []string{
	config.ContextFileName,
	filepath.Join(config.SkillsDirName, "linked", sessionwire.SkillFileName),
	filepath.Join(config.AgentsDirName, "linked.md"),
}

func TestLoaderFollowsProjectLinksOnlyInsideTheProject(t *testing.T) {
	for _, tc := range []struct {
		name     string
		target   string
		relative bool
		folder   bool
	}{
		{name: "absolute links inside", target: "project/shared"},
		{name: "relative links inside", target: "project/shared", relative: true},
		{name: "linked folder inside", target: "project/shared", folder: true},
		{name: "absolute links outside", target: "outside"},
		{name: "relative links outside", target: "outside", relative: true},
		{name: "linked folder outside", target: "outside", folder: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			project := filepath.Join(base, "project")
			target := filepath.Join(base, tc.target)
			settings := filepath.Join(project, config.ProjectConfigDir)
			require.NoError(t, os.MkdirAll(project, 0o755))
			links := map[string]string{}
			if tc.folder {
				links[settings] = target
			}
			for _, name := range linkedSources {
				file := filepath.Join(target, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
				require.NoError(t, os.WriteFile(file, []byte("linked body"), 0o600))
				if !tc.folder {
					links[filepath.Join(settings, name)] = file
				}
			}
			for link, destination := range links {
				require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
				if tc.relative {
					var err error
					destination, err = filepath.Rel(filepath.Dir(link), destination)
					require.NoError(t, err)
				}
				require.NoError(t, os.Symlink(destination, link))
			}

			service := New()
			skillsErr := service.LoadSkills(nil, 1, project)
			subagentsErr := service.LoadSubagents(nil, project)
			instructions, err := service.LoadAgentsMD(sessionwire.SourceFile{}, project)
			if tc.target == "outside" {
				require.ErrorIs(t, err, safefile.ErrOutsideProject)
				assert.Empty(t, instructions)
				assert.Nil(t, service.GetSkill("linked"))
				assert.Nil(t, service.GetSubagent("linked"))
				return
			}
			require.NoError(t, err)
			require.NoError(t, skillsErr)
			require.NoError(t, subagentsErr)
			assert.Contains(t, instructions, "linked body")
			assert.NotNil(t, service.GetSkill("linked"))
			assert.NotNil(t, service.GetSubagent("linked"))
		})
	}
}

func TestLoaderLoadsSkillFolderLinkedInsideProject(t *testing.T) {
	t.Parallel()

	project := t.TempDir()
	target := filepath.Join(project, "shared", "foo")
	skills := filepath.Join(project, config.ProjectConfigDir, config.SkillsDirName)
	require.NoError(t, os.MkdirAll(target, 0o700))
	require.NoError(t, os.MkdirAll(skills, 0o700))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(target, sessionwire.SkillFileName), []byte("linked skill body"), 0o600),
	)
	require.NoError(t, os.Symlink("../../shared/foo", filepath.Join(skills, "foo")))

	service := New()
	require.NoError(t, service.LoadSkills(nil, 1, project))
	skill := service.GetSkill("foo")
	require.NotNil(t, skill)
	assert.Equal(t, "linked skill body", skill.Content)
}

func TestLoaderReportsLinksWithoutTargets(t *testing.T) {
	for _, name := range []string{
		config.ContextFileName,
		config.ProjectConfigDir,
		filepath.Join(config.ProjectConfigDir, config.SkillsDirName),
		filepath.Join(config.ProjectConfigDir, config.AgentsDirName),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			project := t.TempDir()
			link := filepath.Join(project, name)
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
			require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "missing"), link))
			service := New()
			var err error
			switch name {
			case filepath.Join(config.ProjectConfigDir, config.SkillsDirName):
				err = service.LoadSkills(nil, 1, project)
			case filepath.Join(config.ProjectConfigDir, config.AgentsDirName):
				err = service.LoadSubagents(nil, project)
			default:
				_, err = service.LoadAgentsMD(sessionwire.SourceFile{}, project)
			}
			require.ErrorContains(t, err, "link has no target")
			require.NotErrorIs(t, err, os.ErrNotExist)
		})
	}
}
