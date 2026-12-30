package configapply

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestConfiguration_ProviderAndModelSettingsAreServedAsWritten(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	address := "https://operator:password@models.example.com/v1?query=" + f.literal
	name := "main_" + f.literal
	id := "claude-" + f.literal
	document := strings.ReplaceAll(f.document(t), "main", name)
	document = strings.ReplaceAll(document, "claude-one", id)
	document = strings.Replace(
		document,
		"    driver: anthropic\n",
		"    driver: anthropic\n    base_url: "+address+"\n    sa_file: /accounts/"+f.literal+"\n    catalog: "+f.literal+"\n",
		1,
	)
	document = strings.Replace(
		document,
		"    provider: "+name+"\n",
		"    provider: "+name+"\n    tags: ["+f.literal+"]\n",
		1,
	)
	f.write(t, document)
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(document)), false))
	current, err := f.service.Configuration()
	require.NoError(t, err)
	for _, settings := range []*Settings{current.Saved, current.InUse} {
		require.NotNil(t, settings)
		assert.Equal(
			t,
			[]Provider{
				{
					Name:      name,
					Driver:    "anthropic",
					BaseURL:   &address,
					SAFile:    new("/accounts/" + f.literal),
					Catalog:   &f.literal,
					KeyInFile: true,
				},
			},
			settings.Providers,
		)
		assert.Equal(t, []Model{{ID: id, Provider: name, Tags: []string{f.literal}}}, settings.Models)
		assert.Equal(t, id, settings.DefaultModel)
	}
	_, err = f.service.Save(
		t.Context(),
		current.Revision,
		Change{PutProvider: &Provider{Name: name, Driver: "anthropic", BaseURL: &address}},
		noCheck,
	)
	require.NoError(t, err, "addresses with userinfo or a query can be saved")
	assert.Contains(t, f.document(t), `api_key: "`+f.literal+`" # typed here on purpose`)
}

func TestProviderEntry_AndCatalogRefusalsUseTheExistingMask(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	before := f.document(t)
	f.write(t, strings.Replace(before, f.literal, "${MISSING_"+f.literal+"}", 1))
	bad := Provider{Name: "main", Driver: "anthropic"}
	_, err := f.service.ProviderEntry(bad)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), f.literal)
	f.write(t, before)
	check := func(_ context.Context, _ *config.Config) error { return fmt.Errorf("catalog refused %s", f.literal) }
	_, err = f.service.Save(t.Context(), f.revision(t), Change{DefaultModel: "claude-one"}, check)
	require.ErrorContains(t, err, "[REDACTED]")
	assert.NotContains(t, err.Error(), f.literal)
}

func TestSave_APickedProviderKeyUsesTheSameEligibilityAsItsOfferedName(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.NotContains(t, current.ProviderKeyNames, "SHORT")
	assert.Contains(t, current.ProviderKeyNames, "SECOND_VALUE")
	for _, name := range []string{"SHORT", "NOWHERE", "FIRST_VALUE"} {
		_, err := f.service.Save(
			t.Context(),
			f.revision(t),
			Change{PutProvider: &Provider{Name: "main", Driver: "anthropic", KeySecret: &name}},
			noCheck,
		)
		require.Error(t, err)
		_, err = f.service.ProviderEntry(Provider{Name: "main", Driver: "anthropic", KeySecret: &name})
		require.Error(t, err)
	}
	name := "SECOND_VALUE"
	_, err = f.service.Save(
		t.Context(),
		f.revision(t),
		Change{PutProvider: &Provider{Name: "main", Driver: "anthropic", KeySecret: &name}},
		noCheck,
	)
	require.NoError(t, err)
	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.Contains(t, current.ProviderKeyNames, name, "an already used provider key can still be picked")
	assert.NotContains(t, current.SecretNames, name, "provider values remain unavailable to boxes")
	assert.False(t, current.Saved.Providers[0].KeyInFile)
}

func TestProviderChange_KeepsAnExistingShortKeyButChecksAnotherName(t *testing.T) {
	for _, act := range []string{"save", "connection"} {
		t.Run(act, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			f.write(t, strings.Replace(f.document(t), `"`+f.literal+`"`, "${SHORT}", 1))
			change := Provider{Name: "main", Driver: "anthropic", KeySecret: new("SHORT"), Catalog: new("anthropic")}
			if act == "save" {
				_, err := f.service.Save(t.Context(), f.revision(t), Change{PutProvider: &change}, noCheck)
				require.NoError(t, err)
			} else {
				entry, err := f.service.ProviderEntry(change)
				require.NoError(t, err)
				assert.Equal(t, f.secrets["SHORT"], entry.APIKey)
			}

			change.KeySecret = new("NOWHERE")
			_, err := f.service.Save(t.Context(), f.revision(t), Change{PutProvider: &change}, noCheck)
			require.Error(t, err)
			_, err = f.service.ProviderEntry(change)
			require.Error(t, err, "the comparison must use the file before the change")
		})
	}
}
