package controllerapi

// MaxOutputFileBytes bounds each API read without limiting the kept copy's size.
const MaxOutputFileBytes = 1 << 20

// FileInfo names a file exchanged with a session on the daemon's host.
type FileInfo struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// OutputFileContent holds one bounded read and the number of bytes still following it.
type OutputFileContent struct {
	Content      []byte `json:"content"`
	OmittedBytes int64  `json:"omitted_bytes"`
}
