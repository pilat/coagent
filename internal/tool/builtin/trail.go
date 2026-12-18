package builtin

import "github.com/pilat/coagent/internal/tool"

// TrailRegistry holds the built-in tools that name a tool trail argument, unwired: only their ID
// and TrailArgument are callable. It renders the trail of a session that has no live registry.
func TrailRegistry() *tool.Registry {
	reg := tool.NewRegistry()
	for _, declarer := range []tool.TrailDeclarer{
		&bashTool{}, &readTool{}, &writeTool{}, &editTool{}, &LsTool{}, &globTool{}, &grepTool{},
		&webFetchTool{}, &webSearchTool{}, &skillTool{}, &sendFileTool{},
	} {
		reg.Register(declarer)
	}

	for _, candidate := range NewOrchestratorTools(nil, 0) {
		reg.Register(candidate)
	}

	return reg
}
