package agentserver

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type sourcesProtocolFixture struct {
	home     string
	store    *sessionstore.Store
	db       *sql.DB
	project  int64
	root     int64
	registry mcpstore.Store
	server   *Server
	token    string
	client   agentv1connect.SessionServiceClient
}

func TestLoadSources_RefusesAnotherTree(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	otherProject, err := f.store.GetOrCreateProject(t.Context(), t.TempDir())
	require.NoError(t, err)
	other := sessionstoretest.BareRoot(t, f.db, otherProject, "m", "", nil)
	response, err := f.client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: other})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.Nil(t, response)
}

func TestLoadSources_TakesTheProjectFromTheSession(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	otherProject, err := f.store.GetOrCreateProject(t.Context(), t.TempDir())
	require.NoError(t, err)
	other := sessionstoretest.BareRoot(t, f.db, otherProject, "m", "", nil)
	child, err := f.store.CreateSubagentSession(t.Context(), f.project, f.root, f.root, "general", "m", "")
	require.NoError(t, err)
	f.add(t, nil, "global", "global-command", nil, true)
	f.add(t, &f.project, "project-one", "first-command", nil, true)
	f.add(t, &otherProject, "project-two", "second-command", nil, true)
	otherClient := agentv1connect.NewSessionServiceClient(
		bearerClient(socketTransport(t, f.server), openTestTree(t, f.server, other)),
	)
	for _, test := range []struct {
		name    string
		client  agentv1connect.SessionServiceClient
		session int64
		want    map[string]string
	}{
		{
			name:    "root",
			client:  f.client,
			session: f.root,
			want:    map[string]string{"project-one": "first-command", "global": "global-command"},
		},
		{
			name:    "child",
			client:  f.client,
			session: child,
			want:    map[string]string{"project-one": "first-command", "global": "global-command"},
		},
		{
			name:    "other project",
			client:  otherClient,
			session: other,
			want:    map[string]string{"project-two": "second-command", "global": "global-command"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, callErr := test.client.LoadSources(
				t.Context(),
				&agentv1.LoadSourcesRequest{SessionId: test.session},
			)
			require.NoError(t, callErr)
			var sources sessionwire.Sources
			require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
			commands := make(map[string]string, len(sources.MCPServers))
			for _, server := range sources.MCPServers {
				assert.True(t, server.Enabled)
				commands[server.Name] = server.Command
			}
			assert.Equal(t, test.want, commands)
		})
	}
}

func TestLoadSources_CarriesNoOtherSecret(t *testing.T) {
	secrets := config.Secrets{
		"PROVIDER_CRED": "provider-fixture",
		"SEARCH_CRED":   "search-fixture",
		"LIVE_CRED":     "live-fixture",
		"HIDDEN_CRED":   "hidden-fixture",
	}
	f := newSourcesProtocolFixture(t, secrets)
	f.add(t, &f.project, "enabled", "fixture-command", map[string]string{"VALUE": "${LIVE_CRED}"}, true)
	f.add(t, &f.project, "disabled", "fixture-command", map[string]string{"VALUE": "${HIDDEN_CRED}"}, false)
	f.add(t, nil, "overridden", "fixture-command", map[string]string{"VALUE": "${HIDDEN_CRED}"}, true)
	f.add(t, &f.project, "overridden", "fixture-command", nil, false)
	f.add(t, &f.project, "broken", "fixture-command", map[string]string{"BROKEN": "${LIVE_CRED}/${MISSING}"}, true)
	otherProject, err := f.store.GetOrCreateProject(t.Context(), t.TempDir())
	require.NoError(t, err)
	f.add(t, &otherProject, "foreign", "fixture-command", map[string]string{"VALUE": "${PROVIDER_CRED}"}, true)
	core, logs := observer.New(zap.WarnLevel)
	previous := logger.L
	logger.L = zap.New(core)
	t.Cleanup(func() { logger.L = previous })
	response, err := f.client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
	require.NoError(t, err)
	var sources sessionwire.Sources
	require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
	require.Len(t, sources.MCPServers, 1)
	assert.Equal(t, "enabled", sources.MCPServers[0].Name)
	assert.Equal(t, map[string]string{"VALUE": "live-fixture"}, sources.MCPServers[0].Env)
	encoded := string(response.GetSources())
	assert.Contains(t, encoded, "live-fixture")
	for _, name := range []string{"PROVIDER_CRED", "SEARCH_CRED", "HIDDEN_CRED"} {
		assert.NotContains(t, encoded, secrets[name])
	}
	skipped := logs.FilterMessage("mcp_server_skipped").All()
	require.Len(t, skipped, 1)
	logJSON, err := json.Marshal(skipped[0].ContextMap())
	require.NoError(t, err)
	assert.Contains(t, string(logJSON), "MISSING")
	for _, value := range secrets {
		assert.NotContains(t, string(logJSON), value)
	}
}

func TestLoadSources_KeepsBytesThatAreNotUTF8(t *testing.T) {
	f := newSourcesProtocolFixture(t, nil)
	path := filepath.Join(f.home, ".coagent", "AGENTS.md")
	content := []byte{0xff, 'a', 0x80, '\n'}
	writeSourcesProtocolFile(t, path, content)
	response, err := f.client.LoadSources(t.Context(), &agentv1.LoadSourcesRequest{SessionId: f.root})
	require.NoError(t, err)
	var sources sessionwire.Sources
	require.NoError(t, json.Unmarshal(response.GetSources(), &sources))
	assert.Equal(t, path, sources.Context.Path)
	assert.Equal(t, content, sources.Context.Content)
}

func newSourcesProtocolFixture(t *testing.T, secrets config.Secrets) sourcesProtocolFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	store, db, project, root := protocolDatabase(t)
	registry := mcpstore.NewStore(db)
	server := New(store, nil, nil, nil, nil, nil, nil, registry, nil, nil, nil,
		NewSources(sourcesPayloadMarketplaces{}, registry, secrets))
	token := openTestTree(t, server, root)
	client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), token))
	return sourcesProtocolFixture{
		home:     home,
		store:    store,
		db:       db,
		project:  project,
		root:     root,
		registry: registry,
		server:   server,
		token:    token,
		client:   client,
	}
}

func (f sourcesProtocolFixture) add(
	t *testing.T,
	project *int64,
	name, command string,
	env map[string]string,
	enabled bool,
) {
	t.Helper()
	require.NoError(t, f.registry.Add(t.Context(), project, sessionwire.MCPServer{
		Name:    name,
		Command: command,
		Env:     env,
		Enabled: enabled,
	}))
}

func writeSourcesProtocolFile(t *testing.T, path string, content []byte) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, content, 0o600))
}
