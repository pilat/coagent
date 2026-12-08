package controllerapi

// FileInfo names a file exchanged with a session on the daemon's host.
type FileInfo struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}
