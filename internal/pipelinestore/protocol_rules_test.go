package pipelinestore

import (
	"slices"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func generatePipeline(pick choose) controllerapi.Pipeline {
	nested := pipelinetest.Connected("ABCDE", ">A", "A>B", "B>C", "C!B/2", "C>D", "D!A/2", "D>E", "A>E")
	if pick(3) == 0 {
		return nested
	}
	for range 20 {
		definition := randomPipeline(pick)
		if len(pipeline.Validate(definition,
			func(string, string) error { return nil }, func(string) error { return nil })) == 0 {
			return definition
		}
	}
	return nested
}

func randomPipeline(pick choose) controllerapi.Pipeline {
	outcomes := []controllerapi.ConnectionOutcome{
		controllerapi.OnSuccess,
		controllerapi.OnFailure,
		controllerapi.OnAlways,
	}
	size := 2 + pick(5)
	definition := pipelinetest.Connected("ABCDEF"[:size], ">A")
	name := func(at int) string { return definition.Blocks[at].Name }
	connect := func(from string, to, limit int) {
		connection := controllerapi.Connection{From: from, To: name(to), On: outcomes[pick(3)], Limit: limit}
		if from == "" {
			connection.On = controllerapi.OnSuccess
			connection.Limit = 0
		} else if pick(4) == 0 {
			connection.Test = []*controllerapi.ConnectionTest{
				{Value: "{{" + from + "}}", Operator: controllerapi.TestContains, Against: "yes"},
				{Value: "{{" + from + "}}", Operator: controllerapi.TestContainsNot, Against: "yes"},
				{Value: "{{" + from + ".json.n}}", Operator: controllerapi.TestGreater, Against: "0"},
			}[pick(3)]
		}
		definition.Connections = append(definition.Connections, connection)
	}
	for at := 1; at < size; at++ {
		if source := pick(at + 1); source == at {
			connect("", at, 0)
		} else {
			connect(name(source), at, pick(3))
		}
	}
	for range pick(3) {
		to := 1 + pick(size-1)
		connect(name(pick(to)), to, 0)
	}
	for range pick(3) {
		from := pick(size)
		connect(name(from), pick(from+1), 1+pick(2))
	}
	return definition
}

// checkRound lets a way back set aside only what lies ahead of its target, so an inner one leaves the outer alone.
func (p *protocol) checkRound(before, rows []protocolRow) {
	p.t.Helper()
	turned := false
	for i, row := range before {
		if row.counted == rows[i].counted {
			continue
		}
		turned = true
		if !slices.ContainsFunc(rows[len(before):], func(started protocolRow) bool {
			return started.state == controllerapi.BlockRunning && p.liesAhead(started.block, row.block, nil)
		}) {
			p.fail("%s went to an earlier round although no target that starts leads to it", row.block)
		}
	}
	if turned {
		p.taken++
	}
}

func (p *protocol) liesAhead(from, to string, seen []string) bool {
	return from == to || slices.ContainsFunc(p.definition.Connections, func(c controllerapi.Connection) bool {
		return c.From == from && !p.waysBack[c] && !slices.Contains(seen, c.To) &&
			p.liesAhead(c.To, to, append(slices.Clone(seen), c.To))
	})
}

func (p *protocol) checkCounts(rows []protocolRow) {
	p.t.Helper()
	now := make(map[string]int)
	holds := make(map[[2]string]int)
	carriedOut := 0
	for _, row := range rows {
		if row.counted == pipeline.CountedNow {
			now[row.block]++
		}
		if row.id > p.since {
			for _, target := range row.held {
				holds[[2]string{row.block, target}]++
			}
			if row.state != controllerapi.BlockSkipped {
				carriedOut++
			}
		}
		if len(row.held) > 0 && row.state != controllerapi.BlockDone && row.state != controllerapi.BlockFailed {
			p.fail("%s led on although it is %s", row.block, row.state)
		}
	}
	for block, count := range now {
		if count > 1 {
			p.fail("%d executions of %s count now", count, block)
		}
	}
	limits := 0
	for _, connection := range p.definition.Connections {
		limits += connection.Limit
		if held := holds[[2]string{connection.From, connection.To}]; connection.Limit > 0 && held > connection.Limit {
			p.fail("%s to %s held %d times", connection.From, connection.To, held)
		}
	}
	// Between two uses of a limit each way back is taken at most once, and a round carries out a block once.
	bound := len(p.definition.Blocks) * (1 + (limits+1)*len(p.waysBack))
	if carriedOut > bound {
		p.fail("%d executions, more than %d", carriedOut, bound)
	}
}

func (p *protocol) checkState(rows []protocolRow) {
	p.t.Helper()
	details, err := p.store.Run(p.t.Context(), p.run)
	require.NoError(p.t, err)
	runs := slices.ContainsFunc(rows, func(row protocolRow) bool { return row.state == controllerapi.BlockRunning })
	if details.Run.State.Ended() == runs || (details.Run.EndedAt == nil) != runs {
		p.fail("the run is %s while something runs: %v", details.Run.State, runs)
	}
}

// checkStart asks every connection to the block what it says: it must be settled, and the block starts exactly when
// one arrived and none refuses.
func (p *protocol) checkStart(row protocolRow, before, rows []protocolRow) {
	p.t.Helper()
	now := make(map[string]protocolRow)
	for _, other := range rows {
		if other.counted == pipeline.CountedNow && other.id != row.id {
			now[other.block] = other
		}
	}
	arrived, refused := false, false
	for _, connection := range p.definition.Connections {
		if connection.To != row.block {
			continue
		}
		if p.waysBack[connection] {
			if row.state != controllerapi.BlockSkipped && p.ledBack(connection, before, rows) {
				return
			}
			continue
		}
		if connection.From == "" {
			arrived = true
			continue
		}
		source, begun := now[connection.From]
		if !begun || !source.state.Ended() {
			p.fail("%s is %s before %s has ended", row.block, row.state, connection.From)
		}
		if p.canTurn(connection.From, row.block, now) {
			p.fail("%s is %s while the loop of %s can still turn", row.block, row.state, connection.From)
		}
		arrived = arrived || slices.Contains(source.held, row.block)
		refused = refused || p.refuses(connection.From, row.block, now)
	}
	if starts := arrived && !refused; starts == (row.state == controllerapi.BlockSkipped) {
		p.fail("%s is %s although arrived is %v and refused is %v", row.block, row.state, arrived, refused)
	}
}

func (p *protocol) isJoin(block string) bool {
	incoming := 0
	for _, connection := range p.definition.Connections {
		if connection.To == block && connection.From != "" && !p.waysBack[connection] {
			incoming++
		}
	}
	return incoming > 1
}

// refuses follows skipped blocks back to those that ended: one of them that took no way to the block refuses it.
func (p *protocol) refuses(source, block string, now map[string]protocolRow) bool {
	if now[source].state != controllerapi.BlockSkipped {
		return !slices.ContainsFunc(now[source].held, func(next string) bool { return p.liesAhead(next, block, nil) })
	}
	return slices.ContainsFunc(p.definition.Connections, func(c controllerapi.Connection) bool {
		return c.To == source && c.From != "" && !p.waysBack[c] && p.refuses(c.From, block, now)
	})
}

func (p *protocol) ledBack(connection controllerapi.Connection, before, rows []protocolRow) bool {
	for i, previous := range before {
		row := rows[i]
		if previous.counted == pipeline.CountedNow && row.counted == pipeline.CountedRound &&
			row.block == connection.From && slices.Contains(row.held, connection.To) {
			return true
		}
	}
	return false
}

func (p *protocol) canTurn(source, block string, now map[string]protocolRow) bool {
	// On the loop is what leads to a source of a way back to the target without passing the target again.
	var leads func(from, to, target string, seen []string) bool
	leads = func(from, to, target string, seen []string) bool {
		return from == to || slices.ContainsFunc(p.definition.Connections, func(c controllerapi.Connection) bool {
			return c.From == from && c.To != target && !slices.Contains(seen, c.To) &&
				leads(c.To, to, target, append(slices.Clone(seen), c.To))
		})
	}
	onLoop := func(name, target string) bool {
		return p.liesAhead(target, name, nil) && slices.ContainsFunc(p.definition.Connections,
			func(c controllerapi.Connection) bool {
				return p.waysBack[c] && c.To == target && leads(name, c.From, target, nil)
			})
	}
	for back := range p.waysBack {
		latch, begun := now[back.From]
		if slices.Contains(latch.held, back.To) && p.liesAhead(back.To, source, nil) {
			return true
		}
		over := begun && latch.state.Ended()
		if !over && onLoop(source, back.To) && !onLoop(block, back.To) {
			return true
		}
	}
	return false
}

// everyPathPasses walks each path from the start without repeating a block; it shares nothing with the product.
func everyPathPasses(definition controllerapi.Pipeline, through, to string) bool {
	var avoid func(at string, seen []string) bool
	avoid = func(at string, seen []string) bool {
		if at == through {
			return false
		}
		if at == to {
			return true
		}
		return slices.ContainsFunc(definition.Connections, func(c controllerapi.Connection) bool {
			return c.From == at && !slices.Contains(seen, c.To) && avoid(c.To, append(slices.Clone(seen), c.To))
		})
	}
	return !avoid("", nil)
}
