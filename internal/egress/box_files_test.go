package egress

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
)

func TestBoxFiles_HoldNoSecret(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	proxy := newBoxFilesProxy(t)
	files := proxy.BoxFiles()
	require.Len(t, files, 2)
	keys := proxy.NewKeys()
	for _, content := range files {
		for _, secret := range proxy.secrets {
			assert.NotContains(t, string(content), secret.Value)
			assert.NotContains(t, string(content), keys[secret.Name])
		}
	}
	config := string(files[coagenthome.BoxGitConfigFileName])
	for _, host := range []string{listedTestHost, "api.example.test"} {
		_, section, found := strings.Cut(config, "[credential \"https://"+host+"\"]\n")
		require.True(t, found)
		section, _, _ = strings.Cut(section, "\n[")
		assert.Equal(t, 1, strings.Count(section, "!f()"), host)
	}
}

func TestBoxFiles_MasksRegisteredValuesInTheIdentity(t *testing.T) {
	value := strings.Repeat("sample", 4)
	logger.SetRedactedValues([]string{value})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	proxy, err := New(nil, Identity{Name: value, Email: value + "@example.test"})
	require.NoError(t, err)
	defer proxy.Close()
	assert.NotContains(t, string(proxy.BoxFiles()[coagenthome.BoxGitConfigFileName]), value)
}

func newBoxFilesProxy(t *testing.T) *Proxy {
	t.Helper()
	identity := Identity{Name: `Ольга "O" \ Example`, Email: "operator@example.com"}
	secrets := []Secret{
		{Name: "Z_VALUE", Value: strings.Repeat("second", 3), Hosts: []string{listedTestHost}},
		{Name: "A_VALUE", Value: strings.Repeat("first", 3), Hosts: []string{listedTestHost, "api.example.test"}},
	}
	proxy, err := New(secrets, identity)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Close()) })
	return proxy
}
