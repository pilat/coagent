package registry

// IntegratedSearchDisabled reports the built-in policy without reading project files.
func IntegratedSearchDisabled(agentType string) bool {
	return builtinAgentTypes[AgentType(agentType)].DisableIntegratedSearch
}
