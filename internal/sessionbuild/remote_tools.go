package sessionbuild

import (
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func registerRemoteTools(reg *tool.Registry, in BuildInput) {
	if in.Record.ParentID == 0 {
		reg.Register(builtin.NewConfigEdit(in.Record.ID, in.Configuration))
		reg.Register(builtin.NewConfigRead(in.Record.ID, in.Configuration))
	}

	if in.Tree.WebSearch && !registry.IntegratedSearchDisabled(in.Record.AgentType) {
		reg.Register(builtin.NewWebSearchTool(in.WebSearch, in.Record.ID))
	}
}
