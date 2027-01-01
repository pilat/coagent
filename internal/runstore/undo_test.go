package runstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestSavePipeline_UndoRestoresAScheduleWithoutFiringIt(t *testing.T) {
	f, saved := scheduledFixture(t, "* * * * *")
	saved.SavedBy = controllerapi.SavedByChat
	saved.Schedules = nil
	changed := f.save(saved)
	require.NotNil(t, changed.Previous)

	now := scheduleMinute()
	f.store.now = func() time.Time { return now.Add(20 * time.Second) }
	restored := f.save(*changed.Previous)
	require.Len(t, restored.Schedules, 1)
	assert.Empty(t, f.fire(now.Add(30*time.Second)))
	assert.Len(t, f.fire(now.Add(time.Minute)), 1)
}
