package agentserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoadSources_SkipsADefinitionWithARegisteredSecret(t *testing.T) {
	ordinaryValue := strings.Repeat("sample", 4)
	for _, value := range []string{ordinaryValue, "[REDACTED]"} {
		t.Run(value, func(t *testing.T) {
			logger.SetRedactedValues([]string{value})
			t.Cleanup(func() { logger.SetRedactedValues(nil) })
			f := newSourcesProtocolFixture(t, nil)
			definitions := []sessionwire.MCPServer{
				{Name: value, Command: "run", Enabled: true},
				{Name: "command", Command: value, Enabled: true},
				{Name: "arguments", Command: "run", Args: []string{value}, Enabled: true},
				{Name: "variables", Command: "run", Env: map[string]string{"VALUE": value}, Enabled: true},
				{Name: "variable-name", Command: "run", Env: map[string]string{value: "plain"}, Enabled: true},
				{Name: "fine", Command: "run", Args: []string{"[REDA", "CTED]"}, Enabled: true},
			}
			for _, definition := range definitions {
				require.NoError(t, f.registry.Add(t.Context(), &f.project, definition))
			}
			core, logs := observer.New(zap.WarnLevel)
			ctx := logger.ToContext(t.Context(), zap.New(core))
			loaded := f.server.sources.load(ctx, f.project, nil)
			require.Len(t, loaded.MCPServers, 1)
			require.Len(t, logs.FilterMessage("mcp_server_skipped").All(), 5)
			response, err := f.client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
			require.NoError(t, err)
			var sources sessionwire.Sources
			require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
			require.Len(t, sources.MCPServers, 1)
			assert.Equal(t, "fine", sources.MCPServers[0].Name)
			assert.NotContains(t, string(response.GetSources()), value)
			for _, entry := range logs.All() {
				encoded, err := json.Marshal(entry.ContextMap())
				require.NoError(t, err)
				assert.NotContains(t, string(encoded), ordinaryValue)
			}
		})
	}
}

func TestLoadSources_UsesTheCallingTreesKeys(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	f.add(t, &f.project, "example", "run", map[string]string{"VALUE": "${BOX_CRED}"}, true)
	for _, key := range []string{"coagent-virtual-first", "coagent-virtual-second"} {
		token, err := f.server.Open(f.root, sessionwire.Tree{VirtualKeys: map[string]string{"BOX_CRED": key}})
		require.NoError(t, err)
		client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, f.server), token))
		response, err := client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
		require.NoError(t, err)
		var sources sessionwire.Sources
		require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
		require.Len(t, sources.MCPServers, 1)
		assert.Equal(t, key, sources.MCPServers[0].Env["VALUE"])
	}
}
