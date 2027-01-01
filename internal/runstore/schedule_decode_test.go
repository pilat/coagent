package runstore

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestDueSchedules_DecodesEachPipelineOnce(t *testing.T) {
	t.Parallel()
	f, saved := scheduledFixture(t, "* * * * *")
	saved.Schedules = append(saved.Schedules, controllerapi.PipelineSchedule{
		Cron:   "0 9 * * *",
		Inputs: map[string]string{"task": "second schedule"},
	})
	first := f.save(saved)
	saved.ID = 0
	saved.Name = "Broken"
	broken := f.save(saved)
	saved.Name = "Other"
	saved.Schedules = saved.Schedules[:1]
	other := f.save(saved)
	_, err := f.db.ExecContext(
		t.Context(),
		`UPDATE pipelines SET definition = '{"schedules":"broken"}' WHERE id = ?`,
		broken.ID,
	)
	require.NoError(t, err)

	due, err := f.store.DueSchedules(t.Context(), scheduleMinute())
	require.Error(t, err)
	assert.Equal(t, 1, strings.Count(err.Error(), fmt.Sprintf("decode pipeline %d:", broken.ID)))
	assert.ElementsMatch(t, []pipelinestore.Due{
		{
			PipelineID: first.ID,
			Cron:       "* * * * *",
			Occurrence: scheduleMinute(),
		},
		{
			PipelineID: first.ID,
			Cron:       "0 9 * * *",
			Occurrence: scheduleMinute(),
		},
		{
			PipelineID: other.ID,
			Cron:       "* * * * *",
			Occurrence: scheduleMinute(),
		},
	}, due)
}
