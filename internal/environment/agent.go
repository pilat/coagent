package environment

const (
	// AgentMode enters the private process mode before ordinary CLI dispatch. Its arguments are the agent
	// socket, the egress socket and the loopback address of the relay.
	AgentMode = "__coagent_agent"
	// AgentReady precedes token input so the server can check the entered container's generation.
	AgentReady = "\x00"
)

// Agent reports its end only after nothing of its tree runs in the box any more.
type Agent interface {
	// Started closes once the agent runs in its box; one that fails earlier closes only Done.
	Started() <-chan struct{}
	Done() <-chan struct{}
	Err() error
	Kill()
	Stale() bool
}
