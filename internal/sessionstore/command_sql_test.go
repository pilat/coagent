package sessionstore

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

// legacyReadOnlySQL is the predicate boot recovery used before the command table existed.
const legacyReadOnlySQL = `(c IN ('/status', '/help', '/schedules', '/compact') OR c GLOB '/compact *')`

// Boot recovery bound to the command table resumes an errored root for exactly the inputs the hand-written
// predicate did, and agrees with the Go classifier: a ReadOnly command alone does not resume it.
func TestReadOnlyCommandArgs_SelectTheSameInputsAsBefore(t *testing.T) {
	ctx := t.Context()
	store, db, projectID := newTestStore(t)
	roots := map[string]int64{}

	for _, content := range []string{
		"/status", "/help", "/schedules", "/compact", "/compact keep notes", "/compact  two spaces",
		"/compactly", "/status now", "/help me", "/stop", "/clear", "/kill", "/budget $5", "/config x",
		"/skill review", "/foo", "hello", "/compact*", "/Status",
	} {
		root := sessionstoretest.BareRoot(t, db, projectID, "model", "", nil)
		_, err := enqueueInput(ctx, store, root, sessionwire.InputSourceUser, content)
		require.NoError(t, err)
		require.NoError(t, store.UpdateSessionStatus(ctx, root, sessionwire.SessionStatusError))
		roots[content] = root
	}

	recoverable, err := store.ListSessionsWithRecoverableInput(ctx)
	require.NoError(t, err)

	for content, root := range roots {
		var legacy bool
		require.NoError(t, db.QueryRowContext(ctx, `SELECT `+legacyReadOnlySQL+` FROM (SELECT ? AS c)`, content).
			Scan(&legacy))

		readOnly := !slices.Contains(recoverable, root)
		assert.Equal(t, legacy, readOnly, "%q", content)
		assert.Equal(t, controllerapi.IsReadOnlyCommand(content), readOnly, "%q", content)
	}
}
