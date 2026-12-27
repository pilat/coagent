package config

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
sandbox:
  rules:
    - deny: *root
`))
		require.NoError(t, err)
		assert.Equal(t, "/srv/projects", cfg.ProjectsRoot)
		require.Len(t, cfg.Sandbox.Rules, 1)
		assert.Equal(t, "/srv/projects", cfg.Sandbox.Rules[0].Deny)
		assert.Equal(t, []string{"worktrees_root"}, cfg.RemovedKeys)
		encoded, err := MarshalUnifiedConfig(cfg)
		require.NoError(t, err)
		assert.NotContains(t, string(encoded), "worktrees_root")
	})

	t.Run("anchor on the retired key", func(t *testing.T) {
		cfg, err := ParseUnifiedConfig([]byte(`&retired worktrees_root: /srv/wt
projects_root: *retired
`))
		require.NoError(t, err)
		assert.Equal(t, "worktrees_root", cfg.ProjectsRoot)
		assert.Equal(t, []string{"worktrees_root"}, cfg.RemovedKeys)
	})
}

func TestUnifiedConfig_RemovedKeysDoNotHideUnknownFieldsOrTrailingDocuments(t *testing.T) {
	for _, input := range []string{
		"managers:\n  - service_topic_name: old\n    poll_timeot_sec: 1\n",
		"managers:\n  - service_topic_name: old\n---\nmodels: []\n",
		"service_topic_name: unsupported outside managers\n",
		"worktrees_root: ~/wt\nunknown_key: true\n",
		"worktrees_root: &wt {self: *wt}\nprojects_root: *wt\n",
	} {
		_, err := ParseUnifiedConfig([]byte(input))
		require.Error(t, err)
	}
}
