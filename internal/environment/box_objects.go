package environment

import (
	"context"
	"fmt"
	"strings"
)

const (
	volumeCommand = "volume"
	quietFlag     = "--quiet"
	allFlag       = "--all"
)

func (b *box) container(ctx context.Context) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, b.docker.inspectionTimeout())
	defer cancel()

	state, err := b.docker.call(ctx, "ps", allFlag, "--no-trunc",
		"--filter", boxHomeFilter(b.home), "--filter", b.nameFilter("ps"), "--format", containerState)
	if err != nil {
		return "", "", err
	}

	id, details, _ := strings.Cut(state, " ")
	_, details, _ = strings.Cut(details, " ")
	shape, image, _ := strings.Cut(details, " ")

	if id != "" && image != b.named {
		return "", "", fmt.Errorf(
			"the container %q is for image %q, not %q; remove that box first",
			b.name,
			image,
			b.named,
		)
	}

	return id, shape, nil
}

// checkObjects refuses collisions before starting can change an existing object.
func (b *box) checkObjects(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, b.docker.inspectionTimeout())
	defer cancel()

	ours := boxHomeFilter(b.home)

	for _, command := range [][]string{{"ps", allFlag}, {volumeCommand, "ls"}} {
		args := command
		args = append(args, quietFlag, "--filter", b.nameFilter(command[0]))

		found, err := b.docker.call(ctx, args...)
		if err != nil {
			return err
		}

		if found == "" {
			continue
		}

		args = append(args, "--filter", ours)
		if command[0] == volumeCommand {
			args = append(args, "--filter", "label="+boxFolderLabel+"="+b.folder)
		}

		owned, err := b.docker.call(ctx, args...)
		if err != nil {
			return err
		}

		if found != owned {
			if command[0] == volumeCommand {
				return b.volumeRefusal("is not labelled for this project")
			}

			return fmt.Errorf(
				"the container %q is not labelled for this home's box; expected %s=%q",
				b.name,
				boxHomeLabel,
				b.home,
			)
		}
	}

	return nil
}

func (b *box) remaining(ctx context.Context, withHome bool) error {
	commands := [][]string{{"ps", "--all", quietFlag}}
	if withHome {
		commands = append(commands, []string{volumeCommand, "ls", quietFlag})
	}

	for _, command := range commands {
		command = append(command, "--filter", b.nameFilter(command[0]))

		left, err := b.docker.call(ctx, command...)
		if err != nil {
			return err
		}

		if left == "" {
			continue
		}

		if command[0] == volumeCommand {
			return b.volumeRefusal("remains after removal")
		}

		return fmt.Errorf("the container %q remains after removal; check it before retrying", b.name)
	}

	return nil
}

// checkOnlyBox keeps the home files of a project that has another box.
func (b *box) checkOnlyBox(ctx context.Context) error {
	users, err := b.docker.call(ctx, "ps", "--all", "--filter", volumeFilter(b.volume), "--format", "{{.Names}}")
	if err != nil {
		return err
	}

	for name := range strings.FieldsSeq(users) {
		if name != b.name {
			return fmt.Errorf("the container %s uses the same home files; remove it first", name)
		}
	}

	return nil
}

func (b *box) nameFilter(command string) string {
	if command == volumeCommand {
		return "name=^" + b.volume + "$"
	}

	return "name=^" + b.name + "$"
}

func (b *box) volumeRefusal(reason string) error {
	return fmt.Errorf("the volume %q %s; expected labels %s=%q and %s=%q",
		b.volume, reason, boxHomeLabel, b.home, boxFolderLabel, b.folder)
}
