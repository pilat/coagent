package backgroundprocess

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStore_ListAdvertisedBySessions(t *testing.T) {
	ctx := t.Context()
	store := newTestStore(t)
	created := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.FixedZone("FAR", 14*60*60))

	for i, owner := range []int64{1, 2, 1, 3, 1, 4} {
		root := int64(1)
		if owner == 4 {
			root = owner
		}
		at := created.Add(time.Duration(i) * time.Hour)
		if i%2 == 1 {
			at = at.In(time.FixedZone("PST", -12*60*60))
		}
		record := sessionwire.Process{
			ID: fmt.Sprintf("bgp_000000000000000000%d_1", i+1), SessionID: owner, RootSessionID: root,
			ToolCallID: "call", OutputPath: "/tmp/output", Deadline: at.Add(time.Hour),
			CreatedAt: at, AdvertisedAt: &at, State: sessionwire.ProcessStateRunning,
		}
		if i == 4 {
			record.AdvertisedAt = nil
		}
		require.NoError(t, store.InsertProcess(ctx, record))
		if i == 0 || i == 2 {
			exit := 3
			_, won, err := store.Finalize(
				ctx,
				record.ID,
				sessionwire.ProcessEnd{State: sessionwire.ProcessStateFailed, ExitCode: &exit, OutputSize: 0},
			)
			require.NoError(t, err)
			require.True(t, won)
		}
	}

	owners := []int64{1, 2, 3}
	page, more, err := store.ListAdvertisedBySessions(ctx, owners, "", 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, []string{"bgp_0000000000000000003_1", "bgp_0000000000000000004_1"}, processIDs(page))
	assert.Equal(t, sessionwire.ProcessStateFailed, page[0].State)
	assert.Equal(t, sessionwire.ProcessStateRunning, page[1].State)
	assert.True(t, more)

	page, more, err = store.ListAdvertisedBySessions(ctx, owners, page[0].ID, 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, []string{"bgp_0000000000000000001_1", "bgp_0000000000000000002_1"}, processIDs(page))
	assert.False(t, more)

	page, more, err = store.ListAdvertisedBySessions(ctx, owners, page[0].ID, 2)
	require.NoError(t, err)
	assert.Empty(t, page)
	assert.False(t, more)

	page, more, err = store.ListAdvertisedBySessions(ctx, nil, "", 2)
	require.NoError(t, err)
	assert.Empty(t, page)
	assert.False(t, more)
}

func processIDs(processes []sessionwire.Process) []string {
	ids := make([]string, 0, len(processes))
	for _, process := range processes {
		ids = append(ids, process.ID)
	}

	return ids
}
