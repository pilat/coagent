package sessionwire

// Tree carries only the facts an agent needs for its own environment.
type Tree struct {
	ProjectID int64  `json:"project_id"`
	WorkDir   string `json:"work_dir"`
	// Image is the one that the run's pipeline names for its box; empty means the default image.
	Image     string         `json:"image,omitempty"`
	WebSearch bool           `json:"web_search"`
	Browser   Browser        `json:"browser"`
	Models    []CatalogModel `json:"models"`
	// VirtualKeys stand in for secrets in the tree's box environment.
	VirtualKeys map[string]string `json:"virtual_keys,omitempty"`
}

// Browser carries the configured type without exposing its server's launch settings.
type Browser struct {
	MCPServer string   `json:"mcp_server"`
	Model     string   `json:"model"`
	Effort    string   `json:"effort"`
	Tools     []string `json:"tools"`
}

// CatalogModel preserves display labels, including provider identifiers, without
// exposing provider settings, credentials or prices.
type CatalogModel struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	DisplayName     string   `json:"display_name"`
	Tags            []string `json:"tags"`
	ContextWindow   int      `json:"context_window"`
	InputModalities []string `json:"input_modalities"`
	EffortLevels    []string `json:"effort_levels"`
	AcceptedEfforts []string `json:"accepted_efforts"`
	NativeSearch    bool     `json:"native_search"`
}
