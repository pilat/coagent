//go:build integration && linux

package main

import (
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHarnessE2E_AWorktreeSessionCommits(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		t.Run(strconv.FormatBool(boxed), func(t *testing.T) {
			testProcessWorktreeCommit(t, boxed)
		})
	}
}

func testProcessWorktreeCommit(t *testing.T, boxed bool) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	f := newProcessFixture(t, boxed)
	initial := processSeedRepository(t, f)
	f.provider.set(processWorktreeTurn)
	f.start(t)
	id, directory := processCreateWorktree(t, f)
	f.send(t, id, "e2e:commit in the worktree")
	answer := f.await(t, id, "worktree-committed")
	assert.Equal(t, "worktree-committed", answer.GetContent())
	f.idle(t, id)
	processAssertWorktreeCommit(t, f, id, directory, initial)
	processAssertSourceUnchanged(t, f, initial)
}
