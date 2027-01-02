package runstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestForEach_RunAgainBeforeTheGroupReadsAFreshList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(eachTicket(false)), nil)
	f.end(id, "S", controllerapi.BlockDone, "first")
	f.endInside(id, 1, "D", done(""))
	f.endInside(id, 1, "L", done("clean"))
	f.end(id, "R", controllerapi.BlockDone, "")
	group, inner := f.execution(id, "E").ID, f.inside(id, 1, "L").ID

	_, err := f.store.RunAgain(t.Context(), id, "S", 0)
	require.NoError(t, err)
	var replaced int
	require.NoError(t, f.db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM run_blocks WHERE counted = 'no' AND (id = ?1 OR group_id = ?1)`, group).Scan(&replaced))
	assert.Equal(t, 4, replaced)
	assert.Zero(t, f.inside(id, 1, "L").ID)
	f.end(id, "S", controllerapi.BlockDone, "different\nnew")
	assert.NotEqual(t, group, f.execution(id, "E").ID)
	assert.Equal(t, []string{"different", "new"}, f.execution(id, "E").Items)
	f.endInside(id, 1, "D", done(""))
	assert.NotEqual(t, inner, f.inside(id, 1, "L").ID)
	assert.Equal(t, 1, f.inside(id, 1, "L").Attempt)
}

func TestGroup_RunAgainWithoutAListStartsANewGroup(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Blocks[1].Group.ForEach = nil
	definition.Blocks[1].Group.Blocks[0].AI.Message = "Check"
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "")
	f.endInside(id, 1, "D", failed("could not check"))
	f.end(id, "R", controllerapi.BlockDone, "")
	group, inner := f.execution(id, "E").ID, f.inside(id, 1, "D").ID

	_, err := f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	assert.NotEqual(t, group, f.execution(id, "E").ID)
	assert.NotEqual(t, inner, f.inside(id, 1, "D").ID)
	assert.Equal(t, controllerapi.BlockRunning, f.inside(id, 1, "D").State)
}

func TestForEach_RunAgainWithAnUnreadableListStartsANewGroup(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	definition := eachTicket(false)
	definition.Blocks[1].Group.ForEach.Format = controllerapi.ListJSON
	id := f.start(f.save(definition), nil)
	f.end(id, "S", controllerapi.BlockDone, "not an array")
	f.end(id, "R", controllerapi.BlockDone, "")
	group := f.execution(id, "E")
	require.Equal(t, controllerapi.BlockFailed, group.State)

	_, err := f.store.RunAgain(t.Context(), id, "E", 0)
	require.NoError(t, err)
	fresh := f.execution(id, "E")
	assert.NotEqual(t, group.ID, fresh.ID)
	assert.Equal(t, controllerapi.BlockFailed, fresh.State)
	assert.Equal(t, group.Reason, fresh.Reason)
	assert.Zero(t, f.count(`SELECT COUNT(*) FROM run_blocks WHERE group_id IS NOT NULL`))
	assert.Equal(t, controllerapi.BlockRunning, f.execution(id, "R").State)
}
