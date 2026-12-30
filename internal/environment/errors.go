package environment

import "errors"

var (
	// ErrFolderMissing identifies a work directory that does not exist.
	ErrFolderMissing = errors.New("does not exist")
	// ErrNotFolder identifies a work path that is not a directory.
	ErrNotFolder = errors.New("is not a directory")
	// ErrBoxInUse refuses to change a box while an agent is inside.
	ErrBoxInUse = errors.New("the box is in use")
)
