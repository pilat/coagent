package configops

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStageDocument_ValidCandidateStagesWithoutWriting(t *testing.T) {
	t.Parallel()

	f := newFixture(t, baseConfig, baseSecrets)

	candidate := `providers:
    work:
        driver: anthropic
        api_key: ${WORK_API_KEY}
models:
    - id: claude-sonnet-5
      provider: work
`
	staged, v := f.svc.StageDocument([]byte(candidate))
	require.True(t, v.Applied, "stage rejected: %s", v.Reason())
	require.NotNil(t, staged)
	assert.NotEmpty(t, staged.Hash)
	assert.NotEmpty(t, staged.Summary)
	assert.Equal(t, candidate, string(staged.Data), "the candidate stages verbatim")

	assert.Equal(t, baseConfig, f.configBytes(t), "staging leaves the on-disk config unchanged")
}

// Literal credentials are valid YAML values: the operator may keep secrets in
// the document itself instead of the secrets file.
func TestStageDocument_LiteralCredentialStages(t *testing.T) {
	t.Parallel()

	f := newFixture(t, baseConfig, baseSecrets)

	candidate := `providers:
    work:
        driver: anthropic
        api_key: sk-ant-a-real-looking-key
models:
    - id: claude-sonnet-5
      provider: work
`
	staged, v := f.svc.StageDocument([]byte(candidate))
	require.True(t, v.Applied, "stage rejected: %s", v.Reason())
	require.NotNil(t, staged)
	assert.Equal(t, candidate, string(staged.Data))
	assert.Equal(t, baseConfig, f.configBytes(t), "staging leaves the on-disk config unchanged")
}

func TestStageDocument_RejectsInvalidCandidatesBeforeStaging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		candidate string
		wantErr   string
	}{
		{
			name:      "malformed yaml",
			candidate: "providers: [unclosed",
		},
		{
			name: "unknown field",
			candidate: `providers:
    work:
        driver: anthropic
        api_key: ${WORK_API_KEY}
        unknow_field: 1
`,
		},
		{
			name:      "empty document",
			candidate: "   \n",
		},
		{
			name: "model references unknown provider",
			candidate: `providers:
    work:
        driver: anthropic
        api_key: ${WORK_API_KEY}
models:
    - id: m1
      provider: missing
`,
		},
		{
			name: "duplicate model ids",
			candidate: `providers:
    work:
        driver: anthropic
        api_key: ${WORK_API_KEY}
models:
    - id: m1
      provider: work
    - id: m1
      provider: work
`,
		},
		{
			name: "unknown escalated profile",
			candidate: `sandbox:
    enabled: true
    escalated: [missing]
`,
		},
		{
			name: "broad profile mount",
			candidate: `sandbox:
    enabled: true
    profiles:
        wide:
            mounts:
                - path: /
                  mode: ro
                  type: basic
`,
		},
		{
			name: "malformed network entry",
			candidate: `sandbox:
    enabled: true
    profiles:
        db:
            network:
                - address: postgres.internal
                  protocol: tcp
                  ports: [5432]
                  type: escalated
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, baseConfig, baseSecrets)

			staged, v := f.svc.StageDocument([]byte(tt.candidate))
			assert.False(t, v.Applied)
			assert.Nil(t, staged)
			assert.Equal(t, baseConfig, f.configBytes(t), "a rejected candidate writes nothing")
		})
	}
}

func TestStageDocument_RejectsUnresolvedSecretReference(t *testing.T) {
	t.Parallel()

	f := newFixture(t, baseConfig, baseSecrets)

	candidate := `providers:
    work:
        driver: anthropic
        api_key: ${MISSING_API_KEY}
models:
    - id: claude-sonnet-5
      provider: work
`
	staged, v := f.svc.StageDocument([]byte(candidate))
	assert.False(t, v.Applied)
	assert.Nil(t, staged)
	assert.Equal(t, baseConfig, f.configBytes(t))
}

func TestStageDocument_RejectsSandboxFragmentWithoutChangingLiveConfig(t *testing.T) {
	t.Parallel()
	f := newFixture(t, baseConfig, baseSecrets)
	staged, verdict := f.svc.StageDocument(
		[]byte("sandbox:\n  enabled: true\n  projects:\n    /tmp/project:\n      rules: []\n"),
	)
	require.True(t, verdict.Failed())
	assert.Nil(t, staged)
	assert.Contains(t, verdict.Reason(), "configuration fragments")
	assert.Equal(t, baseConfig, f.configBytes(t))
	assert.Empty(t, backupNames(t, f.configPath))
}

// An api-only document is a fresh install's first config: the operator CLI stages
// it, while config_edit still refuses it as a fragment.
func TestStageEdit_StagesAnAPIOnlyDocumentWithoutWriting(t *testing.T) {
	t.Parallel()

	f := newFixture(t, baseConfig, baseSecrets)
	candidate := "api:\n  listen: 127.0.0.1:7878\n  clients:\n    - id: web\n      role: operator\n" +
		"      token_sha256: " + webHash + "\n"

	staged, v := f.svc.StageEdit([]byte(candidate))
	require.True(t, v.Applied, "stage rejected: %s", v.Reason())
	assert.Equal(t, candidate, string(staged.Data))
	assert.NotEmpty(t, staged.Hash)
	assert.Empty(t, staged.Summary)
	assert.Equal(t, baseConfig, f.configBytes(t), "staging leaves the on-disk config unchanged")

	_, v = f.svc.StageDocument([]byte(candidate))
	assert.Contains(t, v.Reason(), "configuration fragments")
}

func TestStageEdit_RejectsWhatBootWouldRefuse(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"listen without clients": "api:\n  listen: 127.0.0.1:7878\n",
		"undefined secret reference": baseConfig + "api:\n  clients:\n    - id: web\n      role: operator\n" +
			"      token_sha256: " + webHash + "\n" + "tools:\n  search:\n    provider: tavily\n    api_key: ${NOPE}\n",
	}

	for name, candidate := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, baseConfig, baseSecrets)
			staged, v := f.svc.StageEdit([]byte(candidate))
			assert.True(t, v.Failed())
			assert.Nil(t, staged)
			assert.Equal(t, baseConfig, f.configBytes(t))
		})
	}
}
