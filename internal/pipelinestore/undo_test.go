package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestSavePipeline_UndoReturnsToTheOperatorsVersion(t *testing.T) {
	f := newFixture(t)
	operator := f.save(oneAIBlock(controllerapi.AISettings{Message: "operator's version"}))
	chat := withMessage(operator, "first chat change")
	chat.SavedBy = controllerapi.SavedByChat
	first := f.save(chat)
	second := f.save(withMessage(first, "second chat change"))

	stored, err := f.store.Pipeline(t.Context(), second.ID)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.SavedByChat, stored.SavedBy)
	require.NotNil(t, stored.Previous)
	assert.Equal(t, operator.Blocks, stored.Previous.Blocks)
	assert.Equal(t, stored.ID, stored.Previous.ID)
	assert.Equal(t, stored.Revision, stored.Previous.Revision)
	restored := f.save(*stored.Previous)
	assert.Equal(t, controllerapi.SavedByOperator, restored.SavedBy)
	assert.Nil(t, restored.Previous)
	stored, err = f.store.Pipeline(t.Context(), restored.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.Previous)
	assert.Equal(t, operator.Blocks[0].AI, stored.Blocks[0].AI)

	chat.ID = 0
	chat.Name = "Made by chat"
	made := f.save(chat)
	assert.Nil(t, f.save(withMessage(made, "another chat change")).Previous)
}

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
