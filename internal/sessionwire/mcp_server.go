package sessionwire

// MCPNextRunNotice describes when a registry mutation reaches a tool stack.
const MCPNextRunNotice = "Takes effect from the next run."

// MCPServer retains environment references in registry definitions; Sources carries resolved values.
type MCPServer struct {
	Name     string            `json:"name"`
	Command  string            `json:"command"`
	Args     []string          `json:"args"`
	Env      map[string]string `json:"env"`
	Enabled  bool              `json:"enabled"`
	Revision string            `json:"revision"`
}
