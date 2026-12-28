package agentserver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

type globalInputCase struct {
	name  string
	path  string
	event string
	files func(sessionwire.Sources) []sessionwire.SourceFile
}

func TestLoadSources_RefusesARedirectedGlobalInput(t *testing.T) {
	for _, input := range []globalInputCase{
		{
			name: "context", path: ".coagent/AGENTS.md", event: "global_context_unreadable",
			files: func(s sessionwire.Sources) []sessionwire.SourceFile { return []sessionwire.SourceFile{s.Context} },
		},
		{
			name: "settings", path: ".coagent/settings.json", event: "hook_settings_unreadable",
			files: func(s sessionwire.Sources) []sessionwire.SourceFile { return []sessionwire.SourceFile{s.HookSettings} },
		},
		{
			name: "skill", path: ".coagent/skills/one.md", event: "global_source_refused",
			files: func(s sessionwire.Sources) []sessionwire.SourceFile { return s.Skills },
		},
		{
			name: "subagent", path: ".coagent/agents/scout.md", event: "global_source_refused",
			files: func(s sessionwire.Sources) []sessionwire.SourceFile { return s.Subagents },
		},
	} {
		t.Run(input.name, func(t *testing.T) {
			for _, redirect := range []string{"linked", "target replaced", "folder replaced"} {
				t.Run(redirect, func(t *testing.T) {
					checkGlobalInputRedirect(t, input, redirect)
				})
			}
		})
	}
}

func checkGlobalInputRedirect(t *testing.T, input globalInputCase, redirect string) {
	t.Helper()
	f, target, outside := linkedGlobalInput(t, input.path)
	core, logs := observer.New(zap.WarnLevel)
	ctx := logger.ToContext(t.Context(), zap.New(core))
	f.client = agentv1connect.NewSessionServiceClient(bearerClient(inProcessTransport(f.server), f.token))
	before := input.files(loadSkillSources(ctx, t, f))
	require.Len(t, before, 1)
	assert.Equal(t, "operator instruction text", string(before[0].Content))
	assert.Empty(t, logs.TakeAll())
	if redirect == "linked" {
		return
	}

	if redirect == "target replaced" {
		require.NoError(t, os.Rename(target, target+".original"))
		require.NoError(t, os.Symlink(outside, target))
	} else {
		directory := filepath.Dir(target)
		require.NoError(t, os.Rename(directory, directory+"-original"))
		require.NoError(t, os.Symlink(filepath.Dir(outside), directory))
	}

	sources := loadSkillSources(ctx, t, f)
	requireSourcesExclude(t, sources, "outside instruction text")
	for _, file := range input.files(sources) {
		assert.Empty(t, file.Content)
	}
	refused := logs.FilterMessage(input.event).All()
	require.Len(t, refused, 1)
	assert.Len(t, logs.All(), 1)
	assert.Contains(t, refused[0].ContextMap()["error"], filepath.Base(target))
	assert.Contains(t, refused[0].ContextMap()["error"], "leads through a link that is not followed")
}

func linkedGlobalInput(t *testing.T, name string) (sourcesProtocolFixture, string, string) {
	t.Helper()
	f := newSourcesProtocolFixture(t, nil)
	target := filepath.Join(f.home, "dotfiles", "inputs", filepath.Base(name))
	outside := filepath.Join(f.home, "private", filepath.Base(name))
	writeSourcesProtocolFile(t, target, []byte("operator instruction text"))
	writeSourcesProtocolFile(t, outside, []byte("outside instruction text"))
	link := filepath.Join(f.home, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.Symlink(target, link))

	return f, target, outside
}
