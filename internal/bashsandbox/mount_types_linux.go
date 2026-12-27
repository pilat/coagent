//go:build linux

package bashsandbox

const (
	opBindRO opKind = iota
	opBindRW
	opTmpfs
	opEmptyFile
	opProc
	opDev
	opImage
)

type opKind uint8

// source is pinned before launch unless an optional operation is dropped.
// Only an image whose original file is gone needs a private copy.
type mountOp struct {
	kind     opKind
	source   string
	target   string
	fd       int
	optional bool
}

type mountPlan struct {
	ops []mountOp
}

type mountInfoEntry struct {
	mountPoint string
	fsType     string
}
