package configapply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

const invalidSecretsDirective = "the secrets file is not valid (dotenv syntax); correct it on the server"

func TestConfiguration_InvalidSecretsKeepsTheInUseViewAndRawRevision(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unchanged file", true: "raw file changed"}[changed], func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			booted := strings.Replace(f.document(t), "team/box:1", f.literal+"/box", 1)
			f.write(t, booted)
			require.NoError(t, f.service.Booted(config.RevisionOf([]byte(booted)), true))
			refused := strings.Replace(booted, "FIRST_VALUE:", f.literal+":", 1)
			require.NoError(t, os.WriteFile(f.path+".refused", []byte(refused), 0o600))
			document := booted
			if changed {
				document += "# only the raw file changed\n"
			}
			f.write(t, document)
			require.NoError(
				t,
				os.WriteFile(filepath.Join(filepath.Dir(f.path), "secrets"), []byte("BROKEN='\n"), 0o600),
			)
			current, err := f.service.Configuration()
			require.NoError(t, err)
			assert.Equal(t, config.RevisionOf([]byte(document)), current.Revision)
			assert.Equal(t, invalidSecretsDirective, current.Problem)
			assert.Equal(t, changed, current.RestartPending)
			assert.Nil(t, current.Saved)
			assert.Empty(t, current.Pending)
			assert.Empty(t, current.SecretNames)
			require.NotNil(t, current.InUse)
			assert.Equal(t, maskedText+"/box", current.InUse.BoxImage)
			assert.True(t, current.RolledBack)
			assert.NotEmpty(t, current.Refused)
			assert.NotContains(t, configurationText(t, current), f.literal)
		})
	}
}

func TestConfigurationActs_InvalidSecretsRefuseEveryWriteWithTheSyntaxDirective(t *testing.T) {
	for _, action := range []string{"save", "apply", "discard"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			booted := f.document(t)
			document := strings.Replace(booted, "team/box:1", "team/box:next", 1)
			f.write(t, document)
			require.NoError(
				t,
				os.WriteFile(filepath.Join(filepath.Dir(f.path), "secrets"), []byte("BROKEN='\n"), 0o600),
			)
			_, verdict := f.ops.StageEdit([]byte(booted))
			assert.True(t, verdict.Failed(), "Discard still uses the ordinary validator")
			assert.Contains(t, verdict.Reason(), "not valid dotenv syntax")
			before, err := os.ReadDir(filepath.Dir(f.path))
			require.NoError(t, err)
			revision := config.RevisionOf([]byte(document))
			switch action {
			case "save":
				image := "team/box:new"
				_, err = f.service.Save(t.Context(), revision, Change{BoxImage: &image})
			case "apply":
				err = f.service.Apply(t.Context(), revision)
			case "discard":
				_, err = f.service.Discard(t.Context(), revision)
			}
			require.EqualError(t, err, invalidSecretsDirective)
			assert.Equal(t, document, f.document(t))
			after, err := os.ReadDir(filepath.Dir(f.path))
			require.NoError(t, err)
			assert.Equal(t, before, after)
			assert.Empty(t, f.service.Restart())
		})
	}
}

func TestMask_InvalidSecretsStillRefusesVariableText(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	value := strings.Repeat("current", 3)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(filepath.Dir(f.path), "secrets"), []byte("BROKEN='"+value+"\n"), 0o600),
	)
	input := "the box refused " + value
	assert.Contains(t, input, value, "positive control")
	assert.Equal(t, unavailableConfigurationText, f.service.Mask(input))
}
