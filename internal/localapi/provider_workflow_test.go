package localapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/managercontrol"
)

type providerWorkflowBackend struct {
	*apiBackend
	provider config.ProviderEntry
	defaults []string
}

func TestConfigurationService_ProviderModelWorkflowWaitsForRestart(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	value := strings.Repeat("invented", 3)
	document := "providers:\n  main:\n    driver: openai\n    api_key: '" + value + "'\nmodels:\n  - id: one\n    provider: main\n"
	require.NoError(t, os.WriteFile(path, []byte(document), 0o600))
	owner := configapply.New(configops.New(path, path+".secrets"), []string{value}, nil)
	require.NoError(t, owner.Booted(config.RevisionOf([]byte(document)), false))
	backend := &providerWorkflowBackend{apiBackend: f.backend}
	factory := managercontrol.New(backend, f.store, nil, nil, nil, nil, f.bus, owner, nil)
	transport, err := NewInProcess(t.Context(), factory).Transport("operator")
	require.NoError(t, err)
	client := coagentv1connect.NewConfigurationServiceClient(connect.NewClient(transport))
	read, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	assert.True(t, read.Saved.Providers[0].KeyInFile)
	raw, err := protojson.Marshal(read)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), value)
	address := "https://unsaved.example.com/v1?region=eu"
	_, err = client.ListProviderModels(t.Context(), &coagentv1.ListProviderModelsRequest{
		Provider: &coagentv1.Provider{Name: "main", Driver: "openai", BaseUrl: &address},
	})
	require.NoError(t, err)
	assert.Equal(t, address, backend.provider.BaseURL)
	assert.Equal(t, value, backend.provider.APIKey)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, document, string(before), "an unsaved check writes nothing")
	added, err := client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: read.Revision,
		Change: &coagentv1.ChangeConfigurationRequest_PutModel{
			PutModel: &coagentv1.ConfiguredModel{Id: "two", Provider: "main"},
		},
	})
	require.NoError(t, err)
	_, err = client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: added.Revision,
		Change:   &coagentv1.ChangeConfigurationRequest_DefaultModel{DefaultModel: "two"},
	})
	require.NoError(t, err)
	read, err = client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	assert.Equal(t, []string{"one", "two"}, backend.defaults)
	assert.Equal(t, "two", read.Saved.DefaultModel)
	assert.Equal(t, "one", read.InUse.DefaultModel)
	assert.True(t, read.RestartPending)
	assert.Empty(t, owner.Restart())
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(after), "api_key: '"+value+"'")
}

func (b *providerWorkflowBackend) CheckModels(_ context.Context, candidate *config.Config) error {
	b.defaults = append(b.defaults, candidate.DefaultModel())
	return nil
}

func (b *providerWorkflowBackend) ProviderModels(_ context.Context, provider config.ProviderEntry) ([]string, error) {
	b.provider = provider
	return []string{"one", "two"}, nil
}
