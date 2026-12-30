package configapply

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApply_ClearsThePreviousRollbackBeforeRestart(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	booted := f.document(t)
	refused := strings.Replace(booted, "team/box:1", "team/box:refused", 1)
	require.NoError(t, os.WriteFile(f.path+".refused", []byte(refused), 0o600))
	require.NoError(t, f.service.Booted(f.revision(t), true))
	f.write(t, strings.Replace(booted, "team/box:1", "team/box:next", 1))
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.True(t, current.RolledBack)
	require.NotEmpty(t, current.Refused)
	require.NoError(t, f.service.Apply(t.Context(), current.Revision))
	current, err = f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RolledBack)
	assert.Empty(t, current.Refused)
	assert.Len(t, f.service.Restart(), 1)
}
