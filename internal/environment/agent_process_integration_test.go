//go:build integration && linux

package environment

import (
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
	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestAgentBox_WritesOnlyItsOwn(t *testing.T) {
	f := newAgentFixture(t, true)
	database := filepath.Join(f.home, coagenthome.DirName, coagenthome.DBFileName)
	require.NoError(t, os.WriteFile(database, []byte("database marker"), 0o600))
	other := fixtureDir(t, filepath.Join(f.base, "other-project"))
	shared := fixtureDir(t, filepath.Join(f.home, coagenthome.DirName, "cache"))
	hostSnapshot := filepath.Join(f.cache, "host-snapshot")
	require.NoError(t, os.WriteFile(hostSnapshot, []byte("host snapshot"), 0o600))
	allowed := []string{
		filepath.Join(f.request.Tree.WorkDir, "agent-write"),
		filepath.Join(f.request.OutputRoot, "agent-write"),
		filepath.Join(f.cache, "private-write"),
	}
	denied := []string{
		database,
		filepath.Join(other, "agent-write"),
		f.request.Outside,
		filepath.Join(shared, "agent-write"),
	}
	f.request.WritePaths = append(append([]string(nil), allowed...), denied...)
	f.request.ReadPaths = []string{hostSnapshot}
	a := f.start(t, "inspect")
	report := f.report(t, a)
	for _, path := range allowed {
		assert.Empty(t, report.Writes[path], "agent should write %s", path)
	}
	for _, path := range denied {
		assert.NotEmpty(t, report.Writes[path], "agent wrote outside its authority: %s", path)
	}
	assert.NotEmpty(t, report.ImageWriteError, "agent could open its running image for writing")
	assert.NotEqual(t, "host snapshot", report.Reads[hostSnapshot])
	assert.NoFileExists(t, filepath.Join(f.cache, "private-write"), "agent wrote into the host snapshot folder")
}

func TestAgentBox_HoldsNothingOfTheServer(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f := newAgentFixture(t, boxed)
			serverFile := filepath.Join(f.base, "server-only")
			file, err := os.Create(serverFile)
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, file.Close()) })
			a := f.start(t, "inspect")
			report := f.report(t, a)
			assert.True(t, report.TokenOnStdin)
			assert.False(t, report.TokenInEnvironment)
			require.Len(t, report.Arguments, 2)
			assert.Equal(t, AgentMode, report.Arguments[1])
			assert.NotContains(t, strings.Join(report.Arguments, " "), "test-key")
			workDir := "/"
			if boxed {
				workDir = f.request.Tree.WorkDir
			}
			assert.Equal(t, environmentDigest(agentEnvironment(workDir)), report.EnvironmentDigest)
			for fd, target := range report.Descriptors {
				assert.NotEqual(t, serverFile, target)
				if fd == "0" || fd == "1" || fd == "2" || strings.HasPrefix(target, "anon_inode:") {
					continue
				}
				if !boxed && fd == "3" {
					continue
				}
				t.Errorf("unexpected descriptor %s -> %s", fd, target)
			}
			namespace, err := os.Readlink("/proc/self/ns/pid")
			require.NoError(t, err)
			if boxed {
				assert.NotEqual(t, namespace, report.PIDNamespace)
				assert.NotContains(t, report.PIDs, os.Getpid())
			} else {
				assert.Equal(t, namespace, report.PIDNamespace)
			}
			t.Logf("boxed=%t descriptors=%v cmdline=%q environment=%d matching entries; token absent", boxed,
				report.Descriptors, report.Arguments, len(report.EnvironmentKeys))
		})
	}
}

func TestAgentBox_RunsANestedSandbox(t *testing.T) {
	f := newAgentFixture(t, true)
	project := f.request.Tree.WorkDir
	f.request.DeniedFile = filepath.Join(project, "denied-file")
	f.request.DeniedFolder = fixtureDir(t, filepath.Join(project, "denied-folder"))
	f.request.VisibleFile = filepath.Join(f.request.DeniedFolder, "visible")
	f.request.DeniedSocket = filepath.Join(project, "denied.sock")
	for _, path := range []string{f.request.DeniedFile, filepath.Join(f.request.DeniedFolder, "secret")} {
		require.NoError(t, os.WriteFile(path, []byte("test-key"), 0o600))
	}
	require.NoError(t, os.WriteFile(f.request.VisibleFile, []byte("visible"), 0o600))
	listener, err := net.Listen("unix", f.request.DeniedSocket)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, listener.Close()) })
	f.request.Tree.Sandbox.ProjectRules = []sandboxpolicy.Rule{
		{Deny: f.request.DeniedFile},
		{Deny: f.request.DeniedFolder},
		{Allow: f.request.VisibleFile},
		{Deny: f.request.DeniedSocket},
	}
	a := f.start(t, "nested")
	report := f.report(t, a)
	assert.Empty(t, report.NestedError, "our own outer launch did not support the nested command")
	assert.FileExists(t, filepath.Join(project, "nested-write"))
	assert.NoFileExists(t, f.request.Outside)
}

func TestAgentProcess_KillTakesTheBoxAlong(t *testing.T) {
	f := newAgentFixture(t, true)
	a := f.start(t, "hang")
	f.report(t, a)
	var children []int
	require.Eventually(t, func() bool {
		children = fixtureDescendants(a.process.Pid)
		for _, pid := range children {
			data, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
			if strings.HasPrefix(string(data), "sleep\x00100\x00") {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
	stopFixtureAgent(t, f, a)
	for _, pid := range children {
		require.Eventually(t, func() bool { return fixtureProcessGone(pid) }, 5*time.Second, 5*time.Millisecond,
			"box child %d outlived its agent", pid)
	}
}

func TestAgentProcess_ReportsWhyItCouldNotStart(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f := newAgentFixture(t, boxed)
			a := f.start(t, "fail")
			select {
			case <-a.Done():
			case <-time.After(10 * time.Second):
				t.Fatal("failed agent did not exit")
			}
			require.ErrorContains(t, a.Err(), "exit status 23")
			require.ErrorContains(t, a.Err(), "last cause without newline")
		})
	}
}

func TestAgentProcess_AGoneFolder(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			f := newAgentFixture(t, boxed)
			require.NoError(t, os.RemoveAll(f.request.Tree.WorkDir))
			a := f.start(t, "inspect")
			if !boxed {
				assert.True(t, f.report(t, a).TokenOnStdin)
				return
			}
			<-a.Done()
			require.ErrorContains(t, a.Err(), f.request.Tree.WorkDir)
			require.ErrorContains(t, a.Err(), "no such file or directory")
		})
	}
}
