package configapply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestConfiguration_MasksLiteralsAddedAfterTheStart(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	literal := strings.Repeat("fresh", 4)
	doc := strings.Replace(f.document(t), f.literal, literal, 1)
	doc += "\nunknown_" + literal + ": true\n"
	f.write(t, doc)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.NotContains(t, configurationText(t, current), literal)
	assert.Contains(t, current.Problem, maskedText)
	_, err = f.service.Save(t.Context(), current.Revision, Change{RemoveBoxSecret: literal})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), literal)
	assert.Contains(t, err.Error(), maskedText)
	assert.Equal(t, []string{literal}, valuesIn(doc, []string{literal}), "positive control")
}

func TestConfiguration_MasksNamesInEveryDocument(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	literal := strings.Repeat("fresh", 4)
	doc := strings.Replace(f.document(t), f.literal, literal, 1)
	doc = strings.Replace(doc, "FIRST_VALUE:", "ENTRY_"+literal+":", 1)
	secrets := filepath.Join(filepath.Dir(f.path), "secrets")
	file, err := os.OpenFile(secrets, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = file.WriteString("ENTRY_" + literal + "=" + strings.Repeat("allowed", 3) + "\n")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	f.write(t, doc)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	require.NotNil(t, current.Saved)
	assert.Contains(t, current.Pending, Difference{Kind: KindBoxSecret, Name: "ENTRY_" + maskedText, Change: Added})
	assert.NotContains(t, configurationText(t, current), literal)
}

func TestConfiguration_MalformedSecretsStillAllowsAnAnswer(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	before := f.document(t)
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(f.path), "secrets"), []byte("ENTRY='\n"), 0o600))
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Nil(t, current.Saved)
	require.NotNil(t, current.InUse)
	assert.Empty(t, current.SecretNames)
	assert.Equal(t, invalidSecretsDirective, current.Problem)
	assert.False(t, current.RestartPending)
	image := "team/box:2"
	_, err = f.service.Save(t.Context(), current.Revision, Change{BoxImage: &image})
	require.Error(t, err)
	assert.Equal(t, before, f.document(t))
}

func TestConfiguration_AnInvalidRefusedFileStillReportsTheRollback(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	require.NoError(t, os.WriteFile(f.path+".refused", []byte("[broken yaml"), 0o600))
	require.NoError(t, f.service.Booted(f.revision(t), true))
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.True(t, current.RolledBack)
	assert.Empty(t, current.Refused)
}

func TestSave_AnInvalidFileCannotBeRepairedByAChange(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	doc := strings.Replace(f.document(t), "team/box:1", "-bad", 1)
	f.write(t, doc)
	before, err := os.ReadDir(filepath.Dir(f.path))
	require.NoError(t, err)
	image := "team/box:2"
	_, err = f.service.Save(t.Context(), config.RevisionOf([]byte(doc)), Change{BoxImage: &image})
	require.Error(t, err)
	assert.Equal(t, doc, f.document(t))
	after, err := os.ReadDir(filepath.Dir(f.path))
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestSave_AMaskedValueIsRefusedEvenBesideAnExistingMask(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, f.document(t)+"# [REDACTED]\n")
	before := f.document(t)
	image := maskedText + "/box"
	_, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image})
	require.ErrorIs(t, err, errMasked)
	assert.Equal(t, before, f.document(t))
}

func TestDiscard_RestoresAnExistingMaskInTheBootedBytes(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	booted := f.document(t) + "# [REDACTED]\n"
	f.write(t, booted)
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(booted)), false))
	f.write(t, strings.Replace(strings.TrimSuffix(booted, "# [REDACTED]\n"), "team/box:1", "team/box:2", 1))
	_, err := f.service.Discard(t.Context(), f.revision(t))
	require.NoError(t, err)
	assert.Equal(t, booted, f.document(t))
	assert.Empty(t, f.service.Restart())
}

func TestApply_ACommentDoesNotRestartAndAStaleRevisionIsAlwaysStale(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	old := f.revision(t)
	f.write(t, f.document(t)+"# a comment\n")
	require.ErrorIs(t, f.service.Apply(t.Context(), old), ErrStale)
	require.ErrorIs(t, f.service.Apply(t.Context(), f.revision(t)), errApplied)
	assert.Empty(t, f.service.Restart())
}

func TestConfiguration_AnotherTagOrderDoesNotWait(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	doc := strings.Replace(f.document(t), "    provider: main", "    provider: main\n    tags: [one, two]", 1)
	f.write(t, doc)
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(doc)), false))
	f.write(t, strings.Replace(doc, "[one, two]", "[two, one]", 1))
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
}

func TestMask_KeepsCredentialsFromEveryCopy(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	first := strings.Repeat("first", 4)
	second := strings.Repeat("second", 4)
	mask := f.service.mask(config.Secrets{"ENTRY": first}, []byte("api_key: "+second))
	assert.Equal(t, maskedText+" "+maskedText, mask(first+" "+second))
	assert.Equal(t, []string{first, second}, valuesIn(first+" "+second, []string{first, second}), "positive control")
}

func TestConfiguration_MasksBlockCredentialsAddedAfterTheStart(t *testing.T) {
	for _, form := range []string{">-\n      ", "|-\n      ", "!!str "} {
		t.Run(form, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			literal := strings.Repeat("fresh", 4)
			doc := strings.Replace(f.document(t), "\""+f.literal+"\"   # typed here on purpose", form+literal, 1)
			doc = strings.Replace(doc, "team/box:1", literal+"/box", 1)
			f.write(t, doc)
			current, err := f.service.Configuration()
			require.NoError(t, err)
			require.NotNil(t, current.Saved)
			assert.Equal(t, maskedText+"/box", current.Saved.BoxImage)
			assert.NotContains(t, configurationText(t, current), literal)
			assert.Equal(t, []string{literal}, valuesIn(doc, []string{literal}), "positive control")
		})
	}
}

func TestConfiguration_MasksAComposedCredentialAddedAfterTheStart(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	suffix := strings.Repeat("tail", 2)
	value := f.secrets["SECOND_VALUE"] + suffix
	document := strings.Replace(f.document(t), f.literal, "${SECOND_VALUE}"+suffix, 1)
	document = strings.Replace(document, "team/box:1", value+"/box", 1)
	f.write(t, document)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	require.NotNil(t, current.Saved)
	assert.Equal(t, maskedText+"/box", current.Saved.BoxImage)
	assert.Equal(t, []string{value}, valuesIn(document, []string{value}), "positive control")
}

func configurationText(t *testing.T, current Configuration) string {
	t.Helper()
	data, err := json.Marshal(current)
	require.NoError(t, err)
	return string(data)
}
