package main

import (
	"errors"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/logger"
)

const (
	managersParked       = "managers are parked in this version and are not started"
	driverTelegram       = "telegram"
	unknownManagerDriver = "unknown driver"
)

var _ localapi.ManagerRuntime = parkedManagers{}

// parkedManagers answers status for configured managers, none of which this binary links.
type parkedManagers struct{}

func (parkedManagers) RunningIDs() []string {
	return nil
}

func (parkedManagers) StartError(string) error {
	return errors.New(managersParked)
}

// statusConfig masks manager fields because the parked section is not validated
// and an id or driver can contain a secret.
func statusConfig(cfg *config.Config) *config.Config {
	copied := *cfg

	if cfg.UnifiedConfig == nil {
		return &copied
	}

	unified := *cfg.UnifiedConfig
	unified.Managers = statusManagers(unified.Managers)
	copied.UnifiedConfig = &unified

	return &copied
}

func statusManagers(entries []config.ManagerEntry) []config.ManagerEntry {
	managers := make([]config.ManagerEntry, len(entries))

	for i, entry := range entries {
		driver := unknownManagerDriver

		if entry.Driver == driverTelegram {
			driver = driverTelegram
		}

		managers[i] = config.ManagerEntry{
			ID:      logger.Redact(entry.ID),
			Driver:  driver,
			Enabled: entry.Enabled,
		}
	}

	return managers
}
