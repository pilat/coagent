package runstore

import (
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

// groupProtocol models the generated A -> E(L) -> R pipeline with one successful way from E back to A.
// Each L is terminal for its item. Expected rows and item results are built without the store or pipeline rules.
type groupProtocol struct {
	*protocol
	expected []protocolRow
	state    controllerapi.RunState
	group    int64
	active   int64
	base     int64
	list     []string
	goOn     bool
	usedWay  bool
	result   int64
}

func (g *groupProtocol) add(block string, state controllerapi.BlockState, groupID int64, item int) int64 {
	id := int64(len(g.expected) + 1)
	g.expected = append(g.expected, protocolRow{
		id: id, block: block, groupID: groupID, item: item, state: state, counted: pipeline.CountedNow,
	})
	return id
}

func (g *groupProtocol) start(block string) {
	g.active = g.add(block, controllerapi.BlockRunning, 0, 0)
	g.state = controllerapi.RunRunning
}

func (g *groupProtocol) startItem(item int) {
	g.active = g.add("L", controllerapi.BlockRunning, g.group, item)
	g.state = controllerapi.RunRunning
}

func (g *groupProtocol) modelEnd(state controllerapi.BlockState) {
	row := &g.expected[g.active-1]
	row.state, g.active = state, 0

	switch row.block {
	case "A":
		if state == controllerapi.BlockDone {
			g.group = g.add("E", controllerapi.BlockRunning, 0, 0)
			g.startItem(1)
			return
		}

		g.add("E", controllerapi.BlockSkipped, 0, 0)
		g.add("R", controllerapi.BlockSkipped, 0, 0)
		g.state = g.outerEndState()
	case "L":
		if next := g.waitingItem(); next != 0 &&
			(state == controllerapi.BlockDone || state == controllerapi.BlockFailed && g.goOn) {
			g.startItem(next)
			return
		}

		g.finishGroup(true)
	case "R":
		g.state = g.outerEndState()
	}
}

func (g *groupProtocol) modelStop() {
	row := &g.expected[g.active-1]
	row.state, g.active = controllerapi.BlockStopped, 0
	g.state = controllerapi.RunStopped
	if row.groupID != 0 {
		g.finishGroup(false)
	}
}

func (g *groupProtocol) finishGroup(advance bool) {
	state := controllerapi.BlockDone
	for _, row := range g.currentItems() {
		if row.state == controllerapi.BlockStopped {
			state = controllerapi.BlockStopped
			break
		}

		if row.state == controllerapi.BlockFailed {
			state = controllerapi.BlockFailed
		}
	}

	g.expected[g.group-1].state, g.result = state, g.group
	switch {
	case !advance:
		return
	case state == controllerapi.BlockStopped:
		g.add("R", controllerapi.BlockSkipped, 0, 0)
		g.state = controllerapi.RunStopped
	case state == controllerapi.BlockDone && !g.usedWay:
		for i := range g.expected {
			if g.expected[i].counted == pipeline.CountedNow {
				g.expected[i].counted = pipeline.CountedRound
			}
		}

		g.usedWay, g.group = true, 0
		g.taken++
		g.start("A")
	default:
		g.start("R")
	}
}

func (g *groupProtocol) modelAgain(block string, item int) {
	for i := range g.expected {
		row := &g.expected[i]
		if block == "A" || row.block == "R" ||
			block != "R" && row.counted == pipeline.CountedRound ||
			block != "R" && row.groupID == g.group && g.group != 0 &&
				(row.item == item || row.state != controllerapi.BlockDone) {
			row.counted = pipeline.CountedNo
		}
	}

	switch block {
	case "A":
		g.group, g.usedWay = 0, false
		g.start("A")
	case "R":
		g.start("R")
	default:
		g.usedWay = false
		if block == "E" && g.expected[g.group-1].state == controllerapi.BlockDone {
			g.expected[g.group-1].counted = pipeline.CountedNo
			for i := range g.expected {
				if g.expected[i].groupID == g.group {
					g.expected[i].counted = pipeline.CountedNo
				}
			}

			g.group = g.add("E", controllerapi.BlockRunning, 0, 0)
		}

		g.expected[g.group-1].state = controllerapi.BlockRunning
		if item == 0 {
			item = g.waitingItem()
		}

		g.startItem(item)
	}
}

func (g *groupProtocol) waitingItem() int {
	current := g.currentItems()
	for item := 1; item <= len(g.list); item++ {
		if !slices.ContainsFunc(current, func(row protocolRow) bool { return row.item == item }) {
			return item
		}
	}

	return 0
}

func (g *groupProtocol) currentItems() []protocolRow {
	var items []protocolRow
	for _, row := range g.expected {
		if row.groupID != 0 && row.groupID == g.group && row.counted == pipeline.CountedNow {
			items = append(items, row)
		}
	}

	return items
}

func (g *groupProtocol) outerEndState() controllerapi.RunState {
	state := controllerapi.RunSucceeded
	for _, row := range g.expected {
		if row.groupID != 0 || row.counted != pipeline.CountedNow {
			continue
		}

		if row.state == controllerapi.BlockStopped {
			return controllerapi.RunStopped
		}

		if row.state == controllerapi.BlockFailed && row.block != "E" {
			state = controllerapi.RunFailed
		}
	}

	return state
}
