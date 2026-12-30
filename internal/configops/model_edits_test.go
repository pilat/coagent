package configops

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

func TestPutModel_KeepsRoutingCommentsAndOtherSections(t *testing.T) {
	t.Parallel()
	doc := "# outside\nprojects_root: /srv/mine\nmodels:\n  # chosen\n  - timeout_sec: 30 # patience\n    id: 'one' # identity\n    openrouter_config: {sort: price} # routing\n    provider: main\n    tags: [fast] # labels\n\n# next\nbox: {image: mine}\n"
	out, err := PutModel([]byte(doc), ModelEdit{ID: "one", Provider: "other", TimeoutSec: 60, Tags: []string{"fast"}})
	require.NoError(t, err)
	for _, text := range []string{"# outside\nprojects_root: /srv/mine\n", "# chosen", "timeout_sec: 60 # patience", "id: 'one' # identity", "openrouter_config: {sort: price} # routing", "tags: [fast] # labels", "\n# next\nbox: {image: mine}\n"} {
		assert.Contains(t, string(out), text)
	}
}

func TestPutModel_TextStaysTextAndTheDefaultMovesToTheHead(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"123", "true"} {
		out, err := PutModel(
			[]byte("models:\n  - id: first\n    provider: main\n"),
			ModelEdit{ID: id, Provider: "false", Tags: []string{"123", "true"}},
		)
		require.NoError(t, err)
		var parsed struct {
			Models []struct {
				ID       string   `yaml:"id"`
				Provider string   `yaml:"provider"`
				Tags     []string `yaml:"tags"`
			} `yaml:"models"`
		}
		require.NoError(t, yaml.Unmarshal(out, &parsed))
		assert.Equal(t, "first", parsed.Models[0].ID)
		assert.Equal(t, id, parsed.Models[1].ID)
		assert.Equal(t, "false", parsed.Models[1].Provider)
		assert.Equal(t, []string{"123", "true"}, parsed.Models[1].Tags)
		node := topSection(out, "models").Content[1]
		for _, field := range []string{"id", "provider"} {
			_, value := mappingEntry(node, field)
			assert.Equal(t, "!!str", value.ShortTag())
		}
		_, tags := mappingEntry(node, "tags")
		for _, tag := range tags.Content {
			assert.Equal(t, "!!str", tag.ShortTag())
		}
		out, err = SetDefaultModel(out, id)
		require.NoError(t, err)
		require.NoError(t, yaml.Unmarshal(out, &parsed))
		assert.Equal(t, id, parsed.Models[0].ID)
	}
}

func TestPutModel_AnEmptySectionAcceptsItsFirstModelAndKeepsItsLast(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{"", "models:\n", "models: []\n"} {
		out, err := PutModel([]byte(doc), ModelEdit{ID: "first", Provider: "main"})
		require.NoError(t, err)
		_, err = RemoveModel(out, "first")
		require.ErrorContains(t, err, "add another model first")
	}
}

func TestPutProvider_RefusesAKeyWithoutRepeatingItAndKeepsAnOmittedKey(t *testing.T) {
	t.Parallel()
	literal := strings.Repeat("inline", 3)
	doc := "providers:\n  main:\n    driver: openai\n    api_key: '" + literal + "' # keep this\n"
	out, err := PutProvider([]byte(doc), ProviderEdit{Name: "main", Driver: "openai"})
	require.NoError(t, err)
	assert.Equal(t, doc, string(out))
	bad := "bad-" + literal
	_, err = PutProvider(out, ProviderEdit{Name: "main", Driver: "openai", KeySecret: &bad})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), bad)
	for _, value := range []string{"", "${}", "${ONE}${TWO}", "prefix${ONE}", "${ONE}tail"} {
		_, ok := config.ReferenceName(value)
		assert.False(t, ok, value)
	}
	name, ok := config.ReferenceName("${_ONE_2}")
	assert.True(t, ok)
	assert.Equal(t, "_ONE_2", name)
}

func TestRestoreModel_ReturnsToItsPlaceAmongSurvivorsAndReplacesChanges(t *testing.T) {
	t.Parallel()
	source := []byte(
		"models:\n  - id: a\n    provider: main\n  - id: b\n    provider: main\n  - id: c\n    provider: main\n    openrouter_config: {sort: price} # routing\n  - id: d\n    provider: main\n",
	)
	out, err := RemoveModel(source, "b")
	require.NoError(t, err)
	out, err = RemoveModel(out, "c")
	require.NoError(t, err)
	out, err = RestoreModel(out, source, "c")
	require.NoError(t, err)
	assert.Less(t, strings.Index(string(out), "id: c"), strings.Index(string(out), "id: d"))
	out, err = PutModel(out, ModelEdit{ID: "c", Provider: "changed"})
	require.NoError(t, err)
	out, err = RestoreModel(out, source, "c")
	require.NoError(t, err)
	assert.NotContains(t, string(out), "changed")
	assert.Contains(t, string(out), "openrouter_config: {sort: price} # routing")
}

func TestRestoreProvider_KeepsEverySourceCommentAndTheLiteralKey(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("invented", 3)
	source := []byte(
		"providers:\n  # original\n  main: # source\n    driver: openai\n    api_key: '" + value + "' # original key\n",
	)
	changed := []byte("providers:\n  # replaced\n  main: # changed\n    driver: anthropic\n    api_key: ${OTHER}\n")
	out, err := RestoreProvider(changed, source, "main")
	require.NoError(t, err)
	assert.Equal(t, string(source), string(out))
	out, err = RemoveProvider(out, "main")
	require.NoError(t, err)
	out, err = RestoreProvider(out, source, "main")
	require.NoError(t, err)
	assert.Equal(t, string(source), string(out))
}

func TestRestoreModel_KeepsTheNewDefaultAndPrecedesNewModels(t *testing.T) {
	t.Parallel()
	source := []byte(
		"models:\n  - id: a\n    provider: main\n  - id: b\n    provider: main\n  - id: c\n    provider: main\n",
	)
	for _, defaultID := range []string{"a", "c"} {
		out, err := SetDefaultModel(source, defaultID)
		require.NoError(t, err)
		out, err = RemoveModel(out, "b")
		require.NoError(t, err)
		if defaultID == "a" {
			out, err = RemoveModel(out, "c")
			require.NoError(t, err)
		}
		out, err = PutModel(out, ModelEdit{ID: "new", Provider: "main"})
		require.NoError(t, err)
		out, err = RestoreModel(out, source, "b")
		require.NoError(t, err)
		assert.Less(t, strings.Index(string(out), "id: a"), strings.Index(string(out), "id: b"))
		assert.Less(t, strings.Index(string(out), "id: b"), strings.Index(string(out), "id: new"))
		assert.Equal(t, 0, modelIndex(topSection(out, "models"), defaultID))
	}
}
