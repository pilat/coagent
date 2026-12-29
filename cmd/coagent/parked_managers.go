package main

import (
	"errors"

	"github.com/pilat/coagent/internal/localapi"
)

const managersParked = "the Telegram manager is parked in this version and is not started"

var _ localapi.ManagerRuntime = parkedManagers{}

// parkedManagers answers status for configured managers, none of which this binary links.
type parkedManagers struct{}

func (parkedManagers) RunningIDs() []string {
	return nil
}

func (parkedManagers) StartError(string) error {
	return errors.New(managersParked)
}
