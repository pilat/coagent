package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestRuns_FiltersByStartKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.save(pipelinetest.Connected("A", ">A"))
	first, err := f.store.StartRun(t.Context(), Launch{PipelineID: saved.ID, Key: "first"})
	require.NoError(t, err)
	second := f.start(saved, nil)
	for _, tc := range []struct {
		name  string
		query controllerapi.RunQuery
		want  []int64
	}{
		{name: "matching key", query: controllerapi.RunQuery{StartKey: "first", Limit: 1}, want: []int64{first.RunID}},
		{name: "unknown key", query: controllerapi.RunQuery{StartKey: "unknown", Limit: 1}},
		{name: "empty key", query: controllerapi.RunQuery{Limit: 2}, want: []int64{second, first.RunID}},
		{name: "key and state", query: controllerapi.RunQuery{StartKey: "first", State: controllerapi.RunFailed, Limit: 1}},
		{name: "key and page", query: controllerapi.RunQuery{StartKey: "first", BeforeID: first.RunID, Limit: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs, more, err := f.store.Runs(t.Context(), tc.query)
			require.NoError(t, err)
			var ids []int64
			for _, run := range runs {
				ids = append(ids, run.ID)
			}
			assert.Equal(t, tc.want, ids)
			assert.False(t, more)
		})
	}
}
