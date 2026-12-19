package sessionbuild

import (
	"time"

	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func registerServerTools(reg *tool.Registry, in BuildInput) {
	if in.Ledgers == nil {
		return
	}

	sessionID := in.Record.ID
	reg.Register(builtin.NewSleepTool(in.Ledgers, in.WaitGuard, sessionID))

	if in.Record.ProjectID != 0 && in.MemoryStore != nil {
		reg.Register(builtin.NewMemorySaveTool(in.Ledgers, sessionID))
		reg.Register(builtin.NewMemoryDeleteTool(in.Ledgers, sessionID))
	}

	if in.Record.ParentID != 0 {
		return
	}

	reg.Register(builtin.NewScheduleTool(sessionID, in.Ledgers, time.Local))

	for _, candidate := range builtin.NewMCPRegistryTools(in.Ledgers, sessionID, in.Record.ProjectID != 0) {
		reg.Register(candidate)
	}

	reg.Register(builtin.NewBudgetTool(in.Ledgers, sessionID, in.ModelPriced))
}
