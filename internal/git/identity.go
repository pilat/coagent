package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Identity is the operator's global name and mail address; one that is not set is empty.
type Identity struct {
	Name  string
	Email string
}

// GlobalIdentity reads the operator's own settings, never a repository's.
func (c *client) GlobalIdentity(ctx context.Context) (Identity, error) {
	name, err := c.globalSetting(ctx, "user.name")
	if err != nil {
		return Identity{}, err
	}

	email, err := c.globalSetting(ctx, "user.email")
	if err != nil {
		return Identity{}, err
	}

	return Identity{Name: name, Email: email}, nil
}

func (c *client) globalSetting(ctx context.Context, key string) (string, error) {
	cmd := c.command(ctx, "/", nonInteractiveGitEnv(), "config", "--global", "--includes", "--get", key)
	output, err := cmd.Output()

	// Git answers 1 for a key that is not set.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read global git setting %s: %w", key, err)
	}

	return strings.TrimSpace(string(output)), nil
}
