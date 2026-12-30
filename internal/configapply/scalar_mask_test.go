package configapply

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

func TestMask_CoversYAMLScalarDecoding(t *testing.T) {
	value := strings.Repeat("changed", 3)
	binary := base64.StdEncoding.EncodeToString([]byte(value))
	key := base64.StdEncoding.EncodeToString([]byte("api_key"))
	for _, test := range []struct {
		name     string
		document string
	}{
		{name: "escaped quote", document: "api_key: \"" + strings.Replace(value, "c", "\\u0063", 1) + "\"\n"},
		{name: "folded block", document: "api_key: >-\n  " + value + "\n  continued\n"},
		{name: "literal block", document: "api_key: |-\n  " + value + "\n  continued\n"},
		{name: "binary", document: "api_key: !!binary " + binary + "\n"},
		{name: "binary key", document: "!!binary " + key + ": !!binary " + binary + "\n"},
		{name: "alias key", document: "name: &key !!binary " + key + "\n? *key\n: !!binary " + binary + "\n"},
		{name: "alias", document: "value: &value !!binary " + binary + "\napi_key: *value\n"},
		{name: "merge", document: "defaults: &defaults\n  api_key: !!binary " + binary + "\nprovider:\n  <<: *defaults\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var decoded map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(test.document), &decoded))
			credential, ok := decoded["api_key"].(string)
			if test.name == "merge" {
				credential, ok = decoded["provider"].(map[string]any)["api_key"].(string)
			}
			require.True(t, ok)
			credentials, valid := config.ReadCredentials([]byte(test.document))
			require.True(t, valid)
			require.NotEmpty(t, credentials)
			text := credential + " / " + credentials[0].Value
			assert.Contains(t, text, credential, "positive control")
			service := New(nil, nil, nil)
			masked := service.mask(nil, []byte(test.document))(text)
			assert.NotContains(t, masked, credential)
			assert.NotContains(t, masked, credentials[0].Value)
			assert.Contains(t, masked, maskedText)
		})
	}
}

func TestConfiguration_MasksDecodedBinaryInAnswerAndRefusal(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	value := strings.Repeat("decoded", 3)
	binary := base64.StdEncoding.EncodeToString([]byte(value))
	document := strings.Replace(f.document(t), "\""+f.literal+"\"", "!!binary "+binary, 1)
	document = strings.Replace(document, "team/box:1", value+"/box", 1)
	f.write(t, document)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	require.NotNil(t, current.Saved)
	assert.Equal(t, maskedText+"/box", current.Saved.BoxImage)
	assert.NotContains(t, configurationText(t, current), value)
	assert.Contains(t, document, value, "positive control")
	f.write(t, document+"unknown_"+value+": true\n")
	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.NotContains(t, current.Problem, value)
	_, err = f.service.Save(t.Context(), current.Revision, Change{})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), value)
}

func TestMask_RefusesVariableTextWhenAnySourceIsUnreadable(t *testing.T) {
	for _, unavailable := range []string{"configuration", "secrets"} {
		t.Run(unavailable, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			value := strings.Repeat("current", 3)
			secrets := filepath.Join(filepath.Dir(f.path), "secrets")
			path := secrets
			if unavailable == "configuration" {
				require.NoError(t, os.WriteFile(secrets, []byte("CURRENT="+value+"\n"), 0o600))
				path = f.path
			} else {
				f.write(t, strings.Replace(f.document(t), f.literal, value, 1))
			}
			require.NoError(t, os.Rename(path, path+".kept"))
			require.NoError(t, os.Mkdir(path, 0o700))
			text := f.literal + " / " + value
			assert.Contains(t, text, value, "positive control")
			assert.Equal(t, unavailableConfigurationText, f.service.Mask(text))
		})
	}
}

func TestMask_RefusesVariableTextWhenAllSourcesAreUnreadable(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "unreadable")
	require.NoError(t, os.Mkdir(path, 0o700))
	value := strings.Repeat("startup", 3)
	service := New(configops.New(path, path), []string{value}, nil)
	assert.Contains(t, value, strings.Repeat("startup", 3), "positive control")
	assert.Equal(t, unavailableConfigurationText, service.Mask(value))
}

func TestMask_MissingFilesStillUsesStartupValues(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "missing")
	value := strings.Repeat("startup", 3)
	service := New(configops.New(path, path+".secrets"), []string{value}, nil)
	assert.Equal(t, maskedText, service.Mask(value))
}

func TestRead_RefusesEncodedCredentialKeysItCannotHide(t *testing.T) {
	t.Parallel()
	key := base64.StdEncoding.EncodeToString([]byte("api_key"))
	value := strings.Repeat("unregistered", 3)
	document := strings.Replace(validDocumentFixture, "api_key:", "!!binary "+key+":", 1)
	document = strings.Replace(document, "private-credential", value, 1)
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), value)
}

func TestRead_DecodedCredentialIsHiddenInItsFieldName(t *testing.T) {
	t.Parallel()
	key := base64.StdEncoding.EncodeToString([]byte("api_key"))
	value := strings.Repeat("decoded", 3)
	binary := base64.StdEncoding.EncodeToString([]byte(value))
	document := "providers:\n  " + value + ":\n    !!binary " + key + ": !!binary " + binary + "\n"
	service, _ := newDocumentService(t, document, nil)
	hidden, err := service.Read()
	require.ErrorContains(t, err, "api_key")
	assert.Empty(t, hidden)
	assert.NotContains(t, err.Error(), value)
}
