package agentserver

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ MCPServers = (*fakeMCPStore)(nil)

type fakeMCPStore struct {
	defs []sessionwire.MCPServer
	err  error
}

func (s *fakeMCPStore) Add(ctx context.Context, projectID *int64, server sessionwire.MCPServer) error {
	return nil
}

func (s *fakeMCPStore) Remove(ctx context.Context, projectID *int64, name string) error {
	return nil
}

func (s *fakeMCPStore) SetEnabled(ctx context.Context, projectID *int64, name string, enabled bool) error {
	return nil
}

func (s *fakeMCPStore) ListForProject(ctx context.Context, projectID int64) ([]sessionwire.MCPServer, error) {
	return s.defs, s.err
}

func (s *fakeMCPStore) ListAll(
	ctx context.Context,
	projectID int64,
) ([]sessionwire.MCPServer, []sessionwire.MCPServer, error) {
	return nil, s.defs, s.err
}

func TestResolveMCPServersExpandsSecrets(t *testing.T) {
	store := &fakeMCPStore{defs: []sessionwire.MCPServer{{
		Name:    "tavily",
		Command: "npx",
		Args:    []string{"-y", "tavily-mcp"},
		Env:     map[string]string{"TAVILY_API_KEY": "${TAVILY_KEY}", "SITE": "eu"},
		Enabled: true,
	}}}

	got := launchableMCPServers(context.Background(), store, config.Secrets{"TAVILY_KEY": "tv-secret"}, 1)

	require.Len(t, got, 1)
	assert.Equal(t, sessionwire.MCPServer{
		Name:    "tavily",
		Command: "npx",
		Args:    []string{"-y", "tavily-mcp"},
		Env:     map[string]string{"TAVILY_API_KEY": "tv-secret", "SITE": "eu"},
		Enabled: true,
	}, got["tavily"])
}

// One server missing a secret must not take the whole session's MCP set down.
func TestResolveMCPServersSkipsUnresolvedReferences(t *testing.T) {
	store := &fakeMCPStore{defs: []sessionwire.MCPServer{
		{Name: "broken", Command: "run", Env: map[string]string{"K": "${MISSING}"}, Enabled: true},
		{Name: "fine", Command: "run", Env: map[string]string{"K": "${PRESENT}"}, Enabled: true},
	}}

	got := launchableMCPServers(context.Background(), store, config.Secrets{"PRESENT": "value"}, 1)

	require.Len(t, got, 1)
	assert.Contains(t, got, "fine")
	assert.NotContains(t, got, "broken")
}

func TestResolveMCPServersDegradesQuietly(t *testing.T) {
	store := &fakeMCPStore{err: errors.New("db down")}
	assert.Empty(t, launchableMCPServers(context.Background(), store, nil, 1))
}

func TestResolveMCPServersLeavesEnvNilWhenEmpty(t *testing.T) {
	store := &fakeMCPStore{defs: []sessionwire.MCPServer{{Name: "bare", Command: "run", Enabled: true}}}

	got := launchableMCPServers(context.Background(), store, nil, 1)
	require.Len(t, got, 1)
	assert.Empty(t, got["bare"].Env)
}

func TestResolveMCPServersCarriesTheRevision(t *testing.T) {
	t.Parallel()
	store := &fakeMCPStore{defs: []sessionwire.MCPServer{{
		Name: "alpha", Command: "run", Enabled: true, Revision: "row-revision",
	}}}
	got := launchableMCPServers(context.Background(), store, nil, 1)
	require.Contains(t, got, "alpha")
	assert.Equal(t, "row-revision", got["alpha"].Revision)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"revision":"row-revision"`)
}

func launchableMCPServers(
	ctx context.Context,
	store MCPServers,
	secrets config.Secrets,
	projectID int64,
) map[string]sessionwire.MCPServer {
	definitions := NewSources(nil, store, testExpandReferences).launchable(ctx, projectID, secrets)
	servers := make(map[string]sessionwire.MCPServer, len(definitions))
	for _, definition := range definitions {
		servers[definition.Name] = definition
	}

	return servers
}
