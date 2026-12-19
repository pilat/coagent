package sessionwire

// MCPServer holds a registry definition; environment values retain their references verbatim.
type MCPServer struct {
	Name     string
	Command  string
	Args     []string
	Env      map[string]string
	Enabled  bool
	Revision string
}
