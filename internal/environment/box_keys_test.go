package environment

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

func TestPrepareBoxes_WritesTheGivenFiles(t *testing.T) {
	f := newBoxFixture(t)
	files := map[string][]byte{"example-file": []byte("public content"), runtimeZone: []byte("caller zone")}
	for _, given := range []map[string][]byte{nil, files} {
		service := New(nil, given)
		require.NoError(t, service.PrepareBoxes(t.Context()))
	}
	content, err := os.ReadFile(filepath.Join(f.home, ".coagent", "runtime", "example-file"))
	require.NoError(t, err)
	assert.Equal(t, "public content", string(content))
	assert.Equal(t, []byte("caller zone"), files[runtimeZone], "the caller's map was changed")
	assert.Len(t, files, 2)
}

func TestPrepareBoxes_RemovesWhatAnEarlierServerLeft(t *testing.T) {
	f := newBoxFixture(t)
	dir := filepath.Join(f.home, ".coagent", "runtime")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	names := []string{
		coagenthome.EgressCertificateFileName, coagenthome.BoxSSHConfigFileName, coagenthome.BoxKnownHostsFileName,
	}
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("an earlier server's"), 0o600))
	}
	service := New(nil, nil)
	require.NoError(t, service.PrepareBoxes(t.Context()))
	for _, name := range names {
		assert.NoFileExists(t, filepath.Join(dir, name))
	}
}

func TestBox_ServerEnvironmentMatchesTheReservedNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	previous := time.Local
	time.Local = time.FixedZone("Europe/Berlin", 3600)
	t.Cleanup(func() { time.Local = previous })
	service := New(nil, map[string][]byte{coagenthome.EgressCertificateFileName: nil}).(*svc)
	b, err := service.projectBox(BoxRef{ProjectID: 1})
	require.NoError(t, err)
	args, err := b.createArgs(nil)
	require.NoError(t, err)
	args = append(args, b.entryCommand(AgentMode, "tree-mark", "127.0.0.1:23456", nil)...)
	seen := make(map[string]bool)
	for _, arg := range args {
		entry, found := strings.CutPrefix(arg, "--env=")
		if !found {
			continue
		}
		name, _, _ := strings.Cut(entry, "=")
		assert.Contains(t, config.BoxEnvironment, name)
		seen[name] = true
	}
	for _, name := range config.BoxEnvironment {
		assert.True(t, seen[name] || name == "PATH" || name == "GIT_SSL_CAINFO", name)
	}
}

func TestBox_AgentCommandCarriesTheKeys(t *testing.T) {
	b := &box{name: "coagent-test", trust: true}
	keys := map[string]string{
		"COAGENT_TREE":  "coagent-virtual-mark",
		"HTTP_PROXY":    "coagent-virtual-proxy",
		"SSL_CERT_FILE": "coagent-virtual-trust",
		"EXAMPLE_CRED":  "coagent-virtual-example",
	}
	args := b.entryCommand(AgentMode, "tree-mark", "127.0.0.1:23456", keys)
	env := make(map[string]string)
	lastKey := -1
	for index, arg := range args {
		entry, found := strings.CutPrefix(arg, "--env=")
		if !found {
			continue
		}
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
		if value == keys[name] {
			lastKey = index
		}
	}
	assert.Equal(t, "tree-mark", env["COAGENT_TREE"])
	assert.Equal(t, "http://127.0.0.1:23456", env["HTTP_PROXY"])
	assert.Equal(t, coagenthome.BoxTrustBundlePath, env["SSL_CERT_FILE"])
	assert.Equal(t, keys["EXAMPLE_CRED"], env["EXAMPLE_CRED"])
	protected := append([]string{"--env=COAGENT_TREE=tree-mark"}, trustArgs()...)
	protected = append(protected, egressArgs("127.0.0.1:23456")...)
	for _, arg := range protected {
		assert.Greater(t, slices.Index(args, arg), lastKey, arg)
	}
}
