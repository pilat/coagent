package managerdiscovery

import "github.com/pilat/coagent/internal/controllerapi"

// pipeline returns the blocks that every project has for now.
func (s *Service) pipeline() []controllerapi.Block {
	block := controllerapi.Block{
		Kind:           controllerapi.BlockKindAI,
		StartCondition: controllerapi.StartConditionRunStarted,
	}
	if s.cfg != nil {
		block.Model = s.cfg.DefaultModel()
	}

	return []controllerapi.Block{block}
}
