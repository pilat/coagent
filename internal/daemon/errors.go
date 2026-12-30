package daemon

import "errors"

var errParkSuperseded = errors.New("budget park superseded")

var errNeighbourBusy = errors.New("another tree of the project is busy")

var errBoxAtWork = errors.New(
	"a run or a background process is still at work in the box, or its agent has not left yet; stop it and try again",
)
