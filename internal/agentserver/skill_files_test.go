package agentserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoadSources_CarriesTheFilesOfAGlobalSkill(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	folder := filepath.Join(t.TempDir(), "walk")
	document := []byte("---\ndescription: run the reference\n---\nRun scripts/run.sh\n")
	script := []byte("#!/bin/sh\ncat reference.md\n")
	reference := []byte("the skill reference\n")
	writeSourcesProtocolFile(t, filepath.Join(folder, "SKILL.md"), document)
	writeSourcesProtocolFile(t, filepath.Join(folder, "scripts", "run.sh"), script)
	writeSourcesProtocolFile(t, filepath.Join(folder, "reference.md"), reference)
	writeSourcesProtocolFile(t, filepath.Join(folder, ".env"), []byte("private hidden text"))
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeSourcesProtocolFile(t, outside, []byte("outside instruction text"))
	require.NoError(t, os.Symlink(outside, filepath.Join(folder, "outside.md")))
	linkGlobalSkill(t, f, folder)

	sources := loadSkillSources(t.Context(), t, f)
	require.Len(t, sources.Skills, 1)
	skill := sources.Skills[0]
	assert.Equal(t, document, skill.Content)
	assert.Equal(t, []sessionwire.SkillFile{
		{Path: "reference.md", Content: reference},
		{Path: "scripts/run.sh", Content: script},
	}, skill.Files)
	assert.Contains(t, skill.Skipped, ".env (hidden)")
	assert.Contains(t, skill.Skipped, "outside.md (a link or not a regular file)")
	requireSourcesExclude(t, sources, "private hidden text", "outside instruction text")
}

func TestLoadSources_LeavesOutARedirectedSkill(t *testing.T) {
	for _, redirect := range []string{"folder", "document"} {
		t.Run(redirect, func(t *testing.T) {
			f := newSourcesProtocolFixture(t, nil)
			folder := filepath.Join(t.TempDir(), "walk")
			writeSourcesProtocolFile(t, filepath.Join(folder, "SKILL.md"), []byte("the intended skill"))
			linkGlobalSkill(t, f, folder)
			require.Len(t, loadSkillSources(t.Context(), t, f).Skills, 1)
			outside := filepath.Join(f.home, ".coagent", "secrets")
			writeSourcesProtocolFile(t, outside, []byte("outside instruction text"))
			if redirect == "folder" {
				other := filepath.Join(t.TempDir(), "other")
				writeSourcesProtocolFile(t, filepath.Join(other, "SKILL.md"), []byte("outside instruction text"))
				require.NoError(t, os.Rename(folder, folder+"-original"))
				require.NoError(t, os.Symlink(other, folder))
			} else {
				document := filepath.Join(folder, "SKILL.md")
				require.NoError(t, os.Rename(document, document+".original"))
				require.NoError(t, os.Symlink(outside, document))
			}
			core, logs := observer.New(zap.WarnLevel)
			ctx := logger.ToContext(t.Context(), zap.New(core))
			f.client = agentv1connect.NewSessionServiceClient(bearerClient(inProcessTransport(f.server), f.token))
			sources := loadSkillSources(ctx, t, f)
			assert.Empty(t, sources.Skills)
			requireSourcesExclude(t, sources, "outside instruction text")
			refused := append(logs.FilterMessage("global_skill_unreadable").All(),
				logs.FilterMessage("global_source_refused").All()...)
			require.Len(t, refused, 1)
			reason, ok := refused[0].ContextMap()["error"].(string)
			require.True(t, ok)
			assert.True(t, strings.Contains(reason, "link") || strings.Contains(reason, "escapes"), reason)
		})
	}
}

func TestLoadSources_HeavySkillsStillOpenASession(t *testing.T) {
	t.Run("contents", checkHeavySkillContents)
	for _, character := range []string{"n", "&"} {
		for _, hidden := range []bool{false, true} {
			t.Run(fmt.Sprintf("long names character=%s hidden=%t", character, hidden), func(t *testing.T) {
				f := newSourcesProtocolFixture(t, nil)
				writeLongNamedSkills(t, f, character, hidden)
				client := agentclient.New(socketTransport(t, f.server), f.token)
				sources, err := client.LoadSources(t.Context(), f.root)
				require.NoError(t, err, "the bundle must pass the real transport's message limit")
				require.Len(t, sources.Skills, 24)
				assert.Empty(t, sources.Skills[0].Files)
				assert.Len(t, sources.Skills[0].Skipped, 1)
				last := sources.Skills[len(sources.Skills)-1]
				if hidden {
					assert.Empty(t, last.Files)
					assert.Len(t, last.Skipped, 480)
				} else {
					assert.Len(t, last.Files, 480)
					assert.Empty(t, last.Skipped)
				}
			})
		}
	}
}

func checkHeavySkillContents(t *testing.T) {
	t.Helper()
	f := newSourcesProtocolFixture(t, nil)
	content := []byte(strings.Repeat("sample", ((2<<20)-1024)/6))
	for _, name := range []string{"first", "second", "third"} {
		folder := filepath.Join(f.home, ".coagent", "skills", name)
		writeSourcesProtocolFile(t, filepath.Join(folder, "SKILL.md"), []byte("heavy skill text"))
		for _, file := range []string{"a", "b", "c", "d"} {
			writeSourcesProtocolFile(t, filepath.Join(folder, file), content)
		}
	}
	client := agentclient.New(socketTransport(t, f.server), f.token)
	sources, err := client.LoadSources(t.Context(), f.root)
	require.NoError(t, err)
	require.Len(t, sources.Skills, 3)
	assert.Equal(t, "heavy skill text", string(sources.Skills[0].Content))
	assert.Empty(t, sources.Skills[0].Files)
	assert.NotEmpty(t, sources.Skills[0].Skipped)
	assert.Len(t, sources.Skills[1].Files, 4)
	assert.Len(t, sources.Skills[2].Files, 4)
	for _, skill := range sources.Skills[1:] {
		for _, file := range skill.Files {
			assert.Equal(t, content, file.Content)
		}
	}
}

func writeLongNamedSkills(t *testing.T, f sourcesProtocolFixture, character string, hidden bool) {
	t.Helper()
	folder := t.TempDir()
	writeSourcesProtocolFile(t, filepath.Join(folder, "SKILL.md"), []byte("named files"))
	leaf := folder
	for range 13 {
		leaf = filepath.Join(leaf, strings.Repeat(character, 225))
	}
	require.NoError(t, os.MkdirAll(leaf, 0o700))
	for index := range 480 {
		name := fmt.Sprintf("entry-%03d-%s", index, strings.Repeat(character, 230))
		if hidden {
			name = "." + name
		}
		require.NoError(t, os.WriteFile(filepath.Join(leaf, name), nil, 0o600))
	}
	skills := filepath.Join(f.home, ".coagent", "skills")
	require.NoError(t, os.MkdirAll(skills, 0o700))
	for index := range 24 {
		require.NoError(t, os.Symlink(folder, filepath.Join(skills, fmt.Sprintf("skill-%02d", index))))
	}
}

func linkGlobalSkill(t *testing.T, f sourcesProtocolFixture, folder string) {
	t.Helper()
	directory := filepath.Join(f.home, ".coagent", "skills")
	require.NoError(t, os.MkdirAll(directory, 0o700))
	require.NoError(t, os.Symlink(folder, filepath.Join(directory, "walk")))
}

func loadSkillSources(ctx context.Context, t *testing.T, f sourcesProtocolFixture) sessionwire.Sources {
	t.Helper()
	response, err := f.client.LoadSources(ctx, &agentv1.LoadSourcesRequest{SessionId: f.root})
	require.NoError(t, err)
	var sources sessionwire.Sources
	require.NoError(t, json.Unmarshal(response.GetSources(), &sources))

	return sources
}

func requireSourcesExclude(t *testing.T, sources sessionwire.Sources, excluded ...string) {
	t.Helper()
	files := append([]sessionwire.SourceFile{sources.Context, sources.HookSettings}, sources.Skills...)
	files = append(files, sources.Subagents...)
	for _, file := range files {
		for _, text := range excluded {
			assert.NotContains(t, string(file.Content), text)
			for _, attached := range file.Files {
				assert.NotContains(t, string(attached.Content), text)
			}
		}
	}
}
