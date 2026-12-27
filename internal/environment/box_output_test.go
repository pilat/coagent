package environment

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/logger"
)

type heldAgentLog struct {
	entered chan struct{}
	release chan struct{}
	copied  chan struct{}
}

// Write holds the matching log line until the test allows copying to complete.
func (w *heldAgentLog) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("stderr-copy-held")) {
		close(w.entered)
		<-w.release
		close(w.copied)
	}
	return len(data), nil
}

func TestBox_ReportsWhyAnAgentEnded(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "printf 'last unterminated failure' >&2; exit 23")
	boxDone(t, a)
	require.ErrorContains(t, a.Err(), "exit status 23")
	assert.Contains(t, a.Err().Error(), "last unterminated failure")
}

func TestBox_DoneJoinsStderr(t *testing.T) {
	f := newBoxFixture(t)
	held := &heldAgentLog{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		copied:  make(chan struct{}),
	}
	logger.Init(logger.WithConsoleOutput(held))
	t.Cleanup(func() { logger.Init(logger.WithConsoleOutput(os.Stderr)) })
	pidFile := filepath.Join(f.folder, "agent.pid")
	a := f.start(t, "echo $PPID > "+boxQuote(pidFile)+"; printf 'stderr-copy-held\\n' >&2")
	release := func() {
		select {
		case <-held.release:
		default:
			close(held.release)
		}
	}
	t.Cleanup(release)
	select {
	case <-held.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("agent stderr never reached the held writer")
	}
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	process := filepath.Join("/proc", strings.TrimSpace(string(data)))
	require.Eventually(t, func() bool {
		_, err := os.Stat(process)
		return os.IsNotExist(err)
	}, 5*time.Second, 10*time.Millisecond, "agent process did not exit while stderr was held")
	select {
	case <-a.Done():
		t.Fatal("Done closed before stderr finished copying")
	default:
	}
	release()
	boxDone(t, a)
	require.NoError(t, a.Err())
	select {
	case <-held.copied:
	default:
		t.Fatal("Done closed before the held stderr write completed")
	}
}
