package environment

import (
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_CreateArguments(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("Europe/Berlin", 3600)
	t.Cleanup(func() { time.Local = previous })
	b := &box{home: "/tmp/home/.coagent", folder: "/tmp/project", name: "coagent-test-7"}
	mounts := []boxMount{
		{source: "/tmp/project", target: "/tmp/project"},
		{source: "/tmp/home/.coagent/processes/project-7", target: "/tmp/home/.coagent/processes/project-7"},
		{source: "/tmp/home/.coagent/runtime", target: "/run/coagent", readOnly: true},
	}
	expected := []string{
		"--init", "--label=coagent.home=/tmp/home/.coagent", "--user=0:0", "--network=none",
		"--memory=4g", "--memory-swap=4g", "--pids-limit=2048", "--cap-drop=ALL",
		"--env=HOME=/tmp/home", "--env=LANG=C.UTF-8", "--env=GIT_CONFIG_COUNT=1",
		"--env=GIT_CONFIG_KEY_0=gc.worktreePruneExpire", "--env=GIT_CONFIG_VALUE_0=never",
		"--entrypoint=sleep", "--mount=type=volume,src=coagent-test-7,dst=/tmp/home",
		"--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--cap-add=FSETID",
		"--cap-add=KILL", "--cap-add=SETGID", "--cap-add=SETUID",
	}
	groups, err := os.Getgroups()
	require.NoError(t, err)
	slices.Sort(groups)
	for _, group := range groups {
		expected = append(expected, "--group-add="+strconv.Itoa(group))
	}
	expected = append(expected,
		"--env=TZ=Europe/Berlin",
		"--env=HTTP_PROXY=", "--env=http_proxy=", "--env=HTTPS_PROXY=", "--env=https_proxy=",
		"--env=FTP_PROXY=", "--env=ftp_proxy=", "--env=NO_PROXY=", "--env=no_proxy=",
		"--env=ALL_PROXY=", "--env=all_proxy=", "--mount=type=bind,src=/tmp/project,dst=/tmp/project",
		"--mount=type=bind,src=/tmp/home/.coagent/processes/project-7,dst=/tmp/home/.coagent/processes/project-7",
		"--mount=type=bind,src=/tmp/home/.coagent/runtime,dst=/run/coagent,readonly",
	)
	actual, err := b.createArgs(mounts)
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
}

func TestParentsInside_StopsAtTheHomeRoot(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"/tmp"}, parentsInside("/", "/tmp/project"))
	assert.Empty(t, parentsInside("/tmp/home", "/tmp/home/project"))
}
