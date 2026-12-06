package git

// Git command constants
const (
	// CloneDepth is the default depth for git clone operations
	CloneDepth = 1

	// fsmonitorOff is empty rather than false: git before 2.36 runs "false" as the hook.
	fsmonitorOff = "core.fsmonitor="
)
