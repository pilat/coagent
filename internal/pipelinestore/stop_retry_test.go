package pipelinestore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStopRun_ARepeatedStopKeepsItsOriginalEnd(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
	_, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	ended := time.Now().UTC().Add(-48 * time.Hour)
	_, err = f.db.ExecContext(t.Context(), `UPDATE runs SET ended_at = ? WHERE id = ?`, ended, id)
	require.NoError(t, err)
	before := f.run(id).Run.EndedAt
	_, err = f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, before, f.run(id).Run.EndedAt)
}

func TestStopRun_RunAgainKeepsTheUnfinishedStop(t *testing.T) {
	t.Parallel()
	for _, laterInput := range []bool{false, true} {
		t.Run(map[bool]string{false: "unfinished stop", true: "later operator input"}[laterInput], func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
			first := f.execution(id, "A").SessionID
			_, err := f.store.StopRun(t.Context(), id)
			require.NoError(t, err)
			_, err = f.store.RunAgain(t.Context(), id, "A")
			require.NoError(t, err)
			second := f.execution(id, "A").SessionID
			want := []int64{first, second}
			if laterInput {
				_, err = f.sessions.Enqueue(t.Context(), sessionstore.Input{
					SessionID: first, Source: sessionwire.InputSourceUser, Content: "new work",
				})
				require.NoError(t, err)
				want = []int64{second}
			}
			stopped, err := f.store.StopRun(t.Context(), id)
			require.NoError(t, err)
			assert.Equal(t, want, stopped.Sessions)
		})
	}
}
