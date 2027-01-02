package boxssh

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func TestServe_CarriesACommandWithItsInputOutputAndStatus(t *testing.T) {
	f := newFixture(t, "nas")
	session, stdout, stderr := f.session(t)
	session.Stdin = strings.NewReader("typed")
	err := session.Run("cat; echo problem >&2; exit 7")
	exit, ok := errors.AsType[*ssh.ExitError](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, 7, exit.ExitStatus())
	assert.Equal(t, "typed", stdout.String())
	assert.Equal(t, "problem\n", stderr.String())
}

func TestServe_EndsThoughTheInputStaysOpen(t *testing.T) {
	f := newFixture(t, "nas")
	session, stdout, _ := f.session(t)
	_, err := session.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, session.Run("echo done"))
	assert.Equal(t, "done\n", stdout.String())
}

func TestServe_KeepsTheAccountResolvedAtStartup(t *testing.T) {
	f := newFixture(t, "nas")
	require.NoError(t, os.WriteFile(filepath.Join(f.home, "settings"), []byte("user changed\nport 2200\n"), 0o600))
	resolved, err := resolveAccount(t.Context(), "nas")
	require.NoError(t, err)
	assert.Equal(t, account{user: "changed", port: "2200"}, resolved)

	session, _, stderr := f.session(t)
	require.NoError(t, session.Run("true"), stderr.String())
	want := append(slices.Clone(sessionOptions), "-l", "deploy", "-p", "2222", "-T", "--", "nas", "true")
	assert.Equal(t, want, f.arguments(t))
}

func TestServe_PassesOnlyWhatCannotBeAnOption(t *testing.T) {
	fixed := append(slices.Clone(sessionOptions), "-l", "deploy", "-p", "2222")
	for _, test := range []struct {
		name  string
		start func(session *ssh.Session) error
		want  []string
	}{
		{
			name: "command",
			start: func(s *ssh.Session) error {
				return s.Run("true -oProxyCommand=x")
			},
			want: append(slices.Clone(fixed), "-T", "--", "nas", "true -oProxyCommand=x"),
		},
		{
			name: "shell",
			start: func(s *ssh.Session) error {
				return errors.Join(s.Shell(), s.Wait())
			},
			want: append(slices.Clone(fixed), "-T", "--", "nas"),
		},
		{
			name: "terminal",
			start: func(s *ssh.Session) error {
				return errors.Join(s.RequestPty("xterm", 24, 80, nil), s.Run("test $TERM = xterm"))
			},
			want: append(slices.Clone(fixed), "-tt", "--", "nas", "test $TERM = xterm"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t, "nas")
			session, _, stderr := f.session(t)
			require.NoError(t, test.start(session), stderr.String())
			assert.Equal(t, test.want, f.arguments(t))
		})
	}
}

func TestServe_RefusesACommandThatBeginsWithADash(t *testing.T) {
	for _, command := range []string{"-oProxyCommand=touch pwned", "-G", "--", "-"} {
		t.Run(command, func(t *testing.T) {
			f := newFixture(t, "nas")
			session, _, _ := f.session(t)
			require.Error(t, session.Run(command))
			assert.Empty(t, f.arguments(t), "ssh was started")
		})
	}
}

func TestServe_CarriesSessionsOnly(t *testing.T) {
	f := newFixture(t, "nas")
	client, _, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	_, err = client.Dial("tcp", "127.0.0.1:22")
	require.ErrorContains(t, err, "forwards nothing")
	_, err = client.Listen("tcp", "127.0.0.1:0")
	require.Error(t, err)
	for request, payload := range map[string][]byte{
		"subsystem":                  ssh.Marshal(struct{ Name string }{Name: "netconf"}),
		"auth-agent-req@openssh.com": nil,
		"env":                        ssh.Marshal(struct{ Name, Value string }{Name: "LD_PRELOAD", Value: "x"}),
	} {
		session, err := client.NewSession()
		require.NoError(t, err)
		accepted, err := session.SendRequest(request, true, payload)
		require.NoError(t, err)
		assert.False(t, accepted, request)
	}
	assert.Empty(t, f.arguments(t))
}

func TestServe_RefusesAnotherUser(t *testing.T) {
	f := newFixture(t, "nas")
	_, _, err := f.dial(t, "nas", "root")
	require.ErrorContains(t, err, "logs in as deploy")
	require.ErrorContains(t, err, "not as root")
}

func TestServe_SaysWhatALoginNeeds(t *testing.T) {
	f := newFixture(t, "nas")
	session, _, stderr := f.session(t)
	require.Error(t, session.Run("echo 'Permission denied (publickey).' >&2; exit 255"))
	assert.Contains(t, stderr.String(), "Permission denied (publickey).\n")
	assert.Contains(
		t,
		stderr.String(),
		"ssh -l deploy -p 2222 -o BatchMode=yes -o StrictHostKeyChecking=yes nas true\n",
	)
}

func TestServe_RefusesASessionOverTheLimit(t *testing.T) {
	f := newFixture(t, "nas")
	f.server.slots = nil
	client, _, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	_, err = client.NewSession()
	require.ErrorContains(t, err, "too many ssh sessions")
}

func TestServe_CountsASessionUntilItsChannelIsGone(t *testing.T) {
	f := newFixture(t, "nas")
	client, end, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	for range 3 {
		session, err := client.NewSession()
		require.NoError(t, err)
		require.NoError(t, session.Run("true"))
	}
	assert.Eventually(t, func() bool { return len(f.server.slots) == 0 }, 5*time.Second, 10*time.Millisecond)
	_, err = client.NewSession()
	require.NoError(t, err)
	assert.Len(t, f.server.slots, 1, "a session without a command does not count")
	end()
	assert.Eventually(t, func() bool { return len(f.server.slots) == 0 }, 5*time.Second, 10*time.Millisecond)
}

func TestClose_WaitsForAConnectionOnlyAsLongAsItMay(t *testing.T) {
	f := newFixture(t, "nas")
	_, end, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, f.server.Close(ctx), context.DeadlineExceeded)
	end()
	require.NoError(t, f.server.Close(t.Context()))
	_, _, err = f.dial(t, "nas", "deploy")
	require.Error(t, err, "a closing server must reject a new connection")
}

func TestServe_EndsTheProcessWithItsConnectionOrChannel(t *testing.T) {
	for _, what := range []string{"connection", "channel"} {
		t.Run(what, func(t *testing.T) {
			f := newFixture(t, "nas")
			client, end, err := f.dial(t, "nas", "deploy")
			require.NoError(t, err)
			session, err := client.NewSession()
			require.NoError(t, err)
			output, err := session.StdoutPipe()
			require.NoError(t, err)
			// The child stands for the ssh of a jump host.
			require.NoError(t, session.Start("sleep 300 & echo $!; wait"))
			line := make([]byte, 32)
			n, err := output.Read(line)
			require.NoError(t, err)
			child, err := strconv.Atoi(strings.TrimSpace(string(line[:n])))
			require.NoError(t, err)
			if what == "channel" {
				require.NoError(t, session.Close())
			} else {
				end()
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				require.NoError(t, f.server.Close(ctx))
			}
			data, err := os.ReadFile(filepath.Join(f.home, "pid"))
			require.NoError(t, err)
			leader, err := strconv.Atoi(strings.TrimSpace(string(data)))
			require.NoError(t, err)
			for _, pid := range []int{leader, child} {
				assert.Eventually(t, func() bool { return gone(pid) }, 5*time.Second, 10*time.Millisecond)
			}
		})
	}
}

func TestCheck_KnowsOnlyTheListedNamesAndTheirPort(t *testing.T) {
	f := newFixture(t, "nas", "unknown")
	require.NoError(t, f.server.Check("nas", "2222"))
	require.ErrorContains(t, f.server.Check("nas", "22"), "nas has port 2222")
	for _, name := range []string{"other", "unknown", "", "NAS"} {
		require.ErrorContains(t, f.server.Check(name, "2222"), "box.ssh", name)
	}
}

func TestNames_SaysWhyANameCannotBeUsed(t *testing.T) {
	names := newFixture(t, "unknown", "nas", "nas").server.Names()
	require.Len(t, names, 2, "a name that is listed twice is one name")
	assert.Equal(t, Name{Name: "nas", User: "deploy", Port: "2222"}, names[0])
	assert.Equal(t, Name{Name: "unknown", Problem: "no such settings"}, names[1])
}

func TestBoxFiles(t *testing.T) {
	assert.Nil(t, newFixture(t).server.BoxFiles())
	assert.Nil(t, newFixture(t, "unknown").server.BoxFiles(), "a name that is left out reaches no box")
	files := newFixture(t, "nas").server.BoxFiles()
	assert.Equal(t, `Host nas
	User deploy
	Port 2222
	HostKeyAlias coagent
	UserKnownHostsFile /run/coagent/ssh_known_hosts
	StrictHostKeyChecking yes
	ProxyCommand /run/coagent/coagent __coagent_ssh "$HTTP_PROXY" nas %p
`, string(files["ssh_config"]))
	assert.True(t, strings.HasPrefix(string(files["ssh_known_hosts"]), "coagent ssh-ed25519 "))
	assert.Len(t, files, 2)
}

// A killed orphan may wait as a zombie for its new parent.
func gone(pid int) bool {
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return true
	}
	file, err := os.Open("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	defer file.Close()
	data, err := io.ReadAll(file)

	return err != nil || strings.Contains(string(data), ") Z ")
}
