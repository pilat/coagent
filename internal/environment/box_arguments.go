package environment

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/coagenthome"
)

func (b *box) createArgs(mounts []boxMount) ([]string, error) {
	groups, err := boxGroupArgs()
	if err != nil {
		return nil, err
	}

	args := []string{
		"--init",
		"--label=" + boxHomeLabel + "=" + b.home,
		"--user=0:0",
		"--network=none",
		"--memory=" + boxMemory,
		"--memory-swap=" + boxMemory,
		"--pids-limit=" + boxProcesses,
		"--cap-drop=ALL",
		"--env=HOME=" + filepath.Dir(b.home),
		"--env=LANG=C.UTF-8",
		// The repository's worktrees elsewhere on the host look deleted to git in the box.
		"--env=GIT_CONFIG_COUNT=1",
		"--env=GIT_CONFIG_KEY_0=gc.worktreePruneExpire",
		"--env=GIT_CONFIG_VALUE_0=never",
		"--entrypoint=sleep",
		dockerMount("type=volume", "src="+b.name, "dst="+filepath.Dir(b.home)),
	}

	for _, capability := range boxCapabilities {
		args = append(args, "--cap-add="+capability)
	}

	args = append(args, groups...)

	// A server with a TZ of its own has a named zone; any other reads the copied /etc/localtime.
	if zone := time.Local.String(); zone != "Local" {
		args = append(args, "--env=TZ="+zone)
	}

	for _, name := range proxyVariables {
		args = append(args, "--env="+name+"=", "--env="+strings.ToLower(name)+"=")
	}

	return append(args, boxMountArgs(mounts)...), nil
}

func (b *box) agentCommand(mark string) []string {
	return []string{
		"exec", "--interactive",
		"--user=" + strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()),
		"--env=" + treeMark + "=" + mark,
		b.name,
		filepath.Join(boxRuntimeDir, runtimeImage), AgentMode,
		filepath.Join(boxRuntimeDir, coagenthome.AgentSocketFileName),
	}
}

func boxGroupArgs() ([]string, error) {
	groups, err := os.Getgroups()
	if err != nil {
		return nil, fmt.Errorf("read operator groups: %w", err)
	}

	slices.Sort(groups)

	args := make([]string, len(groups))
	for i, group := range groups {
		args[i] = "--group-add=" + strconv.Itoa(group)
	}

	return args, nil
}

func boxMountArgs(mounts []boxMount) []string {
	args := make([]string, 0, len(mounts))
	for _, mount := range mounts {
		fields := []string{"type=bind", "src=" + mount.source, "dst=" + mount.target}
		if mount.readOnly {
			fields = append(fields, "readonly")
		}

		args = append(args, dockerMount(fields...))
	}

	return args
}
