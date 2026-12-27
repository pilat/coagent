package agentserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

type sourcesPayloadMarketplaces struct {
	skills    []sessionwire.SourceFile
	subagents []sessionwire.SourceFile
}

func roundTripSourcesPayload(t *testing.T, overHTTP, filled bool) {
	t.Helper()
	var expected sessionwire.Sources
	requirePayloadJSONTags(t, reflect.TypeOf(expected))
	if filled {
		fillPayload(t, reflect.ValueOf(&expected).Elem())
	}

	encoded, err := json.Marshal(expected)
	require.NoError(t, err)
	var decoded sessionwire.Sources
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	assert.Equal(t, expected, decoded)
	f := newSourcesProtocolFixture(t, nil)
	registry := &fakeMCPStore{defs: expected.MCPServers}
	marketplaces := sourcesPayloadMarketplaces{
		skills:    expected.Skills,
		subagents: expected.Subagents,
	}
	f.server.sources = NewSources(marketplaces, registry, config.Secrets{})
	if filled {
		contextPath := filepath.Join(f.home, ".coagent", "AGENTS.md")
		settingsPath := filepath.Join(f.home, ".coagent", "settings.json")
		writeSourcesProtocolFile(t, contextPath, expected.Context.Content)
		writeSourcesProtocolFile(t, settingsPath, expected.HookSettings.Content)
		expected.Context = sessionwire.SourceFile{
			Name:    "AGENTS",
			Path:    contextPath,
			Content: expected.Context.Content,
		}
		expected.HookSettings = sessionwire.SourceFile{
			Name:    "settings.json",
			Path:    settingsPath,
			Content: expected.HookSettings.Content,
		}
	}

	client := agentclient.New(protocolTransport(t, f.server, overHTTP), openTestTree(t, f.server, f.root))
	got, err := client.LoadSources(t.Context(), f.root)
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

func (s sourcesPayloadMarketplaces) Sources(
	ctx context.Context,
) ([]sessionwire.SourceFile, []sessionwire.SourceFile) {
	return s.skills, s.subagents
}
