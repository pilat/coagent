package sessionbuild

import (
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func registerSessionTools(reg *tool.Registry, in BuildInput, set *registry.Set, browserAvailable bool) {
	reg.Register(builtin.NewSkillTool(in.Loader))

	if in.Record.ProjectID != 0 && in.MemoryStore != nil {
		reg.Register(builtin.NewMemorySaveTool(in.MemoryStore, in.Record.ProjectID))
		reg.Register(builtin.NewMemoryDeleteTool(in.MemoryStore, in.Record.ProjectID))
	}

	if in.Subagents != nil {
		reg.Register(builtin.NewTaskTool(
			in.Subagents, in.Record.ID, set, in.Loader, in.SubagentCandidates, browserAvailable,
		))
		reg.Register(builtin.NewGetSubagentResultTool(in.Subagents, in.Record.ID))
		reg.Register(builtin.NewSendToSubagentTool(in.Subagents, in.Record.ID))
		reg.Register(builtin.NewStopSubagentTool(in.Subagents, in.Record.ID))
	}

	if in.OrchestratorMode {
		for _, candidate := range builtin.NewOrchestratorTools(in.Orchestrator, in.Record.ID) {
			reg.Register(candidate)
		}
	}

	for _, ownerTool := range in.OwnerTools {
		reg.Register(ownerTool)
	}
}
