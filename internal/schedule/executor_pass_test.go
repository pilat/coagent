package schedule

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestExecutor_AFailedExtraPassLeavesSessionSchedulesFirst(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := migrate.OpenDB(ctx, filepath.Join(t.TempDir(), "passes.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)
	sessions := sessionstore.NewStore(db)
	store := NewStore(db, sessions)
	root := seedOneShotSession(ctx, t, db)
	_, err = store.AddSchedule(ctx, root, "* * * * *", nil, "session work", false, ScheduleMetadata{})
	require.NoError(t, err)
	once := time.Now().Add(-time.Hour)
	_, err = store.AddSchedule(ctx, root, "", &once, "one time", false, ScheduleMetadata{})
	require.NoError(t, err)
	var passes []string
	var tickTime time.Time
	executor := NewExecutor(store, &capFailSender{},
		func(_ context.Context, now time.Time) error {
			tickTime = now
			inputs, readErr := sessions.ListPending(ctx, root)
			require.NoError(t, readErr)
			require.Len(t, inputs, 2, "both session passes commit before the extra pass")
			assert.Equal(t, "one time", inputs[0].RawContent)
			assert.Equal(t, sessionwire.InputSourceSchedule, inputs[1].Source)
			assert.Contains(t, inputs[1].RawContent, "session work")
			assert.Contains(t, inputs[1].RawContent, now.UTC().Truncate(time.Minute).Format(time.RFC3339))
			passes = append(passes, "failed")
			return assert.AnError
		},
		func(_ context.Context, now time.Time) error {
			assert.Equal(t, tickTime, now)
			passes = append(passes, "next")
			return nil
		},
	)
	before := time.Now()
	executor.tick(ctx, zap.NewNop())
	after := time.Now()
	assert.False(t, tickTime.Before(before))
	assert.False(t, tickTime.After(after))
	assert.Equal(t, []string{"failed", "next"}, passes)
}
