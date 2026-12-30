package environment

import (
	"context"
	"fmt"
)

const (
	volumeCommand = "volume"
	quietFlag     = "--quiet"
)

// checkObjects refuses collisions before starting can change an existing object.
func (b *box) checkObjects(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, b.docker.inspectionTimeout())
	defer cancel()

	filter := "name=^" + b.name + "$"
	ours := boxHomeFilter(b.home)

	for _, command := range [][]string{{"ps", "--all"}, {volumeCommand, "ls"}} {
		args := command
		args = append(args, quietFlag, "--filter", filter)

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
		command = append(command, "--filter", "name=^"+b.name+"$")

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

func (b *box) volumeRefusal(reason string) error {
	return fmt.Errorf("the volume %q %s; expected labels %s=%q and %s=%q",
		b.name, reason, boxHomeLabel, b.home, boxFolderLabel, b.folder)
}
