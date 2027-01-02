package boxssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// A Match exec line in the operator's settings runs a program.
const resolveTimeout = 10 * time.Second

// account is what the machine's ssh settings say about a name.
type account struct {
	user string
	port string
}

func resolveAccount(ctx context.Context, name string) (account, error) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer

	cmd := hostSSH(ctx, "-G", "--", name)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		reason := strings.TrimSpace(stderr.String())

		return account{}, fmt.Errorf("read the ssh settings of %s: %w: %s", name, err, reason)
	}

	var found account

	for line := range strings.Lines(stdout.String()) {
		switch key, value, _ := strings.Cut(strings.TrimSpace(line), " "); key {
		case "user":
			found.user = value
		case "port":
			found.port = value
		}
	}

	if found.user == "" || found.port == "" {
		return account{}, fmt.Errorf("the ssh settings of %s name no user or port", name)
	}

	return found, nil
}

// admit refuses another user instead of silently logging in as the configured one.
func (a account) admit(client ssh.ConnMetadata) (*ssh.Permissions, error) {
	if client.User() == a.user {
		return &ssh.Permissions{}, nil
	}

	message := fmt.Sprintf(
		"coagent: this name logs in as %s, as the ssh settings of coagent's machine say, not as %s\n",
		a.user,
		client.User(),
	)

	return nil, &ssh.BannerError{Err: errors.New("the box asked for another user"), Message: message}
}
