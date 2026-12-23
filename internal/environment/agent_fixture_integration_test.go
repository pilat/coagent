//go:build integration && linux

package environment

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/shellenv"
)

type agentFixture struct {
	service     Service
	request     agentProbeRequest
	requestPath string
	base        string
	home        string
	cache       string
}

func newAgentFixture(t *testing.T, boxed bool) *agentFixture {
	t.Helper()
	require.NoError(t, procexec.CloseDescriptorsOnExec())

	base, err := os.MkdirTemp("/tmp", "coagent-agent-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(base)) })
	home := fixtureDir(t, filepath.Join(base, "home"))
	project := fixtureDir(t, filepath.Join(base, "project"))
	control := fixtureDir(t, filepath.Join(base, "control"))
	setAgentFixtureHome(t, home)
	f := &agentFixture{
		service:     New(&config.UnifiedConfig{Sandbox: config.SandboxConfig{Enabled: boxed}}),
		requestPath: filepath.Join(control, "request.json"),
		base:        base,
		home:        home,
	}
	fixtureDir(t, filepath.Join(home, coagenthome.DirName))
	socket := filepath.Join(home, coagenthome.DirName, coagenthome.AgentSocketFileName)
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, listener.Close()) })
	sandbox, err := f.service.Sandbox(project, "")
	require.NoError(t, err)
	output, err := coagenthome.ProcessProjectDir(7)
	require.NoError(t, err)
	fixtureDir(t, output)
	f.cache, err = shellenv.CacheRoot()
	require.NoError(t, err)
	f.request = agentProbeRequest{
		Tree:       sessionwire.Tree{ProjectID: 7, WorkDir: project, Sandbox: &sandbox},
		OutputRoot: output,
		ReportPath: filepath.Join(output, "report.json"),
		Socket:     socket,
		Outside:    filepath.Join(control, "outside-write"),
	}
	t.Setenv(probeRequestVariable, f.requestPath)

	return f
}

func setAgentFixtureHome(t *testing.T, home string) {
	t.Helper()

	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		if strings.HasPrefix(name, "XDG_") && strings.HasSuffix(name, "_HOME") {
			t.Setenv(name, filepath.Join(home, strings.ToLower(name)))
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
}

func (f *agentFixture) start(t *testing.T, action string) *agentProcess {
	t.Helper()
	f.request.Action = action
	encoded, err := json.Marshal(f.request)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(f.requestPath, encoded, 0o600))
	a, ok := f.service.StartAgent(f.request.Tree, "test-key").(*agentProcess)
	require.True(t, ok)
	t.Cleanup(func() { stopFixtureAgent(t, f, a) })

	return a
}

func (f *agentFixture) report(t *testing.T, a *agentProcess) agentProbeReport {
	t.Helper()
	var report agentProbeReport
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(f.request.ReportPath)
		if err == nil && json.Unmarshal(data, &report) == nil {
			return true
		}
		select {
		case <-a.Done():
			require.NoError(t, a.Err(), "agent ended before its report")
		default:
		}
		return false
	}, 10*time.Second, 5*time.Millisecond)

	return report
}

func fixtureDir(t *testing.T, path string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(path, 0o700))
	return path
}

func stopFixtureAgent(t *testing.T, f *agentFixture, a *agentProcess) {
	t.Helper()
	select {
	case <-a.Done():
		return
	default:
	}
	pid := strconv.Itoa(a.process.Pid)
	cwd, err := os.Readlink(filepath.Join("/proc", pid, "cwd"))
	if os.IsNotExist(err) {
		<-a.Done()
		return
	}
	require.NoError(t, err)
	cmdline, err := os.ReadFile(filepath.Join("/proc", pid, "cmdline"))
	require.NoError(t, err)
	require.Contains(t, string(cmdline), AgentMode)
	if !strings.HasPrefix(cwd, f.base) {
		require.Equal(t, "/", cwd)
		if f.request.Tree.Sandbox.Enabled {
			require.Contains(t, string(cmdline), f.base)
		} else {
			env, err := os.ReadFile(filepath.Join("/proc", pid, "environ"))
			require.NoError(t, err)
			require.Contains(t, string(env), "HOME="+f.home+"\x00")
		}
	}
	a.Kill()
	select {
	case <-a.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("owned agent did not end after Kill")
	}
}

func fixtureDescendants(pid int) []int {
	var result []int
	root := filepath.Join("/proc", strconv.Itoa(pid), "task")
	tasks, err := os.ReadDir(root)
	if err != nil {
		return result
	}
	seen := make(map[int]bool)
	for _, task := range tasks {
		data, err := os.ReadFile(filepath.Join(root, task.Name(), "children"))
		if err != nil {
			continue
		}
		for field := range strings.FieldsSeq(string(data)) {
			child, err := strconv.Atoi(field)
			if err != nil || seen[child] {
				continue
			}
			seen[child] = true
			result = append(result, child)
			result = append(result, fixtureDescendants(child)...)
		}
	}

	return result
}

func fixtureProcessGone(pid int) bool {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	return os.IsNotExist(err) || strings.Contains(string(data), "State:\tZ")
}
