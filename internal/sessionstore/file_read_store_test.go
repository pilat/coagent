package sessionstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestFileReadStoreUpsertsAndLooksUp(t *testing.T) {
	store, _, projectID := newTestStore(t)
	ctx := context.Background()
	session := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)

	first := sessionwire.FileReadRecord{MtimeUnixNano: 1, Size: 2, Hash: "a"}
	require.NoError(t, store.RecordRead(ctx, session, "/tmp/file", first))
	got, found, err := store.LookupRead(ctx, session, "/tmp/file")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, first, got)

	second := sessionwire.FileReadRecord{MtimeUnixNano: 3, Size: 4, Hash: "b"}
	require.NoError(t, store.RecordRead(ctx, session, "/tmp/file", second))
	got, found, err = store.LookupRead(ctx, session, "/tmp/file")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, second, got)
}

func TestFileReadStoreMissingReturnsNotFound(t *testing.T) {
	store, _, _ := newTestStore(t)
	got, found, err := store.LookupRead(context.Background(), 1, "/tmp/missing")
	require.NoError(t, err)
	assert.False(t, found)
	assert.Equal(t, sessionwire.FileReadRecord{}, got)
}
