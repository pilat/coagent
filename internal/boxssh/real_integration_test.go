//go:build integration && linux

package boxssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// realHost is an sshd of the test's own, and an ssh that reads only the test's own settings.
type realHost struct {
	*fixture

	dir  string
	user string
	port int
}

func TestRealSSH_CarriesCommandsAndSFTP(t *testing.T) {
	h := newRealHost(t, "")
	stdout, stderr, err := h.run(t, "cat; echo problem >&2; exit 7", "typed")
	exit, ok := errors.AsType[*ssh.ExitError](err)
	require.True(t, ok, "%v: %s", err, stderr)
	assert.Equal(t, 7, exit.ExitStatus())
	assert.Equal(t, "typed", stdout)
	assert.Equal(t, "problem\n", stderr)

	client, _, err := h.dial(t, "nas", h.user)
	require.NoError(t, err)
	session, err := client.NewSession()
	require.NoError(t, err)
	input, err := session.StdinPipe()
	require.NoError(t, err)
	output, err := session.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, session.RequestSubsystem("sftp"))
	_, err = input.Write([]byte{0, 0, 0, 5, 1, 0, 0, 0, 3}) // SSH_FXP_INIT, version 3.
	require.NoError(t, err)
	answer := make([]byte, 5)
	_, err = io.ReadFull(output, answer)
	require.NoError(t, err)
	assert.EqualValues(t, 2, answer[4], "SSH_FXP_VERSION")
}

func TestRealSSH_KeepsTheUserAndPortResolvedAtStartup(t *testing.T) {
	h := newRealHost(t, "")
	other, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	go func() {
		if conn, err := other.Accept(); err == nil {
			_ = conn.Close()
		}
	}()

	for _, change := range []struct{ name, setting string }{
		{name: "user", setting: "User another-user"},
		{name: "port", setting: fmt.Sprintf("Port %d", other.Addr().(*net.TCPAddr).Port)},
	} {
		t.Run(change.name, func(t *testing.T) {
			h.settings(t, "Host nas\n\t"+change.setting+"\n")
			stdout, stderr, err := h.run(t, "echo original", "")
			require.NoError(t, err, "%s", stderr)
			assert.Equal(t, "original\n", stdout)
		})
	}
}

func TestRealSSH_LeavesOutNamesThatForkAfterAuthentication(t *testing.T) {
	h := newRealHost(t, "")
	h.settings(t, "Host nas\n\tForkAfterAuthentication yes\n")
	output, err := hostSSH(t.Context(), "-G", "--", "nas").CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(output), "Cannot fork into background")

	server, err := New(t.Context(), []string{"nas"})
	require.NoError(t, err)
	assert.Nil(t, server.BoxFiles())
	require.ErrorContains(t, server.Check("nas", fmt.Sprint(h.port)), "not a name that boxes may use")
}

func TestRealSSH_ReadsNoOptionBehindTheName(t *testing.T) {
	h := newRealHost(t, "")
	trace := filepath.Join(h.dir, "trace")
	wanted := call{command: "-oProxyCommand=touch " + trace}
	output, err := hostSSH(t.Context(), wanted.arguments("nas", h.server.accounts["nas"])...).CombinedOutput()
	require.Error(t, err)
	assert.NoFileExists(t, trace, "the local ssh obeyed the command: %s", output)
}

func TestRealSSH_TheOperatorsInteractiveSettingsDoNotApply(t *testing.T) {
	h := newRealHost(t, "")
	known := h.dir + "/known"
	original, err := os.ReadFile(known)
	require.NoError(t, err)
	stale, err := os.ReadFile(h.dir + "/id.pub")
	require.NoError(t, err)
	original = fmt.Appendf(original, "[127.0.0.1]:%d %s", h.port, stale)
	require.NoError(t, os.WriteFile(known, original, 0o600))
	h.settings(t, `Host nas
	ForwardAgent yes
	GSSAPIDelegateCredentials yes
	UpdateHostKeys yes
	RequestTTY force
	RemoteCommand echo wrong
	PermitLocalCommand yes
	LocalCommand touch `+h.dir+`/trace
	ControlMaster auto
	ControlPath `+h.dir+`/trace
	ControlPersist 60
	LocalForward 127.0.0.1:1 127.0.0.1:1
`)
	stdout, stderr, err := h.run(t, "printf 'a\\nb'; printf %s \"$SSH_AUTH_SOCK\"", "")
	require.NoError(t, err, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "a\nb", stdout)
	assert.NoFileExists(t, h.dir+"/trace")
	updated, err := os.ReadFile(known)
	require.NoError(t, err)
	assert.Equal(t, string(original), string(updated))
}

func TestRealSSH_AnUnknownHostKeyIsRefused(t *testing.T) {
	h := newRealHost(t, "")
	require.NoError(t, os.WriteFile(h.dir+"/known", nil, 0o600))
	_, stderr, err := h.run(t, "true", "")
	require.Error(t, err)
	assert.Contains(t, stderr, "strict checking")
	assert.Contains(t, stderr, "has to work there first")
}

func TestRealSSH_APassphraseNeedsAnAgent(t *testing.T) {
	phrase := strings.Repeat("word ", 3)
	h := newRealHost(t, phrase)
	_, stderr, err := h.run(t, "true", "")
	require.Error(t, err)
	assert.Contains(t, stderr, "Permission denied")

	agent := exec.Command("ssh-agent", "-D", "-a", h.dir+"/agent")
	require.NoError(t, agent.Start())
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	require.Eventually(t, func() bool {
		_, err := os.Stat(h.dir + "/agent")

		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, os.WriteFile(h.dir+"/ask", []byte("#!/bin/sh\necho '"+phrase+"'\n"), 0o700))
	add := exec.Command("ssh-add", h.dir+"/id")
	add.Env = append(add.Environ(),
		"SSH_AUTH_SOCK="+h.dir+"/agent", "SSH_ASKPASS="+h.dir+"/ask", "SSH_ASKPASS_REQUIRE=force")
	output, err := add.CombinedOutput()
	require.NoError(t, err, "%s", output)
	h.settings(t, "Host nas\n\tIdentityAgent "+h.dir+"/agent\n")
	_, stderr, err = h.run(t, "true", "")
	require.NoError(t, err, stderr)
}

func TestRealSSH_AJumpHostEndsWithTheConnection(t *testing.T) {
	h := newRealHost(t, "")
	h.settings(t, "Host nas\n\tProxyJump jump\n"+strings.Replace(h.host(), "Host nas", "Host jump", 1))
	stdout, stderr, err := h.run(t, "echo through", "")
	require.NoError(t, err, stderr)
	assert.Equal(t, "through\n", stdout)

	client, end, err := h.dial(t, "nas", h.user)
	require.NoError(t, err)
	session, err := client.NewSession()
	require.NoError(t, err)
	_, err = session.StdinPipe()
	require.NoError(t, err)
	output, err := session.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, session.Start("echo open; cat"))
	_, err = output.Read(make([]byte, 5))
	require.NoError(t, err)
	require.Contains(t, h.clients(), " -W ")
	end()
	require.NoError(t, h.server.Close(t.Context()))
	require.Eventually(t, func() bool { return h.clients() == "" }, 5*time.Second, 20*time.Millisecond)
}

func newRealHost(t *testing.T, passphrase string) *realHost {
	t.Helper()
	sshd := "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("an ssh server is required: %v", err)
		}
		t.Skipf("no ssh server: %v", err)
	}
	dir := t.TempDir()
	me, err := user.Current()
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	h := &realHost{dir: dir, user: me.Username, port: listener.Addr().(*net.TCPAddr).Port}
	require.NoError(t, listener.Close())
	h.command(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", dir+"/host")
	h.command(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", passphrase, "-f", dir+"/id")
	hostKey, err := os.ReadFile(dir + "/host.pub")
	require.NoError(t, err)
	known := fmt.Sprintf("[127.0.0.1]:%d %s", h.port, hostKey)
	require.NoError(t, os.WriteFile(dir+"/known", []byte(known), 0o600))
	settings := fmt.Sprintf("Port %d\nListenAddress 127.0.0.1\nHostKey %[2]s/host\nPidFile none\n"+
		"AuthorizedKeysFile %[2]s/id.pub\nStrictModes no\nUsePAM no\nPermitUserRC no\n"+
		"SetEnv HOME=%[2]s\nSubsystem sftp internal-sftp\n", h.port, dir)
	require.NoError(t, os.WriteFile(dir+"/sshd_config", []byte(settings), 0o600))
	h.settings(t, "")
	server := exec.Command(sshd, "-D", "-e", "-f", dir+"/sshd_config")
	require.NoError(t, server.Start())
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", h.port))
		if err == nil {
			_ = conn.Close()
		}

		return err == nil
	}, 5*time.Second, 20*time.Millisecond)
	h.useClient(t)

	return h
}

func (h *realHost) useClient(t *testing.T) {
	t.Helper()
	h.fixture = newFixture(t)
	wrapper := "#!/bin/sh\nexec /usr/bin/ssh -F " + h.dir + "/config \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(h.home, "ssh"), []byte(wrapper), 0o700))
	server, err := New(t.Context(), []string{"nas"})
	require.NoError(t, err)
	h.server = server
}

func (h *realHost) host() string {
	return fmt.Sprintf("Host nas\n\tHostName 127.0.0.1\n\tPort %d\n\tUser %s\n\tIdentityFile %[3]s/id\n"+
		"\tIdentitiesOnly yes\n\tIdentityAgent none\n\tUserKnownHostsFile %[3]s/known\n", h.port, h.user, h.dir)
}

// settings puts first before the usual ones, because ssh keeps the first value it reads.
func (h *realHost) settings(t *testing.T, first string) {
	t.Helper()
	require.NoError(t, os.WriteFile(h.dir+"/config", []byte(first+h.host()), 0o600))
}

func (h *realHost) run(t *testing.T, command, input string) (string, string, error) {
	t.Helper()
	client, end, err := h.dial(t, "nas", h.user)
	require.NoError(t, err)
	defer end()
	session, err := client.NewSession()
	require.NoError(t, err)
	var stdout, stderr strings.Builder
	session.Stdin = strings.NewReader(input)
	session.Stdout = &stdout
	session.Stderr = &stderr
	err = session.Run(command)

	return stdout.String(), stderr.String(), err
}

func (h *realHost) clients() string {
	output, _ := exec.Command("pgrep", "-fa", "ssh -F "+h.dir+"/config").Output()

	return string(output)
}

func (*realHost) command(t *testing.T, name string, arguments ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, arguments...).CombinedOutput()
	require.NoError(t, err, "%s: %s", name, output)
}
