package pipeline

import (
	"maps"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

var listFormats = []controllerapi.ListFormat{"", controllerapi.ListLines, controllerapi.ListJSON}

// level is where the validator reads: the pipeline itself or the inside of one of its groups.
type level struct {
	definition controllerapi.Pipeline
	// graph is nil while the whole document is too large for graph work.
	graph *controllerapi.Pipeline
	// group is the name of the group, empty for the pipeline itself.
	group string
	// outside holds the blocks before the group: what is inside reads them, too.
	outside map[string]bool
	// item reports whether there is an item to read.
	item bool
}

func (v *validator) checkBlock(block controllerapi.Block, checkModel CheckModel) {
	if block.Kind == controllerapi.BlockKindGroup {
		v.checkGroup(block, checkModel)
		return
	}

	if block.Group != nil {
		v.report(block.Name, "Only a group holds other blocks.")
	}

	if block.Kind == controllerapi.BlockKindAI {
		v.checkAI(block, checkModel)
		return
	}

	v.checkCommand(block)
}

func (v *validator) checkGroup(block controllerapi.Block, checkModel CheckModel) {
	if block.AI != nil || block.Script != "" {
		v.report(block.Name, "A group has no message and no program of its own.")
	}

	if v.group != "" {
		v.report(block.Name, "A group cannot stand inside another group.")
		return
	}

	if block.Group == nil || len(block.Group.Blocks) == 0 {
		v.report(block.Name, "The group has no blocks.")
		return
	}

	if each := block.Group.ForEach; each != nil {
		v.checkList(block.Name, *each)
	}

	around := v.level
	v.level = level{
		definition: Inside(around.definition, block),
		group:      block.Name,
		outside:    v.known(block.Name),
		item:       block.Group.ForEach != nil,
	}

	v.checkBlocks(checkModel)
	v.level = around
}

func (v *validator) checkList(group string, each controllerapi.ForEach) {
	if !slices.Contains(listFormats, each.Format) {
		v.report(group, "There is no format of a list called %q.", each.Format)
	}

	list := strings.TrimSpace(each.List)
	if placeholder.FindString(list) != list || list == "" {
		v.report(group, "The list is one reference, such as {{Block}} or {{input.NAME}}, and nothing else.")
		return
	}

	v.checkReferences("The list", list, v.known(group),
		func(format string, args ...any) { v.report(group, format, args...) })
}

// known returns the blocks that can run before this one, or nil without a graph.
func (v *validator) known(block string) map[string]bool {
	if v.graph == nil {
		return nil
	}

	known := earlier(*v.graph, block)
	maps.Copy(known, v.outside)

	return known
}
