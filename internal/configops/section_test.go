package configops

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetBoxImage_KeepsWhatTheOperatorWroteElsewhere(t *testing.T) {
	for name, test := range map[string]struct{ before, after string }{
		"no file yet":            {"", "box:\n  image: team/box\n"},
		"no section":             {"models: []\n", "models: []\nbox:\n  image: team/box\n"},
		"no final newline":       {"projects_root: /srv", "projects_root: /srv\nbox:\n  image: team/box\n"},
		"empty section":          {"box:\nmodels: []\n", "box:\n  image: team/box\nmodels: []\n"},
		"empty with a comment":   {"box: # later\nmodels: []\n", "box: # later\n  image: team/box\nmodels: []\n"},
		"comment of the next":    {"box:\n  image: a\n\n# the models\nmodels: []\n", "box:\n  image: team/box\n\n# the models\nmodels: []\n"},
		"comment in the section": {"box:\n  # why\n  image: a # here\n", "box:\n  # why\n  image: team/box # here\n"},
		"carriage returns":       {"box:\r\n  image: a\r\nmodels: []\r\n", "box:\r\n  image: team/box\r\nmodels: []\r\n"},
		"quoted key":             {"\"box\":\n  \"image\": \"a\"\nmodels: []\n", "\"box\":\n  \"image\": \"team/box\"\nmodels: []\n"},
		"flow section":           {"box: {image: a}\nmodels: []\n", "box: {image: team/box}\nmodels: []\n"},
		"last without newline":   {"models: []\nbox:\n  image: a", "models: []\nbox:\n  image: team/box\n"},
		"document marks":         {"---\nbox:\n  image: a\n", "---\nbox:\n  image: team/box\n"},
		"text over lines":        {"projects_root: >-\n  /srv/a\n  # b\nbox:\n  image: a\n", "projects_root: >-\n  /srv/a\n  # b\nbox:\n  image: team/box\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := SetBoxImage([]byte(test.before), "team/box")
			require.NoError(t, err)
			assert.Equal(t, test.after, string(out))
		})
	}
}

func TestSetBoxImage_RefusesAFileItCannotCut(t *testing.T) {
	for name, before := range map[string]string{
		"flow document":       "{box: {image: a}, models: []}\n",
		"alias of another":    "models: &shared []\nbox:\n  secrets: *shared\n",
		"anchor used outside": "box: &shared\n  image: a\nbrowser: *shared\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := SetBoxImage([]byte(before), "team/box")
			if err == nil {
				t.Logf("accepted:\n%s", out)
			}
			require.ErrorContains(t, err, "edit it on the server")
		})
	}
}

func TestBoxSecrets_AddChangeAndRemoveTheLast(t *testing.T) {
	t.Parallel()
	doc := "# mine\nmodels: []\n\n# boxes\nbox:\n  secrets:\n    ONE: [a.example.com]\n"
	out, err := PutBoxSecret([]byte(doc), "TWO", []string{"b.example.com", "c.example.com"})
	require.NoError(t, err)
	assert.Equal(t, doc+"    TWO:\n      - b.example.com\n      - c.example.com\n", string(out))

	out, err = RemoveBoxSecret(out, "ONE")
	require.NoError(t, err)
	out, err = RemoveBoxSecret(out, "TWO")
	require.NoError(t, err)
	assert.Equal(t, "# mine\nmodels: []\n\n# boxes\n", string(out))
	assert.NotContains(t, string(out), "box:")
}

func TestPutBoxSecret_EqualHostsKeepTheirComments(t *testing.T) {
	t.Parallel()
	doc := "box:\n  secrets:\n    ENTRY: # allowed hosts\n      - api.example.com # requests\n      - files.example.com # uploads\n"
	out, err := PutBoxSecret([]byte(doc), "ENTRY", []string{"api.example.com", "files.example.com"})
	require.NoError(t, err)
	assert.Equal(t, doc, string(out))
}
