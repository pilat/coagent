package environment

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_RunsOnlyWhileAnAgentIsInside(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	b := f.start(t, "sleep 300")
	boxStarted(t, a)
	boxStarted(t, b)
	assert.Equal(t, 1, f.count(t, "start"))
	a.Kill()
	boxDone(t, a)
	assert.Zero(t, f.count(t, "stop"))
	b.Kill()
	boxDone(t, b)
	assert.Equal(t, 1, f.count(t, "stop"))
	c := f.start(t, "sleep 300")
	boxStarted(t, c)
	assert.Equal(t, 2, f.count(t, "start"))
	assert.Equal(t, 1, f.count(t, "create"))
}

func TestBox_AStartWaitsForTheStop(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	boxStarted(t, a)
	held := f.marker(t, "hold-stop", "")
	a.Kill()
	f.waitCall(t, "stop", "")
	b := f.start(t, "sleep 300")
	select {
	case <-b.Started():
		t.Fatal("an entry overlapped the last agent's stop")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, os.Remove(held))
	boxDone(t, a)
	boxStarted(t, b)
}

func TestBox_KillEndsThePreparation(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "hold-create", "")
	a := f.start(t, "sleep 300")
	f.waitCall(t, "create", "")
	a.Kill()
	boxDone(t, a)
	select {
	case <-a.Started():
		t.Fatal("preparation reported a started agent")
	default:
	}
	assert.Error(t, a.Err())
}

func TestBox_AKilledAgentTakesItsTreeAlong(t *testing.T) {
	f := newBoxFixture(t)
	ready := filepath.Join(f.folder, "ready")
	child := filepath.Join(f.folder, "child")
	a := f.start(
		t,
		"setsid sh -c "+boxQuote("echo $$ > "+boxQuote(child)+"; exec sleep 300")+" & touch "+boxQuote(ready)+"; wait",
	)
	b := f.start(t, "sleep 300")
	boxStarted(t, a)
	boxStarted(t, b)
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(child)
		return err == nil && len(data) > 0
	}, 5*time.Second, 10*time.Millisecond)
	a.Kill()
	boxDone(t, a)
	data, err := os.ReadFile(child)
	require.NoError(t, err)
	status, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(string(data)), "status"))
	assert.True(
		t,
		os.IsNotExist(err) || strings.Contains(string(status), "State:\tZ"),
		"detached process survived its agent",
	)
	select {
	case <-b.Done():
		t.Fatal("ending one mark ended its neighbour")
	default:
	}
}

func TestBox_IsNotGoneWhileTheMarkIsFound(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	b := f.start(t, "sleep 300")
	boxStarted(t, a)
	boxStarted(t, b)
	f.marker(t, "fail-end", "2")
	a.Kill()
	f.waitCall(t, "exec", "end_tree")
	select {
	case <-a.Done():
		t.Fatal("agent reported gone after a failed search")
	default:
	}
	boxDone(t, a)
	assert.Zero(t, f.count(t, "stop"))
}

func TestBox_StopsABoxThatAdmitsNoSearch(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	b := f.start(t, "sleep 300")
	boxStarted(t, a)
	boxStarted(t, b)
	f.marker(t, "fail-end", "unavailable")
	a.Kill()
	boxDone(t, a)
	boxDone(t, b)
	searches := 0
	for _, call := range f.calls(t, "exec") {
		if slices.Contains(call, "end_tree") {
			searches++
		}
	}
	assert.Equal(t, endTreeAttempts, searches)
	assert.NotZero(t, f.count(t, "stop"))
}
