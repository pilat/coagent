package daemon

import "errors"

var errParkSuperseded = errors.New("budget park superseded")

var errNeighbourBusy = errors.New("another tree of the project is busy")
