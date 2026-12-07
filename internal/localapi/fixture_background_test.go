package localapi

import (
	"context"

	"github.com/pilat/coagent/internal/controllerapi"
)

type apiProcessRead struct {
	sessionID int64
	before    string
	limit     int
	processID string
	maxBytes  int
}

func (b *apiBackend) BackgroundProcesses(
	_ context.Context,
	sessionID int64,
	before string,
	limit int,
) ([]controllerapi.BackgroundProcessInfo, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.processReads = append(b.processReads, apiProcessRead{sessionID: sessionID, before: before, limit: limit})
	return b.processes, b.processesMore, nil
}

func (b *apiBackend) BackgroundProcessOutput(
	_ context.Context,
	sessionID int64,
	processID string,
	maxBytes int,
) (controllerapi.BackgroundProcessOutput, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.processReads = append(
		b.processReads,
		apiProcessRead{sessionID: sessionID, processID: processID, maxBytes: maxBytes},
	)
	return b.processOutput, nil
}
