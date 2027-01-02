package daemon

import "errors"

var errParkSuperseded = errors.New("budget park superseded")

var errStoppedBlockEnd = errors.New("end the stopped session's block")

var errNeighbourBusy = errors.New("another tree of the project is busy")

var errBoxAtWork = errors.New(
	"a run or a background process is still at work in the box, or its agent has not left yet; stop it and try again",
)

var errBoxEntered = errors.New("new work has started in the box while it was being stopped; try again")
