package sessionbuild

import (
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

// TrailRegistry names the tool trail argument of every built-in tool, for sessions without a live registry.
func TrailRegistry() *tool.Registry { return builtin.TrailRegistry() }
