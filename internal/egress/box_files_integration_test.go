//go:build integration

package egress

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestBoxFiles_GitConfigRoundTrips(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	proxy := newBoxFilesProxy(t)
	proxy.identity.Name += "\n[Example]"
	path := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(path, proxy.BoxFiles()[coagenthome.BoxGitConfigFileName], 0o600))
	for setting, expected := range map[string]string{
		"user.name":  proxy.identity.Name,
		"user.email": proxy.identity.Email,
	} {
		output, err := exec.CommandContext(t.Context(), "git", "config", "--file", path, "--get", setting).Output()
		require.NoError(t, err)
		assert.Equal(t, expected+"\n", string(output))
	}
	for _, host := range []string{listedTestHost, "api.example.test"} {
		output, err := exec.CommandContext(t.Context(), "git", "config", "--file", path,
			"--get-all", "credential.https://"+host+".helper").Output()
		require.NoError(t, err)
		helper := string(output)
		assert.Equal(t, 1, strings.Count(helper, "!f()"))
		assert.Contains(t, helper, "$A_VALUE")
		assert.NotContains(t, helper, "$Z_VALUE")
	}
}
