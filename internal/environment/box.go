package environment

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"github.com/pilat/coagent/internal/bashsandbox"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/shellenv"
)

func boxPolicy(tree sessionwire.Tree) (bashsandbox.Config, error) {
	if tree.Sandbox == nil {
		return bashsandbox.Config{}, errors.New(sessionwire.TreeSandboxRequired)
	}

	if !tree.Sandbox.Enabled {
		return bashsandbox.Config{WorkDir: "/"}, nil
	}

	output, err := coagenthome.ProcessProjectDir(tree.ProjectID)
	if err != nil {
		return bashsandbox.Config{}, fmt.Errorf("resolve agent process directory: %w", err)
	}

	if err := os.MkdirAll(output, 0o700); err != nil {
		return bashsandbox.Config{}, fmt.Errorf("create agent process directory: %w", err)
	}

	cache, err := shellenv.CacheRoot()
	if err != nil {
		return bashsandbox.Config{}, fmt.Errorf("resolve shell snapshot cache to mask: %w", err)
	}

	socket, err := coagenthome.Join(coagenthome.AgentSocketFileName)
	if err != nil {
		return bashsandbox.Config{}, fmt.Errorf("resolve agent socket to grant: %w", err)
	}

	policy, err := compileBoxPolicy(tree, output, cache, socket)
	if err != nil {
		return bashsandbox.Config{}, err
	}

	emptyFile, err := prepareEmptyFile()
	if err != nil {
		return bashsandbox.Config{}, err
	}

	return bashsandbox.Config{
		Enabled:   true,
		Policy:    policy,
		WorkDir:   tree.WorkDir,
		EmptyFile: emptyFile,
	}, nil
}

func compileBoxPolicy(
	tree sessionwire.Tree,
	output string,
	cache string,
	socket string,
) (sandboxpolicy.Policy, error) {
	request := tree.PolicyRequest(output)
	request.Masked = append(append([]string(nil), request.Masked...), cache)
	request.BoxGrants = []sandboxpolicy.Rule{
		{Allow: output, Mode: sandboxpolicy.ModeReadWrite},
		{Allow: socket},
	}

	policy, err := sandboxpolicy.Compile(request)
	if err != nil {
		return sandboxpolicy.Policy{}, fmt.Errorf("compile agent box policy: %w", err)
	}

	return policy, nil
}

func prepareEmptyFile() (string, error) {
	dir, err := coagenthome.Join(coagenthome.CacheDirName)
	if err != nil {
		return "", fmt.Errorf("resolve agent mask directory: %w", err)
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create agent mask directory: %w", err)
	}

	path, err := coagenthome.Join(coagenthome.CacheDirName, "empty")
	if err != nil {
		return "", fmt.Errorf("resolve linked agent mask: %w", err)
	}

	fd, err := unix.Open(path, unix.O_CREAT|unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o400)
	if err != nil {
		return "", fmt.Errorf("open linked agent mask: %w", err)
	}

	file := os.NewFile(uintptr(fd), path)
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("inspect linked agent mask: %w", err)
	}

	if !info.Mode().IsRegular() || info.Size() != 0 || info.Mode().Perm() != 0o400 {
		return "", fmt.Errorf("agent mask %q must be an empty regular file with mode 0400", path)
	}

	return path, nil
}
