package sessionbuild

import (
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func registerSessionTools(reg *tool.Registry, in BuildInput, set *registry.Set, browserAvailable bool) {
	reg.Register(builtin.NewSkillTool(in.Loader))

	registerLedgerTools(reg, in)
	registerRemoteTools(reg, in)

	if in.Subagents != nil {
		reg.Register(builtin.NewTaskTool(
			in.Subagents, in.Record.ID, set, in.Loader, in.Tree.Models, browserAvailable,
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

	if in.ProjectChat {
		for _, candidate := range builtin.NewProjectTools(in.Project, in.Record.ID) {
			reg.Register(candidate)
		}
	}
}
