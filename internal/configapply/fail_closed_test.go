package configapply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/configops"
)

const unavailableConfigurationText = "the reason cannot be shown because the configuration or secrets file cannot be read; check them on the server"

func TestConfigurationActs_RefuseVariableTextWhenASourceIsUnreadable(t *testing.T) {
	for _, source := range []string{"configuration", "secrets"} {
		for _, action := range []string{"configuration", "save", "discard", "apply"} {
			t.Run(source+"/"+action, func(t *testing.T) {
				t.Parallel()
				f := newConfigurationFixture(t)
				revision := f.revision(t)
				path := f.path
				if source == "secrets" {
					path = filepath.Join(filepath.Dir(f.path), "secrets")
				}
				require.NoError(t, os.Rename(path, path+".kept"))
				require.NoError(t, os.Mkdir(path, 0o700))
				var err error
				switch action {
				case "configuration":
					_, err = f.service.Configuration()
				case "save":
					_, err = f.service.Save(t.Context(), revision, Change{})
				case "discard":
					_, err = f.service.Discard(t.Context(), revision)
				case "apply":
					err = f.service.Apply(t.Context(), revision)
				}
				require.EqualError(t, err, unavailableConfigurationText)
				assert.Empty(t, f.service.Restart())
			})
		}
	}
}

func TestMask_AnUnreadableSecretPathCannotExposeAnUnknownValue(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	value := strings.Repeat("current", 3)
	path := filepath.Join(filepath.Dir(f.path), value)
	require.NoError(t, os.Mkdir(path, 0o700))
	ops := configops.New(f.path, path)
	_, raw := ops.Secrets()
	require.ErrorContains(t, raw, value, "positive control")
	service := New(ops, []string{f.literal}, nil)
	assert.Equal(t, unavailableConfigurationText, service.Mask(raw.Error()))
	_, err := service.Configuration()
	require.EqualError(t, err, unavailableConfigurationText)
}

func TestMask_RefusesVariableTextWhenAKeptCopyIsUnreadable(t *testing.T) {
	for _, kept := range []configops.Copy{configops.CopyBooted, configops.CopyRefused} {
		t.Run(string(kept), func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			path := f.path + string(kept)
			if kept == configops.CopyBooted {
				require.NoError(t, os.Rename(path, path+".kept"))
			}
			require.NoError(t, os.Mkdir(path, 0o700))
			value := strings.Repeat("unavailable", 3)
			assert.Equal(t, unavailableConfigurationText, f.service.Mask(value))
		})
	}
}

func TestBooted_AFailedCopyDoesNotExposeVariableText(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	revision := f.revision(t)
	require.NoError(t, os.Rename(f.path+".booted", f.path+".kept"))
	require.NoError(t, os.Mkdir(f.path+".booted", 0o700))
	err := f.service.Booted(revision, false)
	require.EqualError(t, err, unavailableConfigurationText)
}

func TestConfigurationActs_KeepProgramConstantsWhenASourceIsUnreadable(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	revision := f.revision(t)
	path := filepath.Join(filepath.Dir(f.path), "secrets")
	require.NoError(t, os.Rename(path, path+".kept"))
	require.NoError(t, os.Mkdir(path, 0o700))
	_, err := f.service.Save(t.Context(), revision+"changed", Change{})
	require.ErrorIs(t, err, ErrStale)
	f.service.claimed = true
	_, err = f.service.Save(t.Context(), revision, Change{})
	require.ErrorIs(t, err, errClaimed)
}

func TestEdit_MissingCurrentFileCanBeCreated(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(configops.New(path, path+".secrets"), nil, nil)
	value := strings.Repeat("runtime", 3)
	document := strings.Replace(validDocumentFixture, "private-credential", value, 1)
	result, err := service.Edit(t.Context(), 7, document)
	require.NoError(t, err)
	assert.Empty(t, result.Refusal)
	assert.NotEmpty(t, result.Summary)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, document, string(actual))
	assert.Empty(t, service.Restart())
}
