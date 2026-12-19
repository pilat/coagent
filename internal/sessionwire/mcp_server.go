package sessionwire

// MCPNextRunNotice describes when a registry mutation reaches a tool stack.
const MCPNextRunNotice = "Takes effect from the next run."

// MCPServer holds a registry definition; environment values retain their references verbatim.
type MCPServer struct {
	Name     string
	Command  string
	Args     []string
	Env      map[string]string
	Enabled  bool
	Revision string
}
