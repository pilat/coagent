package pipeline

import (
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	undecided verdict = iota
	starts
	skips
)

// verdict is what the connections to a block say about it.
type verdict uint8

// Move is what follows from the executions of a run so far. The executions of the blocks in Round become an
// earlier round before anything starts.
type Move struct {
	Start []controllerapi.Block
	Skip  []controllerapi.Block
	Round []string
	State controllerapi.RunState
}

// position is the one execution of each block that decides what comes next.
type position struct {
	definition controllerapi.Pipeline
	paths      paths
	now        map[string]Execution
}

// Next derives a run's move from its executions: a block starts once every connection to it is settled, one of them
// arrived and none refuses. No block waits for a way back, but what comes after a loop waits until the loop is over.
func Next(definition controllerapi.Pipeline, executions []Execution) Move {
	at := position{
		definition: definition,
		paths:      findPaths(definition),
		now:        make(map[string]Execution, len(definition.Blocks)),
	}

	for _, execution := range executions {
		if execution.Counted == CountedNow {
			at.now[execution.Block] = execution
		}
	}

	move := at.goForward()
	at.goBack(&move)
	move.State = at.runState()

	return move
}

func (p *position) goForward() Move {
	var move Move

	// Skipping a block settles its own connections, so the blocks are read again until nothing changes.
	for changed := true; changed; {
		changed = false

		for _, block := range p.definition.Blocks {
			if _, begun := p.now[block.Name]; begun {
				continue
			}

			switch p.judge(block.Name) {
			case starts:
				p.now[block.Name] = Execution{State: controllerapi.BlockRunning}
				move.Start = append(move.Start, block)
			case skips:
				p.now[block.Name] = Execution{State: controllerapi.BlockSkipped}
				move.Skip = append(move.Skip, block)
			case undecided:
				continue
			}

			changed = true
		}
	}

	return move
}

func (p *position) judge(block string) verdict {
	arrived, refused := false, false

	for _, connection := range p.paths.ahead.Connections {
		if connection.To != block {
			continue
		}

		if connection.From == start {
			arrived = true
			continue
		}

		source, begun := p.now[connection.From]
		if !begun || !source.State.Ended() || p.turns(connection.From, block) {
			return undecided
		}

		if slices.Contains(source.Held, block) {
			arrived = true
		} else if p.refuses(connection.From, block) {
			refused = true
		}
	}

	if arrived && !refused {
		return starts
	}

	return skips
}

// turns reports whether the source may be carried out again before the block's turn: a way back over it is due,
// or the loop it is on, and the block is not, has not ended.
func (p *position) turns(source, block string) bool {
	for _, back := range p.paths.back {
		latch := p.now[back.From]

		if slices.Contains(latch.Held, back.To) && p.paths.covers(back.To, source) {
			return true
		}

		loop := p.paths.loops[back.To]
		if loop[source] && !loop[block] && p.loopOpen(loop) {
			return true
		}
	}

	return false
}

func (p *position) loopOpen(blocks map[string]bool) bool {
	for _, back := range p.paths.back {
		if !blocks[back.From] {
			continue
		}

		source, begun := p.now[back.From]
		if !begun || !source.State.Ended() || slices.Contains(source.Held, back.To) {
			return true
		}
	}

	return false
}

// refuses reports whether the source ended and took no way that leads to the block. A skipped source says what the
// blocks before it say, so a failure is not forgotten behind a block that it kept from starting.
func (p *position) refuses(source, block string) bool {
	asked := map[string]bool{source: true}
	pending := []string{source}

	for len(pending) > 0 {
		at := pending[0]
		pending = pending[1:]

		if ended := p.now[at]; ended.State != controllerapi.BlockSkipped {
			if !slices.ContainsFunc(ended.Held, func(next string) bool { return p.paths.covers(next, block) }) {
				return true
			}

			continue
		}

		for _, connection := range p.paths.ahead.Connections {
			if connection.To == at && connection.From != start && !asked[connection.From] {
				asked[connection.From] = true

				pending = append(pending, connection.From)
			}
		}
	}

	return false
}

// goBack takes at most one way back; the start of its target is what makes the caller ask again. The nearest goes
// first, so an inner loop turns before the one around it.
func (p *position) goBack(move *Move) {
	var target string
	var round map[string]bool

	for _, back := range p.paths.back {
		if !slices.Contains(p.now[back.From].Held, back.To) {
			continue
		}

		if covered := p.paths.round(back.To); !p.runs(covered) && (round == nil || len(covered) < len(round)) {
			target = back.To
			round = covered
		}
	}

	if round == nil {
		return
	}

	for block := range round {
		delete(p.now, block)
		move.Round = append(move.Round, block)
	}

	slices.Sort(move.Round)

	index := slices.IndexFunc(p.definition.Blocks, func(block controllerapi.Block) bool { return block.Name == target })
	block := p.definition.Blocks[index]
	p.now[target] = Execution{State: controllerapi.BlockRunning}

	move.Start = append(move.Start, block)
	move.Skip = slices.DeleteFunc(move.Skip, func(skipped controllerapi.Block) bool { return round[skipped.Name] })
}

func (p *position) runs(blocks map[string]bool) bool {
	for block := range blocks {
		if p.now[block].State == controllerapi.BlockRunning {
			return true
		}
	}

	return false
}

func (p *position) runState() controllerapi.RunState {
	present := make(map[controllerapi.BlockState]bool)
	deadEnd := false

	for _, execution := range p.now {
		present[execution.State] = true
		deadEnd = deadEnd || execution.DeadEnd
	}

	switch {
	case present[controllerapi.BlockRunning]:
		return controllerapi.RunRunning
	case present[controllerapi.BlockStopped]:
		return controllerapi.RunStopped
	case deadEnd:
		return controllerapi.RunFailed
	default:
		return controllerapi.RunSucceeded
	}
}
