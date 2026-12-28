package environment

import (
	"net"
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

func TestBox_AgentCommandNamesTheRelay(t *testing.T) {
	b := &box{name: "coagent-test-7"}
	const relay = "127.0.0.1:23456"
	expected := []string{
		"exec", "--interactive",
		"--user=" + strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()),
		"--env=COAGENT_TREE=tree-mark",
		"--env=SSL_CERT_FILE=/usr/local/share/coagent-ca-bundle.crt",
		"--env=CURL_CA_BUNDLE=/usr/local/share/coagent-ca-bundle.crt",
		"--env=GIT_SSL_CAINFO=/usr/local/share/coagent-ca-bundle.crt",
		"--env=REQUESTS_CA_BUNDLE=/usr/local/share/coagent-ca-bundle.crt",
		"--env=NODE_EXTRA_CA_CERTS=/run/coagent/egress-ca.pem",
		"--env=GIT_CONFIG_SYSTEM=/run/coagent/gitconfig",
		"--env=HTTP_PROXY=http://" + relay,
		"--env=http_proxy=http://" + relay,
		"--env=HTTPS_PROXY=http://" + relay,
		"--env=https_proxy=http://" + relay,
		"--env=NO_PROXY=localhost,127.0.0.1,::1",
		"--env=no_proxy=localhost,127.0.0.1,::1",
		"--env=NODE_USE_ENV_PROXY=1",
		b.name, "/run/coagent/coagent", AgentMode,
		"/run/coagent/agent.sock", "/run/coagent/egress.sock", relay,
	}
	assert.Equal(t, expected, b.agentCommand("tree-mark", relay, nil))
	for range 100 {
		address := relayAddress()
		host, port, err := net.SplitHostPort(address)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", host)
		number, err := strconv.Atoi(port)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, number, 20000)
		assert.Less(t, number, 30000)
	}
}
