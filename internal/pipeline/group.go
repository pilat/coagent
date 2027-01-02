package pipeline

import (
	"maps"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Inside returns the small pipeline that a group holds, with the inputs of the whole one.
func Inside(definition controllerapi.Pipeline, group controllerapi.Block) controllerapi.Pipeline {
	inside := definition
	inside.Blocks, inside.Connections = nil, nil

	if group.Group != nil {
		inside.Blocks = group.Group.Blocks
		inside.Connections = group.Group.Connections
	}

	return inside
}

// GroupOf returns the group that holds the block; a block of the pipeline itself has none.
func GroupOf(definition controllerapi.Pipeline, block string) (controllerapi.Block, bool) {
	for _, group := range definition.Blocks {
		if group.Group != nil && declaresBlock(Inside(definition, group), block) {
			return group, true
		}
	}

	return controllerapi.Block{}, false
}

// before returns every block whose data can be there when this one starts. What is inside a group also reads what
// comes before the group.
func before(definition controllerapi.Pipeline, block string) map[string]bool {
	group, inside := GroupOf(definition, block)
	if !inside {
		return earlier(definition, block)
	}

	known := earlier(Inside(definition, group), block)
	maps.Copy(known, earlier(definition, group.Name))

	return known
}

func forEach(block controllerapi.Block) *controllerapi.ForEach {
	if block.Group == nil {
		return nil
	}

	return block.Group.ForEach
}
