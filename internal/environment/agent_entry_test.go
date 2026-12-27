package environment

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_AStalledBootstrapDoesNotHoldAnotherAgentsEnd(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	boxStarted(t, a)
	f.box.entryTimeout = 150 * time.Millisecond
	f.marker(t, "hold-exec", "")
	before := f.count(t, "exec")
	b := f.start(t, "sleep 300")
	require.Eventually(t, func() bool {
		return f.count(t, "exec") > before
	}, 5*time.Second, 10*time.Millisecond)
	a.Kill()
	select {
	case <-a.Done():
	case <-time.After(time.Second):
		t.Fatal("a stalled bootstrap held the other agent's end past its deadline")
	}
	boxDone(t, b)
	require.ErrorContains(t, b.Err(), "wait for agent readiness: context deadline exceeded")
	select {
	case <-b.Started():
		t.Fatal("a timed-out bootstrap reported a started agent")
	default:
	}
}

func TestBox_AnExecCannotEnterAnUncheckedGeneration(t *testing.T) {
	f := newBoxFixture(t)
	held := f.marker(t, "hold-exec", "")
	written := filepath.Join(f.folder, "unverified")
	a := f.start(t, "touch "+boxQuote(written))
	f.waitCall(t, "exec", AgentMode)
	select {
	case <-a.Started():
		t.Fatal("the Docker client was mistaken for a running agent")
	default:
	}
	f.docker(t, "stop", "-t", "0", f.box.name)
	f.docker(t, "start", f.box.name)
	b := f.start(t, "sleep 300")
	require.NoError(t, os.Remove(held))
	boxDone(t, a)
	require.ErrorContains(t, a.Err(), "box changed before its agent was admitted")
	assert.NoFileExists(t, written)
	boxStarted(t, b)
}

func TestBox_KillBeforeBootstrapEndsTheEntry(t *testing.T) {
	f := newBoxFixture(t)
	held := f.marker(t, "hold-exec", "")
	a := f.start(t, "sleep 300")
	f.waitCall(t, "exec", AgentMode)
	a.Kill()
	boxDone(t, a)
	select {
	case <-a.Started():
		t.Fatal("cancelled bootstrap reported an agent")
	default:
	}
	require.NoError(t, os.Remove(held))
	b := f.start(t, "sleep 300")
	boxStarted(t, b)
}
