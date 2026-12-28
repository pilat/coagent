package agentserver

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/logger"
)

func TestLoadSources_TextsShareOneBudget(t *testing.T) {
	for _, test := range []struct {
		name  string
		kinds []string
		count int
	}{
		{name: "skills", kinds: []string{"skills"}, count: 13},
		{name: "subagents", kinds: []string{"agents"}, count: 13},
		{name: "both", kinds: []string{"skills", "agents"}, count: 13},
		{name: "ordinary", kinds: []string{"skills", "agents"}, count: 2},
	} {
		t.Run(test.name, func(t *testing.T) { checkGlobalTextBudget(t, test.kinds, test.count) })
	}
}

func checkGlobalTextBudget(t *testing.T, kinds []string, count int) {
	t.Helper()
	f := newSourcesProtocolFixture(t, nil)
	written := make(map[string]bool)
	for _, kind := range kinds {
		for index := range count {
			name := fmt.Sprintf("%s-%02d.md", kind, index)
			path := filepath.Join(f.home, ".coagent", kind, name)
			writeSourcesProtocolFile(t, path, []byte(strings.Repeat("body", (2<<20)/4)))
			written[name] = true
		}
	}
	writeSourcesProtocolFile(t, filepath.Join(f.home, ".coagent", "AGENTS.md"), []byte("context"))
	writeSourcesProtocolFile(t, filepath.Join(f.home, ".coagent", "settings.json"), []byte("{}"))
	core, logs := observer.New(zap.WarnLevel)
	previous := logger.L
	logger.L = zap.New(core)
	t.Cleanup(func() { logger.L = previous })
	client := agentclient.New(socketTransport(t, f.server), f.token)
	sources, err := client.LoadSources(t.Context(), f.root)
	require.NoError(t, err, "all source kinds share the real transport's limit")
	assert.Equal(t, "context", string(sources.Context.Content))
	assert.Equal(t, "{}", string(sources.HookSettings.Content))
	for _, file := range append(sources.Skills, sources.Subagents...) {
		delete(written, filepath.Base(file.Path))
	}
	if count == 2 {
		assert.Empty(t, written)
		assert.Empty(t, logs.All())
		return
	}
	assert.NotEmpty(t, written)
	for _, kind := range kinds {
		assert.Contains(t, fmt.Sprint(logs.All()), fmt.Sprintf("%s-07.md", kind))
	}
	assert.Contains(t, fmt.Sprint(logs.All()), "and what follows it")
}
