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

func noCheck(context.Context, *config.Config) error { return nil }

func TestSave_PutsAProviderByTheNameOfItsKey(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	added := Provider{
		Name: "second", Driver: "openai", KeySecret: new("SECOND_VALUE"), BaseURL: new("https://models.example.com/v1"),
	}

	saved, err := f.service.Save(t.Context(), f.revision(t), Change{PutProvider: &added}, noCheck)
	require.NoError(t, err)
	assert.Contains(t, f.document(t), "    api_key: ${SECOND_VALUE}\n")

	// The first provider's key stands in the file: a change of another field keeps it, and nothing shows it.
	saved, err = f.service.Save(t.Context(), saved,
		Change{PutProvider: &Provider{Name: "main", Driver: "anthropic", Catalog: new("anthropic")}}, noCheck)
	require.NoError(t, err)
	assert.Contains(t, f.document(t), `api_key: "`+f.literal+`" # typed here on purpose`)

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, []Provider{
		{Name: "main", Driver: "anthropic", Catalog: new("anthropic"), KeyInFile: true},
		added,
	}, current.Saved.Providers)

	entry, err := f.service.ProviderEntry(Provider{Name: "second", Driver: "openai"})
	require.NoError(t, err)
	assert.Equal(t, f.secrets["SECOND_VALUE"], entry.APIKey, "the server itself resolves the key")

	_, err = f.service.Save(t.Context(), saved, Change{RemoveProvider: "main"}, noCheck)
	require.ErrorContains(t, err, `model "claude-one" references unknown provider "main"`)
	_, err = f.service.Save(t.Context(), saved, Change{RemoveProvider: "second"}, noCheck)
	require.NoError(t, err)
}

func TestSave_RefusesAKeyInPlaceOfItsNameWithoutRepeatingIt(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	before := f.document(t)
	pasted := "ab-" + f.secrets["SECOND_VALUE"]

	for name, provider := range map[string]Provider{
		"key": {Name: "main", Driver: "anthropic", KeySecret: &pasted},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.service.Save(t.Context(), f.revision(t), Change{PutProvider: &provider}, noCheck)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), pasted)
			assert.NotContains(t, err.Error(), f.secrets["SECOND_VALUE"])
			_, err = f.service.ProviderEntry(provider)
			require.Error(t, err)
			assert.Equal(t, before, f.document(t))
		})
	}
}

func TestSave_TheDefaultIsTheModelARunWithoutAChoiceGets(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	saved, err := f.service.Save(
		t.Context(),
		f.revision(t),
		Change{
			PutModel: &Model{ID: "claude-two", Provider: "main", Tags: []string{"fast"}, TimeoutSec: 90},
		},
		noCheck,
	)
	require.NoError(t, err)
	saved, err = f.service.Save(t.Context(), saved, Change{DefaultModel: "claude-two"}, noCheck)
	require.NoError(t, err)

	current, err := f.service.Configuration()
	require.NoError(t, err)

	booted, err := config.ParseAndResolve([]byte(f.document(t)), f.secrets)
	require.NoError(t, err)
	assert.Equal(t, "claude-two", current.Saved.DefaultModel)
	assert.Equal(t, config.RunningModel(&config.Config{UnifiedConfig: booted}, ""), current.Saved.DefaultModel)
	assert.Equal(t, 90, booted.Models[0].TimeoutSec)

	saved, err = f.service.Save(t.Context(), saved, Change{RemoveModel: "claude-one"}, noCheck)
	require.NoError(t, err)
	_, err = f.service.Save(t.Context(), saved, Change{RemoveModel: "claude-two"}, noCheck)
	require.ErrorContains(t, err, "add another model first")
}

func TestSave_AModelTheCatalogDoesNotKnowIsNotWritten(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	before := f.document(t)
	refuse := func(_ context.Context, candidate *config.Config) error {
		assert.Len(t, candidate.UnifiedConfig.Models, 2)

		return assert.AnError
	}

	_, err := f.service.Save(t.Context(), f.revision(t),
		Change{PutModel: &Model{ID: "claude-typo", Provider: "main"}}, refuse)
	require.ErrorContains(t, err, assert.AnError.Error())
	assert.Equal(t, before, f.document(t))

	image := "team/box:2"
	_, err = f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image}, refuse)
	require.NoError(t, err, "a change of the boxes does not ask the catalog")
}

func TestSave_AHandEditDuringTheCatalogCheckWins(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	byHand := f.document(t) + "# meanwhile\n"
	slow := func(context.Context, *config.Config) error {
		f.write(t, byHand)

		return nil
	}

	_, err := f.service.Save(t.Context(), f.revision(t), Change{DefaultModel: "claude-one"}, slow)
	require.ErrorIs(t, err, ErrStale)
	assert.Equal(t, byHand, f.document(t))
}

func TestConfiguration_HidesAKeyThatIsMoreThanOneReference(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	for _, key := range []string{"${FIRST_VALUE}-mixed-${SECOND_VALUE}", "x${FIRST_VALUE}"} {
		f.write(t, strings.Replace(operatorDocument, `"LITERAL"`, `"`+key+`"`, 1))
		current, err := f.service.Configuration()
		require.NoError(t, err)
		assert.Nil(t, current.Saved.Providers[0].KeySecret, key)
		assert.True(t, current.Saved.Providers[0].KeyInFile, key)
	}
}

func TestSave_PutsBackAProviderAndAModelExactlyAsTheServerUsesThem(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(
		f.document(t),
		"  - id: claude-one\n    provider: main\n",
		"  - id: claude-one\n    provider: main\n  - id: claude-two\n    provider: main\n    openrouter_config: {sort: price}\n"+
			"  - id: claude-three\n    provider: spare\n",
		1,
	))
	f.write(t, strings.Replace(f.document(t), "\nmodels:",
		"  spare:\n    driver: anthropic\n    api_key: "+strings.Repeat("spared", 2)+"\n\nmodels:", 1))
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(f.document(t))), false))
	inUse, err := config.ParseUnifiedConfig([]byte(f.document(t)))
	require.NoError(t, err)

	saved := f.revision(t)
	for _, change := range []Change{{RemoveModel: "claude-three"}, {RemoveProvider: "spare"}, {RemoveModel: "claude-two"}} {
		saved, err = f.service.Save(t.Context(), saved, change, noCheck)
		require.NoError(t, err)
	}

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, []Difference{
		{Kind: KindProvider, Name: "spare", Change: Removed},
		{Kind: KindModel, Name: "claude-three", Change: Removed},
		{Kind: KindModel, Name: "claude-two", Change: Removed},
	}, current.Pending)
	assert.True(t, current.InUse.Providers[1].KeyInFile)
	assert.NotContains(t, fmt.Sprintf("%+v %+v", current, *current.InUse), strings.Repeat("spared", 2))

	for _, change := range []Change{{RestoreProvider: "spare"}, {RestoreModel: "claude-two"}, {RestoreModel: "claude-three"}} {
		saved, err = f.service.Save(t.Context(), saved, change, noCheck)
		require.NoError(t, err)
	}

	restored, err := config.ParseUnifiedConfig([]byte(f.document(t)))
	require.NoError(t, err)
	assert.Equal(t, inUse, restored)

	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending, "nothing is left to wait for")

	_, err = f.service.Save(t.Context(), saved, Change{RestoreProvider: "nowhere"}, noCheck)
	require.Error(t, err)
}

func TestSave_PuttingBackAModelKeepsTheChosenDefault(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(f.document(t), "    provider: main\n",
		"    provider: main\n    tags: [fast, cheap]\n  - id: claude-two\n    provider: main\n", 1))
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(f.document(t))), false))

	saved := f.revision(t)
	for _, change := range []Change{{DefaultModel: "claude-two"}, {RemoveModel: "claude-one"}, {RestoreModel: "claude-one"}} {
		next, err := f.service.Save(t.Context(), saved, change, noCheck)
		require.NoError(t, err)

		saved = next
	}

	turned := Model{ID: "claude-one", Provider: "main", Tags: []string{"cheap", "fast"}}
	_, err := f.service.Save(t.Context(), saved, Change{PutModel: &turned}, noCheck)
	require.NoError(t, err)

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, "claude-two", current.Saved.DefaultModel)
	assert.Equal(t, []Difference{{Kind: KindDefaultModel, Change: Changed}}, current.Pending)
}
