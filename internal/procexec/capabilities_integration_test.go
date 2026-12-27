//go:build integration && linux

package procexec

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestUnprivileged_EmptiesTheAmbientCapabilitiesOfAChild(t *testing.T) {
	if os.Getenv("COAGENT_AMBIENT_FIXTURE") != "1" {
		require.NotZero(t, os.Getuid(), "outer test must run as the ordinary CI user")
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		// argv[0] is caller-controlled; proc names the running parent's executable.
		executable := "/proc/" + strconv.Itoa(os.Getpid()) + "/exe"
		command := exec.CommandContext(ctx, "sudo", "-n", "--", capabilityLauncher,
			"--reuid="+strconv.Itoa(os.Getuid()), "--regid="+strconv.Itoa(os.Getgid()), "--clear-groups",
			"--inh-caps=+net_admin,+sys_admin", "--ambient-caps=+net_admin,+sys_admin",
			"env", "COAGENT_AMBIENT_FIXTURE=1", executable,
			"-test.run=^TestUnprivileged_EmptiesTheAmbientCapabilitiesOfAChild$", "-test.timeout=20s", "-test.v")
		output, err := command.CombinedOutput()
		require.NoError(t, err, "%s", output)

		return
	}

	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var before, after [2]unix.CapUserData
	require.NoError(t, unix.Capget(&header, &before[0]))
	require.NotZero(t, before[0].Effective)
	command := Unprivileged(exec.CommandContext(t.Context(), "bash", "-c",
		"while read -r key value; do case $key in CapEff:|CapPrm:|CapInh:|CapAmb:) "+
			"test \"$value\" = 0000000000000000 || exit 9;; esac; done < /proc/self/status"))
	output, err := command.CombinedOutput()
	require.NoError(t, err, "%s", output)
	require.NoError(t, unix.Capget(&header, &after[0]))
	require.Equal(t, before, after, "the parent keeps its own capabilities")
}
