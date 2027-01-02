package egress

import (
	"fmt"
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

func TestBoxFiles_PreservesThePublicIdentity(t *testing.T) {
	identity := Identity{Name: "Example Operator", Email: "operator@example.test"}
	logger.SetRedactedValues([]string{identity.Name, identity.Email})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	proxy, err := New(nil, identity, nil)
	require.NoError(t, err)
	defer proxy.Close()
	content := string(proxy.BoxFiles()[coagenthome.BoxGitConfigFileName])
	assert.Contains(t, content, identity.Name)
	assert.Contains(t, content, identity.Email)
}

func TestBoxFiles_TrustOnlyListedHosts(t *testing.T) {
	for _, listed := range []bool{false, true} {
		t.Run(fmt.Sprint(listed), func(t *testing.T) {
			var secrets []Secret
			if listed {
				secrets = []Secret{
					{Name: "BOX_VALUE", Value: strings.Repeat("sample", 3), Hosts: []string{listedTestHost}},
				}
			}
			proxy, err := New(secrets, Identity{}, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, proxy.Close()) })
			files := proxy.BoxFiles()
			_, certificate := files[coagenthome.EgressCertificateFileName]
			assert.Equal(t, listed, certificate)
			assert.Equal(t, listed, strings.Contains(string(files[coagenthome.BoxGitConfigFileName]), "sslCAInfo"))
			assert.NotEmpty(t, files[coagenthome.BoxGitConfigFileName])
		})
	}
}

func newBoxFilesProxy(t *testing.T) *Proxy {
	t.Helper()
	identity := Identity{Name: `Ольга "O" \ Example`, Email: "operator@example.com"}
	secrets := []Secret{
		{Name: "Z_VALUE", Value: strings.Repeat("second", 3), Hosts: []string{listedTestHost}},
		{Name: "A_VALUE", Value: strings.Repeat("first", 3), Hosts: []string{listedTestHost, "api.example.test"}},
	}
	proxy, err := New(secrets, identity, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Close()) })
	return proxy
}
