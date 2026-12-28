package agentserver

import (
	"encoding/json"
	"strconv"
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
	t.Run("reference", func(t *testing.T) {
		registered := "BOX_CRED"
		quotedValue := ordinaryValue + `"\`
		logger.SetRedactedValues([]string{registered, quotedValue})
		t.Cleanup(func() { logger.SetRedactedValues(nil) })
		f := newSourcesProtocolFixture(t, nil)
		f.add(t, &f.project, "reference", "run", map[string]string{"VALUE": "${BOX_CRED}"}, true)
		f.add(
			t,
			&f.project,
			"unresolved-"+registered,
			"run",
			map[string]string{quotedValue: "${BOX_CRED_MISSING}"},
			true,
		)
		keys := map[string]string{"BOX_CRED": "coagent-virtual-example"}
		core, logs := observer.New(zap.WarnLevel)
		ctx := logger.ToContext(t.Context(), zap.New(core))
		loaded := f.server.sources.load(ctx, f.project, keys)
		require.Len(t, loaded.MCPServers, 1)
		assert.Equal(t, "reference", loaded.MCPServers[0].Name)
		assert.Equal(t, keys[registered], loaded.MCPServers[0].Env["VALUE"])
		skipped := logs.FilterMessage("mcp_server_skipped").All()
		require.Len(t, skipped, 1)
		fields := skipped[0].ContextMap()
		assert.Contains(t, fields["error"], "undefined")
		assert.Contains(t, fields["hint"], "box.secrets")
		assert.Equal(t, "unresolved-[REDACTED]", fields["server"])
		escaped := strconv.Quote(quotedValue)
		assert.NotContains(t, fields["error"], escaped[1:len(escaped)-1])
		for _, entry := range logs.All() {
			encoded, err := json.Marshal(entry.ContextMap())
			require.NoError(t, err)
			assert.NotContains(t, entry.Message, registered)
			assert.NotContains(t, string(encoded), registered)
		}
		token, err := f.server.Open(f.root, sessionwire.Tree{VirtualKeys: keys})
		require.NoError(t, err)
		client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, f.server), token))
		response, err := client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
		require.NoError(t, err)
		var sources sessionwire.Sources
		require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
		require.Equal(t, loaded.MCPServers, sources.MCPServers)
		assert.NotContains(t, string(response.GetSources()), registered)
	})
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
