package builtin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

var updateSandboxPolicy = flag.Bool("update-sandbox-policy", false, "record compiled sandbox policy bytes")

type policyBytesFixture struct {
	home    string
	project string
	repo    string
	section sandboxpolicy.Section
}

type policyBytesSnapshot struct {
	Policy        sandboxpolicy.Policy
	WritableRoots []string
}

func TestBashSandboxConfig_CompiledPolicyBytes(t *testing.T) {
	for _, name := range []string{"plain", "worktree", "neighbor"} {
		t.Run(name, func(t *testing.T) {
			fixture := newPolicyBytesFixture(t, name)
			policy := compilePolicyBytesFixture(t, fixture)
			next := compilePolicyBytesFixture(t, fixture)
			require.Equal(t, policy.Digest, next.Digest)
			require.Equal(t, policyBytesDigest(policy), policy.Digest)
			actual := normalizedPolicyBytes(t, policy, fixture)
			path := filepath.Join("testdata", "sandbox-policy", name+".txt")
			if *updateSandboxPolicy {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, actual, 0o644))
			}
			expected, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, string(expected), string(actual))
		})
	}
}

func newPolicyBytesFixture(t *testing.T, name string) policyBytesFixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("HOME", home)
	fixture := policyBytesFixture{
		home:    home,
		project: filepath.Join(home, "projects", "main"),
		section: sandboxpolicy.Section{
			Enabled: true,
			Rules: []sandboxpolicy.Rule{
				{
					Allow: filepath.Join(home, "shared"),
					Mode:  sandboxpolicy.ModeReadWrite,
				},
				{Deny: filepath.Join(home, "global-private")},
			},
			Projects: map[string]sandboxpolicy.ProjectRules{},
		},
	}
	for _, path := range []string{fixture.project, filepath.Join(home, "shared"), filepath.Join(home, "global-private")} {
		require.NoError(t, os.MkdirAll(path, 0o755))
	}
	if name == "plain" {
		return fixture
	}
	addPolicyBytesProject(t, &fixture, fixture.project)
	if name == "worktree" {
		fixture.repo = filepath.Join(home, "source")
		require.NoError(t, os.MkdirAll(filepath.Join(fixture.repo, ".git"), 0o755))
		addPolicyBytesProject(t, &fixture, fixture.repo)
		return fixture
	}
	addPolicyBytesProject(t, &fixture, filepath.Join(home, "projects", "second"))
	return fixture
}

func addPolicyBytesProject(t *testing.T, fixture *policyBytesFixture, root string) {
	t.Helper()
	for _, name := range []string{"private", "cache"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, name), 0o755))
	}
	fixture.section.Projects[root] = sandboxpolicy.ProjectRules{
		Rules: []sandboxpolicy.Rule{
			{Deny: filepath.Join(root, "private")},
			{
				Allow: filepath.Join(root, "cache"),
				Mode:  sandboxpolicy.ModeReadWrite,
			},
		},
	}
}

func compilePolicyBytesFixture(t *testing.T, fixture policyBytesFixture) sandboxpolicy.Policy {
	t.Helper()
	cfg, err := bashSandboxConfig(StackConfig{
		Tree: configuredStackTree(
			t,
			fixture.project,
			fixture.repo,
			&config.UnifiedConfig{Sandbox: fixture.section},
		),
		ProjectID: 7,
		SessionID: 11,
	}, fixture.project)
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	return cfg.Policy
}

func normalizedPolicyBytes(t *testing.T, policy sandboxpolicy.Policy, fixture policyBytesFixture) []byte {
	t.Helper()
	socket, err := filepath.EvalSymlinks(
		filepath.Join(fixture.home, coagenthome.DirName, coagenthome.AgentSocketFileName),
	)
	require.NoError(t, err)
	replacements := []string{socket, "<home>/.coagent/agent.sock", fixture.project, "<project>"}
	if fixture.repo != "" {
		replacements = append(replacements, fixture.repo, "<repo>")
	}
	replacements = append(
		replacements,
		fixture.home,
		"<home>",
		"/tmp/tmux-"+strconv.Itoa(os.Getuid()),
		"/tmp/tmux-<uid>",
	)
	normalize := strings.NewReplacer(replacements...).Replace
	writableRoots := policy.WritableRoots()
	for i, root := range writableRoots {
		writableRoots[i] = normalize(root)
	}
	policy.ProjectRoot = normalize(policy.ProjectRoot)
	policy.WorkDir = normalize(policy.WorkDir)
	for i, entry := range policy.Entries {
		entry.Path = normalize(entry.Path)
		// Optional socket observations depend on services running on the host.
		if entry.Optional {
			entry.Kind = sandboxpolicy.KindDir
			entry.Present = false
		}
		policy.Entries[i] = entry
	}
	policy.Digest = policyBytesDigest(policy)
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(policyBytesSnapshot{
		Policy:        policy,
		WritableRoots: writableRoots,
	})
	require.NoError(t, err)
	return data.Bytes()
}

func policyBytesDigest(policy sandboxpolicy.Policy) string {
	parts := []string{"project:" + policy.ProjectRoot, fmt.Sprintf("project_id:%d", policy.ProjectID)}
	for _, entry := range policy.Entries {
		parts = append(parts, fmt.Sprintf("entry:%s:%s:%s", entry.Path, entry.Action, entry.Mode))
	}
	hash := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(hash[:])
}
