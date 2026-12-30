package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/environment"
)

// RemoveBox removes the project's box for image when nothing works in it.
func (s *Service) RemoveBox(ctx context.Context, projectID int64, image string, withHome bool) error {
	workDir, err := s.emptyBox(ctx, projectID, image)
	if err != nil {
		return err
	}

	ref := environment.BoxRef{ProjectID: projectID, WorkDir: workDir, Image: image}

	return boxChange(s.environments.RemoveBox(ctx, ref, withHome))
}

// ReplaceBox makes the project's box for image anew when nothing works in it.
func (s *Service) ReplaceBox(ctx context.Context, projectID int64, image string) error {
	workDir, err := s.emptyBox(ctx, projectID, image)
	if err != nil {
		return err
	}

	ref := environment.BoxRef{ProjectID: projectID, WorkDir: workDir, Image: image}

	return boxChange(s.environments.ReplaceBox(ctx, ref))
}

// emptyBox sends the box's idle agents away: an agent stays in the box for a while after its run.
func (s *Service) emptyBox(ctx context.Context, projectID int64, image string) (string, error) {
	workDir, err := s.store.GetProjectWorkDir(ctx, projectID)
	if err != nil {
		return "", fmt.Errorf("load work directory of project %d: %w", projectID, err)
	}

	recovering, err := s.projectRecovering(ctx, projectID)
	if err != nil {
		return "", err
	}

	if recovering {
		return "", errBoxAtWork
	}

	free, err := s.endIdleAgents(ctx, s.agents.inBox(projectID, image))
	if err != nil {
		return "", fmt.Errorf("end the idle agents of project %d: %w", projectID, err)
	}

	if !free {
		return "", errBoxAtWork
	}

	return workDir, nil
}

// projectRecovering also finds a tree whose lost agent has left no entry behind.
func (s *Service) projectRecovering(ctx context.Context, projectID int64) (bool, error) {
	var (
		recovering bool
		failure    error
	)

	s.unrecovered.Range(func(key, _ any) bool {
		rootID, _ := key.(int64)

		root, err := s.store.GetSession(ctx, rootID)
		if err != nil {
			failure = fmt.Errorf("load the recovering tree %d: %w", rootID, err)

			return false
		}

		recovering = root.ProjectID == projectID

		return !recovering
	})

	return recovering, failure
}

func boxChange(err error) error {
	if errors.Is(err, environment.ErrBoxInUse) {
		return errBoxAtWork
	}

	return err
}
