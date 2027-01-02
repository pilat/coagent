package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

const boxRunsPage = 100

// StopBox ends the work in the selected box and stops its container.
// The next agent or command starts the same container again.
func (s *Service) StopBox(ctx context.Context, projectID int64, image string) error {
	workDir, err := s.store.GetProjectWorkDir(ctx, projectID)
	if err != nil {
		return fmt.Errorf("load work directory of project %d: %w", projectID, err)
	}

	// A stop that has begun is finished even if the caller leaves.
	ctx = context.WithoutCancel(ctx)

	if err := s.stopBoxRuns(ctx, workDir, image); err != nil {
		return err
	}

	// Ending a run can wake the project's chat and give it an agent to join.
	for _, agent := range s.agents.inBox(projectID, image) {
		if err := s.stopBoxAgent(ctx, agent.rootID); err != nil {
			return fmt.Errorf("stop session %d in the box: %w", agent.rootID, err)
		}
	}

	ref := environment.BoxRef{ProjectID: projectID, WorkDir: workDir, Image: image}

	err = s.environments.StopBox(ctx, ref)
	if errors.Is(err, environment.ErrBoxInUse) {
		return errBoxEntered
	}

	if err != nil {
		return fmt.Errorf("stop the container of the box: %w", err)
	}

	return nil
}

// stopBoxRuns reads the runs again after each stop, because another one may have ended or started meanwhile.
func (s *Service) stopBoxRuns(ctx context.Context, workDir, image string) error {
	for {
		runID, err := s.boxRun(ctx, workDir, image)
		if err != nil || runID == 0 {
			return err
		}

		stopErr := s.stopRun(ctx, runID, delegate{})
		if stopErr == nil {
			continue
		}

		ended, err := s.runEndedOnItsOwn(ctx, runID)
		if err != nil {
			return err
		}

		if !ended {
			return fmt.Errorf("stop run #%d in the box: %w", runID, stopErr)
		}
	}
}

// A run may finish between the list and the stop.
func (s *Service) runEndedOnItsOwn(ctx context.Context, runID int64) (bool, error) {
	details, err := s.pipelines.Run(ctx, runID)
	if err != nil {
		return false, fmt.Errorf("read run #%d after its stop failed: %w", runID, err)
	}

	return details.Run.State == controllerapi.RunSucceeded || details.Run.State == controllerapi.RunFailed, nil
}

func (s *Service) boxRun(ctx context.Context, workDir, image string) (int64, error) {
	query := controllerapi.RunQuery{
		WorkDirs: []string{workDir},
		State:    controllerapi.RunRunning,
		Limit:    boxRunsPage,
	}

	for {
		runs, more, err := s.pipelines.Runs(ctx, query)
		if err != nil {
			return 0, fmt.Errorf("list the runs of the box: %w", err)
		}

		for _, run := range runs {
			if run.Image == image {
				return run.ID, nil
			}

			query.BeforeID = run.ID
		}

		if !more {
			return 0, nil
		}
	}
}

func (s *Service) stopBoxAgent(ctx context.Context, rootID int64) error {
	if err := s.stopWorkingSession(ctx, rootID, delegate{}); err != nil {
		return err
	}

	ending, err := s.lockTreeEnding(ctx, rootID)
	if err != nil {
		return err
	}
	defer ending.end()

	return s.endTreeAgent(ctx, rootID, ending)
}
