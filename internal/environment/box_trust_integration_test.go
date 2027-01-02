//go:build integration && linux

package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/egress"
)

func TestBoxEngine_SudoWritesTheSystemGitConfig(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	assert.Equal(
		t,
		"c",
		f.shell(t, "export GIT_CONFIG_SYSTEM=/run/coagent/gitconfig; sudo git config --system a.b c && git config a.b"),
	)
	a.Kill()
	engineDone(t, a)
}

func TestBoxEngine_TrustIsOnlyForListedHosts(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	assert.Equal(t, "absent", f.shell(t, "test ! -e "+coagenthome.BoxTrustBundlePath+" && echo absent"))
	a.Kill()
	engineDone(t, a)
}

func TestBoxEngine_TrustBundleKeepsAStoreWithoutANewline(t *testing.T) {
	files := engineListedFiles(t)
	f := newEngineFixture(t, files)
	a := f.start(t, "sleep 300")
	certificate := string(files[coagenthome.EgressCertificateFileName])
	store := strings.TrimSuffix(certificate, "\n")
	path := filepath.Join(f.folder, "image-authority")
	require.NoError(t, os.WriteFile(path, []byte(store), 0o600))
	f.shell(t, "sudo cp "+engineQuote(path)+" /etc/ssl/certs/ca-certificates.crt")
	a.Kill()
	engineDone(t, a)
	b := f.start(t, "sleep 300")
	assert.Equal(t, certificate+store, f.shell(t, "cat "+coagenthome.BoxTrustBundlePath))
	b.Kill()
	engineDone(t, b)
}

func TestBoxEngine_SudoGetsGitTrustOnlyForTheBundle(t *testing.T) {
	f := newEngineFixture(t, engineListedFiles(t))
	a := f.start(t, "sleep 300")
	config := filepath.Join(boxRuntimeDir, coagenthome.BoxGitConfigFileName)
	assert.Equal(t, coagenthome.BoxTrustBundlePath, f.shell(
		t,
		"export GIT_CONFIG_SYSTEM="+config+" SSL_CERT_FILE="+coagenthome.BoxTrustBundlePath+"; sudo sh -c 'test -z \"${GIT_CONFIG_SYSTEM-}\"; printf %s \"${GIT_SSL_CAINFO-}\"'",
	))
	assert.Equal(t, "custom", f.shell(t,
		"SSL_CERT_FILE=/tmp/custom GIT_SSL_CAINFO=custom sudo sh -c 'printf %s \"$GIT_SSL_CAINFO\"'"))
	a.Kill()
	engineDone(t, a)
}

func engineListedFiles(t *testing.T) map[string][]byte {
	t.Helper()
	proxy, err := egress.New([]egress.Secret{{
		Name: "BOX_CRED", Value: strings.Repeat("sample", 3), Hosts: []string{"git.example.test"},
	}}, egress.Identity{}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Close()) })
	return proxy.BoxFiles()
}
