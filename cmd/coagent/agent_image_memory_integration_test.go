//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type processMemorySample struct {
	RSSKiB     int64
	PrivateKiB int64
}

func TestHarnessE2E_AgentImageMemory(t *testing.T) {
	f := newProcessFixture(t, true)
	f.provider.set(func(processModelRequest) processModelReply {
		return processModelReply{Text: "image-memory-answer"}
	})
	f.start(t)
	before := processSharedMemory(t)
	id := f.root(t, "")
	f.send(t, id, "image memory turn")
	f.await(t, id, "image-memory-answer")
	f.idle(t, id)
	pid := f.agent(t)
	after := processSharedMemory(t)
	memory := processMemory(t, true, pid)
	host, err := os.Stat(f.binary)
	require.NoError(t, err)
	bound, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid), "root", "dev", "coagent"))
	require.NoError(t, err)
	require.True(t, os.SameFile(host, bound), "the real boxed agent copied its reachable image")
	t.Logf("image-memory bytes=%d Shmem-before=%dKiB Shmem-after=%dKiB delta=%dKiB VmRSS=%dKiB private=%dKiB",
		host.Size(), before, after, after-before, memory.RSSKiB, memory.PrivateKiB)
}

func processSharedMemory(t *testing.T) int64 {
	t.Helper()
	data, err := os.ReadFile("/proc/meminfo")
	require.NoError(t, err)
	return processMemoryField(string(data), "Shmem:")
}

func processMemory(t *testing.T, boxed bool, pid int) processMemorySample {
	t.Helper()
	status, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))

	require.NoError(t, err)
	rollup, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "smaps_rollup"))

	require.NoError(t, err)
	rss := processMemoryField(string(status), "VmRSS:")
	private := processMemoryField(
		string(rollup),
		"Private_Dirty:",
	) + processMemoryField(
		string(rollup),
		"Private_Clean:",
	)
	assert.Positive(t, rss)
	assert.Positive(t, private)
	t.Logf("idle-after-turn boxed=%t agent=%d VmRSS=%dKiB private=%dKiB", boxed, pid, rss, private)

	return processMemorySample{
		RSSKiB:     rss,
		PrivateKiB: private,
	}
}

func processMemoryField(text, name string) int64 {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, name) {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				value, _ := strconv.ParseInt(fields[1], 10, 64)

				return value
			}
		}
	}

	return 0
}
