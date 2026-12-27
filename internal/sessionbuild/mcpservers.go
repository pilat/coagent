package sessionbuild

import (
	"github.com/pilat/coagent/internal/mcp"
	"github.com/pilat/coagent/internal/sessionwire"
)

func sourceMCPServers(definitions []sessionwire.MCPServer) map[string]mcp.ServerConfig {
	servers := make(map[string]mcp.ServerConfig, len(definitions))
	for _, definition := range definitions {
		servers[definition.Name] = mcp.ServerConfig{
			Revision: definition.Revision,
			Command:  definition.Command,
			Args:     definition.Args,
			Env:      definition.Env,
		}
	}

	return servers
}
