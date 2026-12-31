package pipeline_test

import (
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func (g *oracleGraph) checkMove(history []pipeline.Execution, move pipeline.Move) error {
	now := g.now(history)
	header, err := g.roundHeader(move)
	if err != nil {
		return err
	}
	if header >= 0 {
		if err := g.checkRound(history, now, move, header); err != nil {
			return err
		}
	}
	checkHistory := slices.Clone(history)
	for _, block := range move.Skip {
		if now[g.indices[block.Name]] >= 0 {
			return fmt.Errorf("skips already-counting %s", block.Name)
		}
		checkHistory = append(checkHistory, pipeline.Execution{
			Block: block.Name, State: controllerapi.BlockSkipped, Counted: pipeline.CountedNow,
		})
	}
	checkNow := g.now(checkHistory)
	for _, block := range move.Start {
		if err := g.checkStart(block.Name, header, history, now, checkHistory, checkNow); err != nil {
			return err
		}
	}
	if move.State != controllerapi.RunRunning {
		return g.checkTerminal(checkHistory, checkNow)
	}
	return nil
}

func (g *oracleGraph) roundHeader(move pipeline.Move) (int, error) {
	reset := uint16(0)
	header := -1
	for _, name := range move.Round {
		reset |= 1 << g.indices[name]
	}
	for _, block := range move.Start {
		if reset&(1<<g.indices[block.Name]) == 0 {
			continue
		}
		if header >= 0 {
			return -1, fmt.Errorf("two restart targets")
		}
		header = g.indices[block.Name]
	}
	if reset != 0 && (header < 0 || reset != g.region(header)) {
		return -1, fmt.Errorf("round is not a target and all its forward descendants")
	}
	return header, nil
}

func (g *oracleGraph) checkRound(history []pipeline.Execution, now []int, move pipeline.Move, header int) error {
	claimed := false
	for i, connection := range g.document.Connections {
		from := g.indices[connection.From]
		if g.back[i] && g.indices[connection.To] == header && now[from] >= 0 &&
			slices.Contains(history[now[from]].Held, connection.To) {
			claimed = true
		}
	}
	if !claimed {
		return fmt.Errorf("restart without a held way back")
	}
	for block, index := range now {
		if index < 0 || !slices.Contains(move.Round, history[index].Block) {
			continue
		}
		execution := history[index]
		if execution.State == controllerapi.BlockRunning {
			return fmt.Errorf("round replaces running %s", execution.Block)
		}
		if oracleRealEnd(execution.State) && block != header && g.full[block]&(1<<header) == 0 {
			return fmt.Errorf("way back to %s sets aside %s %s, which has no path back to its target",
				g.document.Blocks[header].Name, execution.State, execution.Block)
		}
	}
	return nil
}

func (g *oracleGraph) checkStart(
	name string, header int, history []pipeline.Execution, now []int,
	checkHistory []pipeline.Execution, checkNow []int,
) error {
	block := g.indices[name]
	if now[block] >= 0 && history[now[block]].State == controllerapi.BlockRunning {
		return fmt.Errorf("starts already-running %s", name)
	}
	for source, index := range now {
		if index >= 0 && history[index].State == controllerapi.BlockRunning && g.reach[source]&(1<<block) != 0 {
			return fmt.Errorf("starts %s while forward ancestor %s runs", name, history[index].Block)
		}
	}
	if block == header {
		return nil
	}
	if now[block] >= 0 {
		return fmt.Errorf("starts already-counting %s", name)
	}
	if err := g.checkHeldReturns(block, history, now); err != nil {
		return err
	}
	if !g.ruleFour(block, checkHistory, checkNow) {
		return fmt.Errorf("starts %s despite rule 4 refusal or absence of arrival", name)
	}
	return nil
}

func (g *oracleGraph) checkHeldReturns(block int, history []pipeline.Execution, now []int) error {
	for i, connection := range g.document.Connections {
		source := g.indices[connection.From]
		if !g.back[i] || now[source] < 0 {
			continue
		}

		if slices.Contains(history[now[source]].Held, connection.To) &&
			g.region(g.indices[connection.To])&(1<<block) != 0 {
			return fmt.Errorf("starts %s while held %s -> %s will repeat it",
				g.document.Blocks[block].Name, connection.From, connection.To)
		}
	}

	return nil
}

func (g *oracleGraph) checkTerminal(history []pipeline.Execution, now []int) error {
	for block := range g.size {
		if now[block] < 0 {
			return fmt.Errorf("terminal run left block %s unresolved", g.document.Blocks[block].Name)
		}
		if history[now[block]].State == controllerapi.BlockSkipped && g.ruleFour(block, history, now) {
			return fmt.Errorf("terminal run left eligible %s unstarted", g.document.Blocks[block].Name)
		}
	}
	for i, connection := range g.document.Connections {
		from := g.indices[connection.From]
		if g.back[i] && now[from] >= 0 && slices.Contains(history[now[from]].Held, connection.To) {
			return fmt.Errorf("terminal run abandoned held way back %s -> %s", connection.From, connection.To)
		}
	}
	return nil
}

func (g *oracleGraph) ruleFour(target int, history []pipeline.Execution, now []int) bool {
	arrived := false
	for i, connection := range g.document.Connections {
		if g.back[i] || g.indices[connection.To] != target {
			continue
		}
		source := g.indices[connection.From]
		if source == g.size {
			arrived = true
			continue
		}
		if now[source] < 0 || history[now[source]].State == controllerapi.BlockRunning {
			return false
		}
		if g.sourceLoopOpen(source, target, history, now) || g.refusal(source, target, history, now) {
			return false
		}
		if slices.Contains(history[now[source]].Held, connection.To) {
			arrived = true
		}
	}
	return arrived
}

func (g *oracleGraph) refusal(source, target int, history []pipeline.Execution, now []int) bool {
	frontier := uint16(1 << source)
	for range g.size {
		previous := frontier
		for block := range g.size {
			if frontier&(1<<block) == 0 || now[block] < 0 || history[now[block]].State != controllerapi.BlockSkipped {
				continue
			}
			frontier &^= 1 << block
			for from := range g.size {
				if g.forward[from]&(1<<block) != 0 {
					frontier |= 1 << from
				}
			}
		}
		if frontier == previous {
			break
		}
	}
	for block := range g.size {
		if frontier&(1<<block) == 0 || now[block] < 0 {
			continue
		}
		execution := history[now[block]]
		if oracleRealEnd(execution.State) && !g.leads(execution.Held, target) {
			return true
		}
	}
	return false
}
