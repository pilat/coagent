package config

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_ASandboxSectionIsStrippedAndRecorded(t *testing.T) {
	for _, section := range []string{
		"sandbox: {projects: {/x: {rules: []}}, unknown: 1}\n",
		"sandbox: {enabled: true}\n",
		"sandbox: {enabled: false}\n",
		"sandbox: {rules: [{deny: /srv/private}], projects: {/x: {rules: [{allow: /x, mode: rw}], unknown: 1}}}\n",
		"sandbox: {}\n",
		"sandbox:\n",
	} {
		for _, earlier := range []bool{false, true} {
			input := section
			want := []string{"sandbox"}
			if earlier {
				input += "worktrees_root: ~/wt\nmanagers:\n  - id: main\n    driver: telegram\n    enabled: true\n" +
					"    bot_token: test-token\n    allowed_user_ids: [7]\n    service_topic_name: old\n"
				want = []string{"sandbox", "service_topic_name", "worktrees_root"}
			}

			cfg, err := ParseAndResolve([]byte(input), nil)
			require.NoError(t, err, input)
			assert.Equal(t, want, cfg.RemovedKeys)
			encoded, err := MarshalUnifiedConfig(cfg)
			require.NoError(t, err)
			assert.NotContains(t, string(encoded), "sandbox:")
		}
	}
}

func TestUnifiedConfig_RemovedManagerKeysAreStrippedAndRecordedOnce(t *testing.T) {
	cfg, err := ParseAndResolve([]byte(`providers:
  test: {driver: anthropic, api_key: test-key}
managers:
  - &manager
    id: first
    driver: telegram
    enabled: true
    bot_token: test-token
    allowed_user_ids: [7]
    service_topic_name: old
    service_topic_icon_emoji_id: old
    session_topic_icon_emoji_id: old
  - <<: *manager
    id: second
    service_topic_name: ignored
`), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"service_topic_icon_emoji_id", "service_topic_name", "session_topic_icon_emoji_id",
	}, cfg.RemovedKeys)
	require.Len(t, cfg.Managers, 2)
	encoded, err := MarshalUnifiedConfig(cfg)
	require.NoError(t, err)
	for key := range removedManagerKeys {
		assert.NotContains(t, string(encoded), key)
	}

	entry := reflect.TypeFor[ManagerEntry]()
	for field := range entry.Fields() {
		for key := range removedManagerKeys {
			assert.NotContains(t, field.Tag.Get("yaml"), key)
		}
	}
}

func TestUnifiedConfig_RemovedWorktreesRootIsStrippedAndRecorded(t *testing.T) {
	cfg, err := ParseAndResolve([]byte(`providers:
  test: {driver: anthropic, api_key: test-key}
worktrees_root: ~/wt
managers:
  - id: main
    driver: telegram
    enabled: true
    bot_token: test-token
    allowed_user_ids: [7]
    service_topic_name: old
`), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"service_topic_name", "worktrees_root"}, cfg.RemovedKeys)
	encoded, err := MarshalUnifiedConfig(cfg)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "service_topic_name")
	assert.NotContains(t, string(encoded), "worktrees_root")

	t.Run("anchor reused by a current setting", func(t *testing.T) {
		cfg, err := ParseUnifiedConfig([]byte(`worktrees_root: &root /srv/projects
projects_root: *root
box:
  image: *root
`))
		require.NoError(t, err)
		assert.Equal(t, "/srv/projects", cfg.ProjectsRoot)
		assert.Equal(t, "/srv/projects", cfg.Box.Image)
		assert.Equal(t, []string{"worktrees_root"}, cfg.RemovedKeys)
		encoded, err := MarshalUnifiedConfig(cfg)
		require.NoError(t, err)
		assert.NotContains(t, string(encoded), "worktrees_root")
	})
}

func TestUnifiedConfig_RemovedKeysDoNotHideUnknownFieldsOrTrailingDocuments(t *testing.T) {
	for _, input := range []string{
		"managers:\n  - service_topic_name: old\n    poll_timeot_sec: 1\n",
		"managers:\n  - service_topic_name: old\n---\nmodels: []\n",
		"service_topic_name: unsupported outside managers\n",
		"worktrees_root: ~/wt\nunknown_key: true\n",
		"worktrees_root: &wt {self: *wt}\nprojects_root: *wt\n",
		"sandbox:\n  rules:\n    - deny: &root /srv/projects\nprojects_root: *root\n",
		"<<: {sandbox: {enabled: true}}\n",
	} {
		_, err := ParseUnifiedConfig([]byte(input))
		require.Error(t, err)
	}
}
