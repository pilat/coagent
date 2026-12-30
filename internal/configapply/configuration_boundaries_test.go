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
	_, err = f.service.Save(t.Context(), current.Revision, Change{BoxImage: &image}, noCheck)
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
	_, err = f.service.Save(t.Context(), config.RevisionOf([]byte(doc)), Change{BoxImage: &image}, noCheck)
	require.Error(t, err)
	assert.Equal(t, doc, f.document(t))
	after, err := os.ReadDir(filepath.Dir(f.path))
	require.NoError(t, err)
	assert.Equal(t, before, after)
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

func configurationText(t *testing.T, current Configuration) string {
	t.Helper()
	data, err := json.Marshal(current)
	require.NoError(t, err)
	return string(data)
}
