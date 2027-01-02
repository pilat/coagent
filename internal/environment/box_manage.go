package environment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// replaceTimeout covers removing a container and starting one from an image that is there already.
const replaceTimeout = 2 * dockerTimeout

// CreateBox refuses to make a box that exists; ReplaceBox is for that one.
func (s *svc) CreateBox(ctx context.Context, ref BoxRef) error {
	b, err := s.projectBox(ref)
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
func (s *svc) ReplaceBox(ctx context.Context, ref BoxRef) error {
	b, err := s.projectBox(ref)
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

		if err := b.removeContainer(replacement); err != nil {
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

// StopBox finds a container that runs with nothing inside, as after a start by hand; the last one out stops it
// otherwise.
func (s *svc) StopBox(ctx context.Context, ref BoxRef) error {
	b, err := s.projectBox(ref)
	if err != nil {
		return err
	}

	return b.alone(ctx, func() error {
		id, _, err := b.container(ctx)
		if err != nil || id == "" {
			return err
		}

		return b.docker.stop(ctx, id)
	})
}

// RemoveBox removes this home's container and, when requested, the volume labelled for this project.
func (s *svc) RemoveBox(ctx context.Context, ref BoxRef, withHome bool) error {
	b, err := s.projectBox(ref)
	if err != nil {
		return err
	}

	return b.alone(ctx, func() error {
		// A removal that has begun is finished even if the caller leaves.
		removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTimeout)
		defer cancel()

		if withHome {
			if err := b.checkObjects(removal); err != nil {
				return err
			}

			if err := b.checkOnlyBox(removal); err != nil {
				return err
			}
		}

		if err := b.removeContainer(removal); err != nil {
			return err
		}

		if withHome {
			if err := b.removeVolume(removal); err != nil {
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

		return errors.Join(err, b.removeContainer(cleanup))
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

func (b *box) removeContainer(ctx context.Context) error {
	id, _, err := b.container(ctx)
	if err != nil || id == "" {
		return err
	}

	_, err = b.docker.call(ctx, "rm", "--force", id)

	return err
}

func (d docker) removeContainers(ctx context.Context, homeFilter, volumeFilter string) error {
	ids, err := d.call(ctx, "ps", allFlag, quietFlag, "--filter", homeFilter, "--filter", volumeFilter)
	if err != nil || ids == "" {
		return err
	}

	_, err = d.call(ctx, slices.Concat([]string{"rm", "--force"}, strings.Fields(ids))...)

	return err
}

func (b *box) removeVolume(ctx context.Context) error {
	volumes, err := b.docker.folderLabels(ctx, boxHomeFilter(b.home), b.nameFilter(volumeCommand))
	if err != nil {
		return err
	}

	folder, exists := volumes[b.volume]
	if !exists {
		return nil
	}

	if folder != b.folder {
		return b.volumeRefusal("is not labelled for this project")
	}

	_, err = b.docker.call(ctx, "volume", "rm", b.volume)

	return err
}
