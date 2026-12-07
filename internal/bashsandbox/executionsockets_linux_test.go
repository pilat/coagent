//go:build linux

package bashsandbox

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

// The user's systemd manager runs any command outside the sandbox for whoever reaches its bus.
func TestSandboxCannotRunCommandsThroughTheUserServiceManager(t *testing.T) {
	runtimeDir := "/run/user/" + strconv.Itoa(os.Getuid())
	bus := filepath.Join(runtimeDir, "bus")
	if info, err := os.Stat(bus); err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Skip("this host has no user D-Bus socket")
	}
	if _, err := exec.LookPath("systemd-run"); err != nil {
		t.Skip("systemd-run is not installed")
	}

	home := testSandboxHome(t)
	project := testDir(t, filepath.Join(home, "project"))
	marker := filepath.Join(testDir(t, filepath.Join(home, "outside")), "escaped")
	runner := testRunnerFromPolicy(t, compileFixturePolicy(t, project, nil), project, "user-manager")

	output, err := runSandboxCommand(t, runner,
		"XDG_RUNTIME_DIR="+runtimeDir+" DBUS_SESSION_BUS_ADDRESS=unix:path="+bus+
			" timeout 10 systemd-run --user --wait --quiet /usr/bin/touch "+shellQuote(marker), project)
	require.Error(t, err, "the user manager ran a command for the sandbox: %s", output)
	assert.NoFileExists(t, marker)

	output, err = runSandboxCommand(t, runner, "test ! -e "+shellQuote(bus)+" && touch written", project)
	require.NoError(t, err, output)
	assert.FileExists(t, filepath.Join(project, "written"))
}

// An outer rootless Bubblewrap supplies fake execution sockets at their real paths under
// /run and /tmp, whatever this host runs; the read-only /var paths are covered by policy tests.
func TestSandboxHidesHostExecutionSockets(t *testing.T) {
	const childEnv = "COAGENT_HOST_SOCKETS_CHILD"

	if os.Getenv(childEnv) == "1" {
		runHostSocketChild(t)

		return
	}

	requireBubblewrap(t)

	workDir := t.TempDir()
	childHome := testDir(t, filepath.Join(workDir, "home"))
	// Socket paths must stay within the kernel's 108-byte limit.
	const childTemp = "/tmp/c"

	testBinary, err := os.Executable()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bubblewrapExecutable,
		"--die-with-parent",
		"--ro-bind", "/", "/",
		"--tmpfs", "/run",
		"--tmpfs", "/tmp",
		"--dir", childTemp,
		"--bind", workDir, workDir,
		"--ro-bind", testBinary, testBinary,
		"--dev", devPath,
		"--proc", "/proc",
		"--unshare-user",
		"--cap-drop", "ALL",
		"--chdir", workDir,
		"--clearenv",
		"--setenv", "PATH", "/usr/bin:/bin",
		"--setenv", "HOME", childHome,
		"--setenv", "TMPDIR", childTemp,
		"--setenv", "XDG_CACHE_HOME", filepath.Join(childHome, ".cache"),
		"--setenv", childEnv, "1",
		"--",
		testBinary,
		"-test.run=^TestSandboxHidesHostExecutionSockets$",
		"-test.v",
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Contains(t, string(output), "--- PASS: TestSandboxHidesHostExecutionSockets")
}

func runHostSocketChild(t *testing.T) {
	home := testSandboxHome(t)
	project := testDir(t, filepath.Join(home, "project"))
	uid := strconv.Itoa(os.Getuid())
	bus := "/run/user/" + uid + "/bus"
	hidden := []string{
		bus,
		"/run/user/" + uid + "/podman/podman.sock",
		"/run/podman/podman.sock",
		"/run/libvirt/libvirt-sock",
		"/run/screen/S-coagent/1.pts",
		"/run/screens/S-coagent/1.pts",
		"/tmp/.X11-unix/X0",
		"/tmp/tmux-" + uid + "/default",
	}
	if writableDir(t, "/var/run") {
		hidden = append(hidden, "/var/run/docker.sock")
	}

	for _, socket := range hidden {
		listenUnix(t, socket)
	}

	projectSocket := listenUnix(t, filepath.Join(project, "dev.sock"))
	netrc := filepath.Join(project, "netrc")
	require.NoError(t, os.WriteFile(netrc, []byte("secret"), 0o600))

	// Docker's socket and this file are each masked with an empty file in the same launch.
	policy := compileFixturePolicy(t, project, func(req *sandboxpolicy.Request) {
		req.ProjectRules = []sandboxpolicy.Rule{{Deny: netrc}}
	})
	runner := testRunnerFromPolicy(t, policy, project, "host-sockets")
	for _, socket := range hidden {
		dialFromSandbox(t, runner, project, socket, false)
	}

	dialFromSandbox(t, runner, project, projectSocket, true)

	output, err := runSandboxCommand(t, runner, "cat netrc && touch written && printf ready", project)
	require.NoError(t, err, output)
	assert.Equal(t, "ready", output)

	// A rule naming a socket reopens it; a broader writable grant re-imports nothing masked.
	reopened := compileFixturePolicy(t, project, func(req *sandboxpolicy.Request) {
		req.GlobalRules = []sandboxpolicy.Rule{{Allow: "/tmp", Mode: sandboxpolicy.ModeReadWrite}, {Allow: bus}}
	})
	runner = testRunnerFromPolicy(t, reopened, project, "host-sockets-reopened")
	dialFromSandbox(t, runner, project, bus, true)
	dialFromSandbox(t, runner, project, "/tmp/.X11-unix/X0", false)
	dialFromSandbox(t, runner, project, "/tmp/tmux-"+uid+"/default", false)

	output, err = runSandboxCommand(t, runner, "touch /tmp/granted", project)
	require.NoError(t, err, output)
	assert.FileExists(t, "/tmp/granted")
}

// dialFromSandbox connects to socket from a process the runner confines and
// expects the connection to succeed only when reachable is set.
func dialFromSandbox(t *testing.T, runner Runner, project, socket string, reachable bool) {
	t.Helper()

	// Coverage teardown needs temporary storage inside the writable project.
	env := []string{"COAGENT_TEST_SOCKET=" + socket, "TMPDIR=" + project}
	if !reachable {
		env = append(env, "COAGENT_TEST_SOCKET_HIDDEN=1")
	}

	cmd, err := runner.Command(t.Context(), procexec.Request{
		Path: os.Args[0], Args: []string{"-test.run=^TestSandboxSocketClient$"}, WorkDir: project, Env: env,
	})
	require.NoError(t, err)
	defer procexec.CloseExtraFiles(cmd)

	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s (reachable=%t): %s", socket, reachable, output)
}

func listenUnix(t *testing.T, path string) string {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	return path
}

// writableDir reports whether dir is writable here; /var/run reaches the outer
// tmpfs only on hosts that link it to /run.
func writableDir(t *testing.T, dir string) bool {
	t.Helper()

	probe := filepath.Join(dir, ".coagent-probe")
	if err := os.WriteFile(probe, nil, 0o600); err != nil {
		return false
	}

	require.NoError(t, os.Remove(probe))

	return true
}
