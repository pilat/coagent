package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func groupPipeline(
	change func(whole *controllerapi.Pipeline, group *controllerapi.GroupSettings),
) controllerapi.Pipeline {
	whole := pipelinetest.Connected("SER", ">S", "S>E", "E>R")
	inside := pipelinetest.Connected("DL", ">D", "D>L")
	group := &controllerapi.GroupSettings{
		ForEach: &controllerapi.ForEach{List: "{{S.json.todo}}", Format: controllerapi.ListJSON},
		Blocks:  inside.Blocks, Connections: inside.Connections,
	}
	group.Blocks[1].AI = &controllerapi.AISettings{Message: "{{item}}{{item.json.id}}{{D}}{{S}}"}
	whole.Blocks[1] = controllerapi.Block{Name: "E", Kind: controllerapi.BlockKindGroup, Group: group}
	if change != nil {
		change(&whole, group)
	}
	return whole
}

func groupProblems(definition controllerapi.Pipeline) []controllerapi.PipelineProblem {
	return Validate(definition, func(string, string) error { return nil }, func(string) error { return nil },
		func(string, string) error { return nil })
}

func TestValidate_AGroupHoldsASmallPipeline(t *testing.T) {
	t.Parallel()
	assert.Empty(t, groupProblems(groupPipeline(nil)))

	named := pipelinetest.Connected("A", ">A")
	named.Blocks[0].Name, named.Connections[0].To = "item", "item"
	assert.Empty(t, groupProblems(named), "a block that was called item before keeps its name")
}

func TestValidate_RefusesWhatAGroupCannotHold(t *testing.T) {
	t.Parallel()
	type change = func(*controllerapi.Pipeline, *controllerapi.GroupSettings)
	message := func(block *controllerapi.Block, text string) { block.AI = &controllerapi.AISettings{Message: text} }
	for name, test := range map[string]struct {
		change change
		want   controllerapi.PipelineProblem
	}{
		"a group in a group": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.Blocks[1] = controllerapi.Block{Name: "L", Kind: controllerapi.BlockKindGroup, Group: &controllerapi.GroupSettings{}}
		}, controllerapi.PipelineProblem{Block: "L", Text: "A group cannot stand inside another group."}},
		"no blocks": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.Blocks, g.Connections = nil, nil
		}, controllerapi.PipelineProblem{Block: "E", Text: "The group has no blocks."}},
		"a name from outside": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.Blocks[1].Name, g.Connections[1].To = "S", "S"
			message(&g.Blocks[1], "x")
		}, controllerapi.PipelineProblem{Block: "S", Text: `The name is too much like "S": scripts could not tell them apart.`}},
		"a connection across the border": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.Connections = append(g.Connections, controllerapi.Connection{From: "L", To: "R"})
		}, controllerapi.PipelineProblem{Block: "L", ConnectionTo: "R", Text: `A connection leads to "R", which is not inside group "E".`}},
		"the inside read from outside": {func(p *controllerapi.Pipeline, _ *controllerapi.GroupSettings) {
			message(&p.Blocks[2], "{{L}}")
		}, controllerapi.PipelineProblem{Block: "R", Text: `The message names "L", which is no block that can run before.`}},
		"an item without a list": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.ForEach = nil
		}, controllerapi.PipelineProblem{Block: "L", Text: `The message names "item", which is no block that can run before.`}},
		"a part the item lacks": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			message(&g.Blocks[1], "{{item.status}}")
		}, controllerapi.PipelineProblem{Block: "L", Text: "The message asks the item for something else than .json with a path."}},
		"a list that is a text": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.ForEach.List = "one of {{S}}"
		}, controllerapi.PipelineProblem{
			Block: "E", Text: "The list is one reference, such as {{Block}} or {{input.NAME}}, and nothing else.",
		}},
		"a list from later": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.ForEach.List = "{{R}}"
		}, controllerapi.PipelineProblem{Block: "E", Text: `The list names "R", which is no block that can run before.`}},
		"no way in": {func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
			g.Connections = g.Connections[:1]
			message(&g.Blocks[1], "x")
		}, controllerapi.PipelineProblem{Block: "L", Text: "No path leads here from the start of the group."}},
	} {
		assert.Contains(t, groupProblems(groupPipeline(test.change)), test.want, name)
	}
}

func TestValidate_NamesTheGroupInABadStartConnection(t *testing.T) {
	t.Parallel()
	definition := groupPipeline(func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
		g.Connections = append(g.Connections, controllerapi.Connection{To: "R"})
	})
	assert.Contains(t, groupProblems(definition), controllerapi.PipelineProblem{
		Block:        "E",
		ConnectionTo: "R",
		Text:         `A connection from the start of group "E" leads to "R", which is not inside it.`,
	})
}

func TestValidate_CountsTheBlocksOfGroups(t *testing.T) {
	t.Parallel()
	definition := groupPipeline(func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
		for len(g.Blocks) < maxBlocks-2 {
			g.Blocks = append(g.Blocks, g.Blocks[0])
		}
	})
	assert.Contains(t, groupProblems(definition),
		controllerapi.PipelineProblem{Text: "A pipeline has 1 to 30 blocks; this one has 31."})
}

func TestValidate_RefusesAnItemPathWithoutJSON(t *testing.T) {
	t.Parallel()
	definition := groupPipeline(func(_ *controllerapi.Pipeline, g *controllerapi.GroupSettings) {
		g.Blocks[1].AI.Message = "{{item..id}}"
	})
	assert.Contains(t, groupProblems(definition), controllerapi.PipelineProblem{
		Block: "L", Text: "The message asks the item for something else than .json with a path.",
	})
}
