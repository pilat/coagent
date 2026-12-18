package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Read ahead so a secret crossing the tail's start can be omitted whole.
const processOutputRedactionMargin = 64 * 1024

// BackgroundProcesses pages through advertised processes owned by the session's subtree.
func (s *Service) BackgroundProcesses(
	ctx context.Context,
	sessionID int64,
	before string,
	limit int,
) ([]controllerapi.BackgroundProcessInfo, bool, error) {
	tree, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}

	owners, err := tree.subtree(sessionID)
	if err != nil {
		return nil, false, err
	}

	rows, more, err := s.processStore.ListAdvertisedBySessions(ctx, owners, before, limit)
	if err != nil {
		return nil, false, fmt.Errorf("list background processes: %w", err)
	}

	infos, err := s.backgroundProcessInfos(ctx, rows, tree.byID[sessionID].ProjectID)
	if err != nil {
		return nil, false, err
	}

	return infos, more, nil
}

// BackgroundProcessOutput returns the captured byte tail and the process observed before that read.
func (s *Service) BackgroundProcessOutput(
	ctx context.Context,
	sessionID int64,
	processID string,
	maxBytes int,
) (controllerapi.BackgroundProcessOutput, error) {
	tree, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, err
	}

	owners, err := tree.subtree(sessionID)
	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, err
	}

	row, err := s.processStore.GetProcess(ctx, processID)
	if errors.Is(err, sessionwire.ErrProcessNotFound) ||
		(err == nil && (row.AdvertisedAt == nil || !slices.Contains(owners, row.SessionID))) {
		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf("background process %s not found", processID)
	}

	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf("read background process: %w", err)
	}

	infos, err := s.backgroundProcessInfos(ctx, []sessionwire.Process{row}, tree.byID[sessionID].ProjectID)
	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, err
	}

	output, omitted, err := backgroundprocess.ReadTail(row.OutputPath, int64(maxBytes)+processOutputRedactionMargin)
	if errors.Is(err, os.ErrNotExist) {
		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf(
			"the captured output of background process %s is no longer on disk", processID,
		)
	}

	if err != nil {
		if pathError, ok := errors.AsType[*os.PathError](err); ok {
			err = pathError.Err
		}

		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf("read background process output: %w", err)
	}

	masked, dropped := logger.RedactTail(string(output), maxBytes)
	output = []byte(masked)
	omitted += int64(dropped)

	return controllerapi.BackgroundProcessOutput{
		Process:      infos[0],
		Output:       output,
		OmittedBytes: omitted,
	}, nil
}
