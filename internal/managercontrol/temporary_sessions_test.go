package managercontrol

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectpath"
)

// A session list row says whether its root lives in a temporary project, derived from the path alone.
func TestChatSessions_FlagsTemporaryRoots(t *testing.T) {
	f := newAppFixture(t)
	scratch := filepath.Join(filepath.Dir(f.p), projectpath.TemporaryDirName, "tmp-1205-1010-ab12")
	temporary := f.root(t, scratch, nil)
	ordinary := f.root(t, f.p, nil)
	control, ok := f.factory.ForManager("alpha").(controllerapi.ChatFocusController)
	require.True(t, ok)
	rows, err := control.ChatSessions(t.Context(), "")
	require.NoError(t, err)
	flags := map[int64]bool{}
	for _, row := range rows {
		flags[row.ID] = row.Temporary
	}
	assert.Equal(t, map[int64]bool{temporary: true, ordinary: false}, flags)
}
