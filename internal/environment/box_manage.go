package environment

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

// replaceTimeout covers removing a container and starting one from an image that is there already.
const replaceTimeout = 2 * dockerTimeout

// CreateBox refuses a project that has a box; ReplaceBox is for that one.
func (s *svc) CreateBox(ctx context.Context, projectID int64, workDir string) error {
	b, err := s.projectBox(sessionwire.Tree{ProjectID: projectID, WorkDir: workDir})
	if err != nil {
		return err
	}

	return b.alone(ctx, func() error {
		if err := admitFolder(b.folder, b.home); err != nil {
			return err
		}

		if err := b.checkObjects(ctx); err != nil {
			return err
		}

		exists, err := b.docker.hasContainer(ctx, b.name, boxHomeFilter(b.home))
		if err != nil {
			return err
		}

		if exists {
			return errors.New("the project has a box already")
		}

		return b.make(ctx)
	})
}

// ReplaceBox loads the image first, so an image that cannot be had leaves the old box as it was.
func (s *svc) ReplaceBox(ctx context.Context, projectID int64, workDir string) error {
	b, err := s.projectBox(sessionwire.Tree{ProjectID: projectID, WorkDir: workDir})
	if err != nil {
		return err
	}

	return b.alone(ctx, func() error {
		if err := admitFolder(b.folder, b.home); err != nil {
			return err
		}

		if err := b.checkObjects(ctx); err != nil {
			return err
		}

		if err := b.docker.loadImage(ctx, b.image); err != nil {
			return err
		}

		if err := ctx.Err(); err != nil {
			return fmt.Errorf("replace the project's box: %w", err)
		}

		// From here the caller can leave: a project must not be left without its box.
		replacement, cancel := context.WithTimeout(context.WithoutCancel(ctx), replaceTimeout)
		defer cancel()

		if err := b.docker.removeContainer(replacement, b.name, boxHomeFilter(b.home)); err != nil {
			return err
		}

		if err := b.make(replacement); err != nil {
			return fmt.Errorf(
				"the old box is removed, but the new one could not be made: %w; the home files are kept; create box tries again",
				err,
			)
		}

		return nil
	})
}

// RemoveBox removes this home's container and, when requested, the volume labelled for this project.
func (s *svc) RemoveBox(ctx context.Context, projectID int64, workDir string, withHome bool) error {
	b, err := s.projectBox(sessionwire.Tree{ProjectID: projectID, WorkDir: workDir})
	if err != nil {
		return err
	}

	ours := boxHomeFilter(b.home)

	return b.alone(ctx, func() error {
		// A removal that has begun is finished even if the caller leaves.
		removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTimeout)
		defer cancel()

		if withHome {
			if err := b.checkObjects(removal); err != nil {
				return err
			}
		}

		if err := b.docker.removeContainer(removal, b.name, ours); err != nil {
			return err
		}

		if withHome {
			if err := b.docker.removeVolume(removal, b.name, ours); err != nil {
				return err
			}
		}

		return b.remaining(removal, withHome)
	})
}

// make starts the new box once, so an image that cannot serve as a box is refused now and not by a run.
func (b *box) make(ctx context.Context) error {
	if err := b.start(ctx); err != nil {
		// A container that never served would be listed as an ordinary stopped box.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTimeout)
		defer cancel()

		return errors.Join(err, b.docker.removeContainer(cleanup, b.name, boxHomeFilter(b.home)))
	}

	return b.docker.stop(ctx, b.containerID)
}

// alone runs act while no agent is inside and none can enter.
func (b *box) alone(ctx context.Context, act func() error) error {
	select {
	case b.turn <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait for the project's box: %w", ctx.Err())
	}

	defer func() { <-b.turn }()

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("enter the project's box: %w", err)
	}

	if b.inside > 0 {
		return ErrBoxInUse
	}

	return act()
}

func (d docker) hasContainer(ctx context.Context, name, ours string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, d.inspectionTimeout())
	defer cancel()

	id, err := d.call(ctx, "ps", "--all", "--quiet", "--filter", ours, "--filter", "name=^"+name+"$")

	return id != "", err
}

func (d docker) loadImage(ctx context.Context, image string) error {
	inspection, cancel := context.WithTimeout(ctx, d.inspectionTimeout())
	defer cancel()

	if _, err := d.call(inspection, "image", "inspect", "--format", "{{.Id}}", image); err == nil {
		return nil
	}

	if err := inspection.Err(); err != nil {
		return fmt.Errorf("inspect the box image: %w", err)
	}

	_, err := d.call(ctx, "pull", "--quiet", image)

	return err
}

func (d docker) removeContainer(ctx context.Context, name, ours string) error {
	id, err := d.call(ctx, "ps", "--all", "--quiet", "--filter", ours, "--filter", "name=^"+name+"$")
	if err != nil || id == "" {
		return err
	}

	_, err = d.call(ctx, "rm", "--force", id)

	return err
}

func (d docker) removeVolume(ctx context.Context, name, ours string) error {
	volumes, err := d.folderLabels(ctx, ours, "name=^"+name+"$")
	if err != nil {
		return err
	}

	if _, exists := volumes[name]; !exists {
		return nil
	}

	_, err = d.call(ctx, "volume", "rm", name)

	return err
}
