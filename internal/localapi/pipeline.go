package localapi

import (
	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func pipeline(blocks []controllerapi.Block) *coagentv1.Pipeline {
	result := &coagentv1.Pipeline{}
	for _, block := range blocks {
		result.Blocks = append(result.Blocks, &coagentv1.Block{
			Kind:           blockKind(block.Kind),
			StartCondition: startCondition(block.StartCondition),
			Model:          block.Model,
		})
	}

	return result
}

func blockKind(kind controllerapi.BlockKind) coagentv1.BlockKind {
	switch kind {
	case controllerapi.BlockKindAI:
		return coagentv1.BlockKind_BLOCK_KIND_AI
	default:
		return coagentv1.BlockKind_BLOCK_KIND_UNSPECIFIED
	}
}

func startCondition(condition controllerapi.StartCondition) coagentv1.StartCondition {
	switch condition {
	case controllerapi.StartConditionRunStarted:
		return coagentv1.StartCondition_START_CONDITION_RUN_STARTED
	default:
		return coagentv1.StartCondition_START_CONDITION_UNSPECIFIED
	}
}
