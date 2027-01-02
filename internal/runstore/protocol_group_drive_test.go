package runstore

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

type groupProtocolResult struct {
	Item  string
	State controllerapi.BlockState
}

func TestRunProtocolModel_GeneratedGroups(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.withoutSync()
	var trace []string
	waysBack := 0
	for seed := range uint64(20) {
		pick := rand.New(rand.NewPCG(seed, 2)).IntN
		p := runProtocolDefinition(f, pick, groupProtocolPipeline(pick(2) == 0))
		trace = append(trace, p.trace...)
		waysBack += p.taken
	}

	for _, step := range []string{"stop group", "again A ", "again E ", "again L "} {
		require.True(
			t,
			slices.ContainsFunc(trace, func(command string) bool { return strings.HasPrefix(command, step) }),
			step,
		)
	}

	require.Positive(t, waysBack, "a generated group must take an outer way back")
}

func TestRunProtocolModel_GroupKeepsReplacementsAcrossAWayBack(t *testing.T) {
	t.Parallel()
	g := fixedGroupProtocol(t, 2)
	g.endGroupBlock(controllerapi.BlockDone)
	g.endGroupBlock(controllerapi.BlockFailed)
	g.endGroupBlock(controllerapi.BlockDone)
	g.endGroupBlock(controllerapi.BlockDone)
	g.againGroupBlock("E", 0)
	g.endGroupBlock(controllerapi.BlockDone)
	require.Equal(t, 1, g.taken, "the way back must carry the group into an earlier round")
}

func TestRunProtocolModel_GroupIncludesResultsAfterAnUnstartedItem(t *testing.T) {
	t.Parallel()
	g := fixedGroupProtocol(t, 3)
	g.endGroupBlock(controllerapi.BlockDone)
	g.endGroupBlock(controllerapi.BlockDone)
	g.endGroupBlock(controllerapi.BlockFailed)
	g.endGroupBlock(controllerapi.BlockFailed)
	g.endGroupBlock(controllerapi.BlockDone)
	g.againGroupBlock("L", 3)
	g.endGroupBlock(controllerapi.BlockStopped)
	require.Equal(t, controllerapi.RunStopped, g.state)
}

func fixedGroupProtocol(t *testing.T, items int) *groupProtocol {
	t.Helper()
	f := newFixture(t)
	f.withoutSync()
	return newGroupProtocol(startProtocol(f, nil, groupProtocolPipeline(true)), items)
}

func newGroupProtocol(p *protocol, items int) *groupProtocol {
	g := &groupProtocol{
		protocol: p,
		list:     []string{"one", "two", "three"}[:items],
		goOn:     p.definition.Blocks[1].Group.ForEach.GoOn,
	}
	rows := p.rows()
	require.Len(p.t, rows, 1)
	g.base = rows[0].id - 1
	g.start("A")
	g.trace = append(g.trace, fmt.Sprintf("start group pipeline with %d items", items))
	g.compare()
	return g
}

func (g *groupProtocol) drive() {
	for again := 0; ; {
		if g.active == 0 {
			if again == 2 || g.pick(3) == 0 {
				return
			}

			again++
			g.pickAgain()
			continue
		}

		switch g.pick(9) {
		case 0:
			g.stopGroupRun()
		case 1:
			g.endGroupBlock(controllerapi.BlockStopped)
		case 2, 3:
			g.endGroupBlock(controllerapi.BlockFailed)
		default:
			g.endGroupBlock(controllerapi.BlockDone)
		}
	}
}

func (g *groupProtocol) pickAgain() {
	var targets []protocolRow
	for _, row := range g.expected {
		if row.counted == pipeline.CountedNow && (row.block != "E" || g.group != 0) {
			targets = append(targets, row)
		}
	}

	row := targets[g.pick(len(targets))]
	g.againGroupBlock(row.block, row.item)
}

func (g *groupProtocol) endGroupBlock(state controllerapi.BlockState) {
	g.t.Helper()
	row := g.expected[g.active-1]
	g.trace = append(g.trace, fmt.Sprintf("end %s item %d as %s", row.block, row.item, state))
	output := pipeline.Output{State: state}
	if row.block == "A" && state == controllerapi.BlockDone {
		output.Text = strings.Join(g.list, "\n")
	}

	g.result = 0
	g.modelEnd(state)
	_, err := g.store.EndBlock(g.t.Context(), g.base+row.id, output)
	require.NoError(g.t, err, "%v", g.trace)
	g.compare()
}

func (g *groupProtocol) stopGroupRun() {
	g.t.Helper()
	g.trace = append(g.trace, "stop group pipeline")
	g.result = 0
	g.modelStop()
	_, err := g.store.StopRun(g.t.Context(), g.run)
	require.NoError(g.t, err, "%v", g.trace)
	g.compare()
}

func (g *groupProtocol) againGroupBlock(block string, item int) {
	g.t.Helper()
	g.trace = append(g.trace, fmt.Sprintf("again %s item %d", block, item))
	g.result = 0
	g.modelAgain(block, item)
	_, err := g.store.RunAgain(g.t.Context(), g.run, block, item)
	require.NoError(g.t, err, "%v", g.trace)
	g.compare()
}

func (g *groupProtocol) compare() {
	g.t.Helper()
	rows := g.rows()
	for i := range rows {
		rows[i].id -= g.base
		rows[i].held = nil
		if rows[i].groupID != 0 {
			rows[i].groupID -= g.base
		}
	}

	require.Equal(g.t, g.expected, rows, "%v", g.trace)
	var state controllerapi.RunState
	require.NoError(g.t, g.db.QueryRowContext(g.t.Context(), `SELECT state FROM runs WHERE id = ?`, g.run).Scan(&state))
	require.Equal(g.t, g.state, state, "%v", g.trace)
	if g.result != 0 {
		g.compareGroupResult()
	}
}

func (g *groupProtocol) compareGroupResult() {
	g.t.Helper()
	var want []groupProtocolResult
	for _, row := range g.expected {
		if row.groupID == g.result && row.counted != pipeline.CountedNo {
			want = append(want, groupProtocolResult{Item: g.list[row.item-1], State: row.state})
		}
	}

	slices.SortFunc(want, func(a, b groupProtocolResult) int {
		return slices.Index(g.list, a.Item) - slices.Index(g.list, b.Item)
	})
	output, err := g.store.HandedOn(g.t.Context(), g.base+g.result)
	require.NoError(g.t, err)
	var got []groupProtocolResult
	require.NoError(g.t, json.Unmarshal([]byte(output), &got))
	require.Equal(g.t, want, got, "%v", g.trace)
}
