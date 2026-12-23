package environment

// AgentMode enters the private process mode before ordinary CLI dispatch.
const AgentMode = "__coagent_agent"

// Agent reports its end only after its process and stderr have drained.
type Agent interface {
	Done() <-chan struct{}
	Err() error
	Kill()
	Stale() bool
}
