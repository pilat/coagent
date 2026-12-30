package environment

import (
	"context"
	"errors"
)

// checkObjects refuses collisions before starting can change an existing object.
func (b *box) checkObjects(ctx context.Context) error {
	filter := "name=^" + b.name + "$"
	ours := boxHomeFilter(b.home)

	for _, command := range [][]string{{"ps", "--all"}, {"volume", "ls"}} {
		args := command
		args = append(args, "--quiet", "--filter", filter)

		found, err := b.docker.call(ctx, args...)
		if err != nil {
			return err
		}

		if found == "" {
			continue
		}

		args = append(args, "--filter", ours)
		if command[0] == "volume" {
			args = append(args, "--filter", "label="+boxFolderLabel+"="+b.folder)
		}

		owned, err := b.docker.call(ctx, args...)
		if err != nil {
			return err
		}

		if found != owned {
			return errors.New(
				"an object with the box's name is not labelled for this project's box; leave it untouched and choose another project",
			)
		}
	}

	return nil
}
