//go:build integration && linux

package environment

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAgentRuntimeDescriptor_RejectsUnrelatedFiles(t *testing.T) {
	t.Parallel()

	for target, allowed := range map[string]bool{
		"anon_inode:[eventpoll]":                       true,
		"anon_inode:[eventfd]":                         true,
		"/sys/fs/cgroup/service/cpu.max":               true,
		"/sys/fs/cgroup/cpu/service/cpu.cfs_quota_us":  true,
		"/sys/fs/cgroup/cpu/service/cpu.cfs_period_us": true,
		"/sys/fs/cgroup/service/memory.max":            false,
		"/project/cpu.max":                             false,
		"pipe:[123]":                                   false,
	} {
		assert.Equal(t, allowed, agentRuntimeDescriptor(target), target)
	}
}

func assertAgentProbeDescriptors(t *testing.T, report agentProbeReport, boxed bool, serverFile string) {
	t.Helper()

	for fd, target := range report.Descriptors {
		assert.NotEqual(t, serverFile, target)
		if fd == "0" || fd == "1" || fd == "2" || agentRuntimeDescriptor(target) {
			continue
		}

		if !boxed && fd == "3" {
			continue
		}

		t.Errorf("unexpected descriptor %s -> %s", fd, target)
	}
}

func agentRuntimeDescriptor(target string) bool {
	if strings.HasPrefix(target, "anon_inode:") {
		return true
	}

	if !strings.HasPrefix(target, "/sys/fs/cgroup/") {
		return false
	}

	switch filepath.Base(target) {
	case "cpu.max", "cpu.cfs_quota_us", "cpu.cfs_period_us":
		return true
	default:
		return false
	}
}
