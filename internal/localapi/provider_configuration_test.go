package localapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestConfigurationService_ProviderPresenceAndKeyInFile(t *testing.T) {
	t.Parallel()
	for _, present := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "empty"}[present], func(t *testing.T) {
			t.Parallel()
			var value *string
			if present {
				empty := ""
				value = &empty
			}
			entry := controllerapi.ProviderInfo{
				Name:      "main",
				Driver:    "openai",
				KeySecret: value,
				BaseURL:   value,
				SAFile:    value,
				Catalog:   value,
				KeyInFile: true,
			}
			settings := &controllerapi.ConfigurationSettings{
				Providers: []controllerapi.ProviderInfo{entry},
				Models: []controllerapi.ConfiguredModelInfo{
					{ID: "one", Provider: "main", Tags: []string{"fast"}, TimeoutSec: 90},
				},
				DefaultModel: "one",
			}
			stub := &configurationStub{
				current: &controllerapi.ConfigurationInfo{
					Saved:            settings,
					InUse:            settings,
					ProviderKeyNames: []string{"AVAILABLE"},
				},
			}
			client := configurationClient(t, stub)
			got, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
			require.NoError(t, err)
			assert.Equal(t, []string{"AVAILABLE"}, got.ProviderKeyNames)
			for _, cfg := range []*coagentv1.Configuration{got.Saved, got.InUse} {
				require.Len(t, cfg.Providers, 1)
				p := cfg.Providers[0]
				assert.Equal(t, value, p.KeySecret)
				assert.Equal(t, value, p.BaseUrl)
				assert.Equal(t, value, p.SaFile)
				assert.Equal(t, value, p.Catalog)
				assert.True(t, p.KeyInFile)
				assert.Equal(t, "one", cfg.DefaultModel)
				assert.Equal(t, int32(90), cfg.Models[0].TimeoutSeconds)
				assert.Equal(t, []string{"fast"}, cfg.Models[0].Tags)
			}
			_, err = client.ChangeConfiguration(
				t.Context(),
				&coagentv1.ChangeConfigurationRequest{
					Revision: "opened",
					Change:   &coagentv1.ChangeConfigurationRequest_PutProvider{PutProvider: got.Saved.Providers[0]},
				},
			)
			require.NoError(t, err)
			entry.KeyInFile = false
			assert.Equal(t, &entry, stub.change.PutProvider, "a read-only key mark is ignored")
			assert.Equal(t, "opened", stub.revision)
			ids, err := client.ListProviderModels(
				t.Context(),
				&coagentv1.ListProviderModelsRequest{Provider: got.Saved.Providers[0]},
			)
			require.NoError(t, err)
			assert.Equal(t, []string{"one", "two"}, ids.ModelIds)
			assert.Equal(t, entry, stub.provider)
		})
	}
}

func TestConfigurationService_ForwardsEveryModelAndProviderAct(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		req  *coagentv1.ChangeConfigurationRequest
		want controllerapi.ConfigurationChange
	}{
		{name: "remove provider", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_RemoveProvider{RemoveProvider: "main"}}, want: controllerapi.ConfigurationChange{RemoveProvider: "main"}},
		{name: "restore provider", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_RestoreProvider{RestoreProvider: "main"}}, want: controllerapi.ConfigurationChange{RestoreProvider: "main"}},
		{name: "put model", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_PutModel{PutModel: &coagentv1.ConfiguredModel{Id: "one", Provider: "main", Tags: []string{"fast"}, TimeoutSeconds: 90}}}, want: controllerapi.ConfigurationChange{PutModel: &controllerapi.ConfiguredModelInfo{ID: "one", Provider: "main", Tags: []string{"fast"}, TimeoutSec: 90}}},
		{name: "remove model", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_RemoveModel{RemoveModel: "one"}}, want: controllerapi.ConfigurationChange{RemoveModel: "one"}},
		{name: "restore model", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_RestoreModel{RestoreModel: "one"}}, want: controllerapi.ConfigurationChange{RestoreModel: "one"}},
		{name: "default", req: &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_DefaultModel{DefaultModel: "one"}}, want: controllerapi.ConfigurationChange{DefaultModel: "one"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stub := &configurationStub{}
			test.req.Revision = "opened"
			got, err := configurationClient(t, stub).ChangeConfiguration(t.Context(), test.req)
			require.NoError(t, err)
			assert.Equal(t, test.want, stub.change)
			assert.Equal(t, "opened", stub.revision)
			assert.Equal(t, "written-revision", got.Revision)
		})
	}
}
