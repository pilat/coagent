package configapply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

const operatorDocument = `# written by hand
providers:
  main:
    driver: anthropic
    api_key: "LITERAL"   # typed here on purpose

models:
  - id: claude-one
    provider: main

# the boxes
box:
  # the team's image
  image: team/box:1
  secrets:
    FIRST_VALUE: [api.example.com]   # used by the release script

# where projects go
projects_root: /srv/projects
`

type configurationFixture struct {
	service *Service
	ops     configops.Service
	path    string
	secrets config.Secrets
	literal string
}

func TestSave_ChangesOnlyItsSectionAndWaitsForTheRestart(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	before := f.document(t)
	image := "team/box:2"

	saved, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image})
	require.NoError(t, err)

	assert.Equal(
		t,
		strings.NewReplacer("team/box:1", "team/box:2", "   # used", " # used").Replace(before),
		f.document(t),
	)

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, saved, current.Revision)
	assert.True(t, current.RestartPending)
	assert.Equal(t, image, current.Saved.BoxImage)
	require.NotNil(t, current.InUse)
	assert.Equal(t, "team/box:1", current.InUse.BoxImage)
	assert.Equal(t, []Difference{{Kind: KindBoxImage, Change: Changed}}, current.Pending)
	assert.Empty(t, f.service.Restart(), "a save restarts nothing")

	put := Change{PutBoxSecret: &BoxSecret{Name: "SECOND_VALUE", Hosts: []string{"files.example.com"}}}
	saved, err = f.service.Save(t.Context(), saved, put)
	require.NoError(t, err)
	assert.Contains(t, f.document(t), "SECOND_VALUE:\n      - files.example.com\n")

	_, err = f.service.Save(t.Context(), saved, Change{RemoveBoxSecret: "FIRST_VALUE"})
	require.NoError(t, err)
	assert.NotContains(t, f.document(t), "FIRST_VALUE")
	assert.Contains(t, f.document(t), "# where projects go\nprojects_root: /srv/projects\n")
}

func TestSave_ARefusedChangeLeavesTheDirectoryAsItWas(t *testing.T) {
	bad := "-rm"

	for name, change := range map[string]Change{
		"image":           {BoxImage: &bad},
		"missing entry":   {PutBoxSecret: &BoxSecret{Name: "NOWHERE", Hosts: []string{"api.example.com"}}},
		"unusable value":  {PutBoxSecret: &BoxSecret{Name: "SHORT", Hosts: []string{"api.example.com"}}},
		"host":            {PutBoxSecret: &BoxSecret{Name: "SECOND_VALUE", Hosts: []string{"*.example.com"}}},
		"no hosts":        {PutBoxSecret: &BoxSecret{Name: "SECOND_VALUE"}},
		"unknown removal": {RemoveBoxSecret: "NOWHERE"},
		"nothing":         {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			before := f.document(t)
			revision := f.revision(t)
			files, err := os.ReadDir(filepath.Dir(f.path))
			require.NoError(t, err)

			_, err = f.service.Save(t.Context(), revision, change)
			require.Error(t, err)
			t.Log(err)

			for _, value := range append(f.values(), f.secrets["SHORT"]) {
				assert.NotContains(t, err.Error(), value)
			}

			assert.Equal(t, before, f.document(t))
			after, err := os.ReadDir(filepath.Dir(f.path))
			require.NoError(t, err)
			assert.Len(t, after, len(files), "no backup and no marker")
		})
	}
}

func TestSave_RefusesAFileThatChangedSinceItWasRead(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	revision := f.revision(t)
	byHand := f.document(t) + "# a hand edit\n"
	f.write(t, byHand)

	image := "team/box:2"
	_, err := f.service.Save(t.Context(), revision, Change{BoxImage: &image})
	require.ErrorIs(t, err, ErrStale)
	require.ErrorIs(t, f.service.Apply(t.Context(), revision+"0"), ErrStale)
	assert.Equal(t, byHand, f.document(t))
	assert.Empty(t, f.service.Restart())

	_, err = f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image})
	require.NoError(t, err)
}

func TestConfiguration_HoldsNamesAndNoValue(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	current, err := f.service.Configuration()
	require.NoError(t, err)

	assert.False(t, current.RestartPending)
	assert.Equal(
		t,
		[]string{"FIRST_VALUE", "SECOND_VALUE"},
		current.SecretNames,
		"an entry too short to use is left out",
	)
	assert.Equal(t, []BoxSecret{{Name: "FIRST_VALUE", Hosts: []string{"api.example.com"}}}, current.Saved.BoxSecrets)

	f.write(t, f.document(t)+"unknown: "+f.literal+f.secrets["SECOND_VALUE"]+"\nmodels: 3\n")
	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.Nil(t, current.Saved)
	assert.NotEmpty(t, current.Problem)
	assert.Empty(t, valuesIn(configurationText(t, current), f.values()))

	_, err = f.service.Discard(t.Context(), current.Revision)
	require.NoError(t, err, "the way back from a broken file")
	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
}

func TestConfiguration_ApplyRestartsOnceAndAFailedBootReturnsToTheLastBootedFile(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	booted := f.document(t)
	require.ErrorIs(t, f.service.Apply(t.Context(), f.revision(t)), errApplied)

	f.write(t, strings.Replace(booted, "claude-one", "claude-typo", 1))

	image := "team/box:2"
	saved, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image})
	require.NoError(t, err)
	require.NoError(t, f.service.Apply(t.Context(), saved))
	assert.Len(t, f.service.Restart(), 1)

	_, err = f.service.Save(t.Context(), saved, Change{RemoveBoxSecret: "FIRST_VALUE"})
	require.ErrorIs(t, err, errClaimed)

	pending, err := f.ops.LoadPending()
	require.NoError(t, err)
	outcome, err := f.ops.ResolvePending(*pending, assert.AnError)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
	assert.Equal(t, booted, f.document(t), "neither the save nor the hand edit before it survives")
}

func TestSave_RefusesAMaskedValueThatComesBack(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(f.document(t), "team/box:1", f.secrets["SECOND_VALUE"]+"/box:1", 1))
	before := f.document(t)

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, "[REDACTED]/box:1", current.Saved.BoxImage)

	image := strings.Replace(current.Saved.BoxImage, ":1", ":2", 1)
	_, err = f.service.Save(t.Context(), current.Revision, Change{BoxImage: &image})
	require.ErrorIs(t, err, errMasked)
	assert.Equal(t, before, f.document(t))
}

func newConfigurationFixture(t *testing.T) *configurationFixture {
	t.Helper()

	dir := t.TempDir()
	f := &configurationFixture{
		path:    filepath.Join(dir, "config.yaml"),
		literal: strings.Repeat("literal", 3),
		secrets: config.Secrets{
			"FIRST_VALUE": strings.Repeat(
				"first",
				4,
			),
			"SECOND_VALUE": strings.Repeat("second", 4),
			"SHORT":        strings.Repeat("abc", 1),
		},
	}

	var lines strings.Builder
	for name, value := range f.secrets {
		lines.WriteString(name + "=" + value + "\n")
	}

	secretsPath := filepath.Join(dir, "secrets")
	require.NoError(t, os.WriteFile(secretsPath, []byte(lines.String()), 0o600))
	f.write(t, strings.Replace(operatorDocument, "LITERAL", f.literal, 1))

	f.ops = configops.New(f.path, secretsPath)
	f.service = New(f.ops, []string{f.literal}, nil)
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(f.document(t))), false))

	return f
}

func (f *configurationFixture) write(t *testing.T, document string) {
	t.Helper()
	require.NoError(t, os.WriteFile(f.path, []byte(document), 0o600))
}

func (f *configurationFixture) document(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(f.path)
	require.NoError(t, err)

	return string(data)
}

func (f *configurationFixture) revision(t *testing.T) string {
	t.Helper()

	current, err := f.service.Configuration()
	require.NoError(t, err)

	return current.Revision
}

func (f *configurationFixture) values() []string {
	return []string{f.literal, f.secrets["FIRST_VALUE"], f.secrets["SECOND_VALUE"]}
}
