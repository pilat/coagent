package configops

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const anchoredProviders = `providers:
  first: &first {driver: openai, api_key: "${ONE}", base_url: https://first.example.com}
  second: {<<: *first, base_url: https://second.example.com}
`

const anchoredModels = `models:
  - &first {id: first, provider: main, tags: [fast]}
  - {<<: *first, id: second, provider: other}
`

const providerAnchorRefusal = "the edit would also change another provider through a YAML anchor; edit config.yaml on the server"

const modelAnchorRefusal = "the edit would also change another model through a YAML anchor; edit config.yaml on the server"

func TestEntryEdit_RefusesChangesToAnotherEntryThroughAnAnchor(t *testing.T) {
	for _, test := range []struct {
		name, refusal string
		edit          func() ([]byte, error)
	}{
		{name: "put provider", refusal: providerAnchorRefusal, edit: func() ([]byte, error) {
			return PutProvider([]byte(anchoredProviders), ProviderEdit{Name: "first", Driver: "openai", KeySecret: new("TWO")})
		}},
		{name: "restore provider", refusal: providerAnchorRefusal, edit: func() ([]byte, error) {
			from := strings.ReplaceAll(anchoredProviders, "${ONE}", "${TWO}")
			return RestoreProvider([]byte(anchoredProviders), []byte(from), "first")
		}},
		{name: "remove provider", refusal: sectionShapeError(providersSection).Error(), edit: func() ([]byte, error) {
			return RemoveProvider([]byte(anchoredProviders), "first")
		}},
		{name: "put model", refusal: modelAnchorRefusal, edit: func() ([]byte, error) {
			return PutModel([]byte(anchoredModels), ModelEdit{ID: "first", Provider: "main", Tags: []string{"changed"}})
		}},
		{name: "restore model", refusal: modelAnchorRefusal, edit: func() ([]byte, error) {
			from := strings.ReplaceAll(anchoredModels, "[fast]", "[changed]")
			return RestoreModel([]byte(anchoredModels), []byte(from), "first")
		}},
		{name: "remove model", refusal: sectionShapeError(modelsSection).Error(), edit: func() ([]byte, error) {
			return RemoveModel([]byte(anchoredModels), "first")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			out, err := test.edit()
			require.EqualError(t, err, test.refusal)
			assert.Nil(t, out)
		})
	}
}

func TestEntryEdit_NumericProviderNamesCannotBypassTheAnchorGuard(t *testing.T) {
	t.Parallel()
	doc := strings.Replace(anchoredProviders, "first:", "123:", 1)
	out, err := PutProvider([]byte(doc), ProviderEdit{Name: "123", Driver: "openai", KeySecret: new("TWO")})
	require.EqualError(t, err, providerAnchorRefusal)
	assert.Nil(t, out)
}

func TestEntryEdit_NumericModelIDsAllowIndependentChanges(t *testing.T) {
	doc := []byte("models:\n  - {id: first, provider: main}\n  - {id: 123, provider: main}\n")
	for _, test := range []struct {
		name string
		edit func() ([]byte, error)
	}{
		{name: "edit numeric", edit: func() ([]byte, error) {
			return PutModel(doc, ModelEdit{ID: "123", Provider: "main", Tags: []string{"fast"}})
		}},
		{name: "edit other", edit: func() ([]byte, error) {
			return PutModel(doc, ModelEdit{ID: "first", Provider: "main", Tags: []string{"fast"}})
		}},
		{name: "move to front", edit: func() ([]byte, error) {
			return SetDefaultModel(doc, "123")
		}},
		{name: "remove numeric", edit: func() ([]byte, error) {
			return RemoveModel(doc, "123")
		}},
		{name: "remove other", edit: func() ([]byte, error) {
			return RemoveModel(doc, "first")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := test.edit()
			require.NoError(t, err)
		})
	}
}

func TestEntryEdit_AllowsAnOverrideAndAnEditOfTheInheritingEntry(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func() ([]byte, error)
	}{
		{name: "overridden provider address", edit: func() ([]byte, error) {
			return PutProvider([]byte(anchoredProviders), ProviderEdit{Name: "first", Driver: "openai", BaseURL: new("https://changed.example.com")})
		}},
		{name: "inheriting provider", edit: func() ([]byte, error) {
			return PutProvider([]byte(anchoredProviders), ProviderEdit{Name: "second", Driver: "openai", KeySecret: new("TWO")})
		}},
		{name: "overridden model provider", edit: func() ([]byte, error) {
			return PutModel([]byte(anchoredModels), ModelEdit{ID: "first", Provider: "changed", Tags: []string{"fast"}})
		}},
		{name: "inheriting model", edit: func() ([]byte, error) {
			return PutModel([]byte(anchoredModels), ModelEdit{ID: "second", Provider: "other", Tags: []string{"changed"}})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := test.edit()
			require.NoError(t, err)
		})
	}
}

func TestPutModel_TagEditKeepsTheExactProviderReference(t *testing.T) {
	t.Parallel()
	doc := "models:\n  - id: one\n    provider: ' main ' # keep this\n    tags: [old]\n"
	out, err := PutModel([]byte(doc), ModelEdit{ID: "one", Provider: " main ", Tags: []string{"new"}})
	require.NoError(t, err)
	assert.Contains(t, string(out), "provider: ' main ' # keep this")
}

func TestRestoreProvider_ReturnsAmongItsSurvivingNeighbours(t *testing.T) {
	source := []byte(
		"providers:\n  # first provider\n  a: {driver: openai}\n  # kept with b\n  b: {driver: openai} # its comment\n  c: {driver: openai}\n  d: {driver: openai}\n",
	)
	for _, removed := range [][]string{{"a"}, {"b"}, {"b", "c"}} {
		t.Run(strings.Join(removed, " "), func(t *testing.T) {
			t.Parallel()
			out := source
			for _, name := range removed {
				var err error
				out, err = RemoveProvider(out, name)
				require.NoError(t, err)
			}
			out, err := PutProvider(out, ProviderEdit{Name: "new", Driver: "openai"})
			require.NoError(t, err)
			for _, name := range slices.Backward(removed) {
				out, err = RestoreProvider(out, source, name)
				require.NoError(t, err)
			}
			var names []string
			section := topSection(out, providersSection)
			for i := 0; i < len(section.Content); i += 2 {
				names = append(names, section.Content[i].Value)
			}
			assert.Equal(t, []string{"a", "b", "c", "d", "new"}, names)
			assert.Contains(t, string(out), "# kept with b\n  b: {driver: openai} # its comment")
		})
	}
}
