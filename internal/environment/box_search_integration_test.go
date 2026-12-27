//go:build integration && linux

package environment

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxEngine_AnEmptySearchDoesNotLeaveATree(t *testing.T) {
	f := newEngineFixture(t)
	ready := filepath.Join(f.folder, "ready")
	a := f.start(t, "touch "+engineQuote(ready)+"; exec sleep 300")
	b := f.start(t, "sleep 400")
	require.Eventually(t, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	wrapper := filepath.Join(f.folder, "grep")
	counter := filepath.Join(f.folder, "grep.calls")
	require.NoError(t, os.WriteFile(wrapper, []byte("#!/bin/sh\ncounter="+engineQuote(counter)+"\n"+`
count=0
if [ -f "$counter" ]; then
    read -r count < "$counter"
fi
count=$((count + 1))
printf '%s\n' "$count" > "$counter" || exit 1
if [ "$count" -le 2 ]; then
    cat > /dev/null
    printf '(standard input)\n'
    exit 0
fi
exec /usr/bin/grep "$@"
`), 0o755))
	f.docker(t, "exec", "--user=0:0", f.box.name, "cp", wrapper, "/usr/local/bin/grep")
	assert.Equal(t, "/usr/local/bin/grep", f.shell(t, "command -v grep"))
	a.Kill()
	engineDone(t, a)
	assert.Equal(t, "10", f.shell(t, "cat "+engineQuote(counter)))
	processes := f.docker(t, "top", f.box.name, "-eo", "pid,args")
	assert.NotContains(t, processes, "sleep 300", "Done closed while the marked process still ran")
	assert.Contains(t, processes, "sleep 400")
	select {
	case <-b.Done():
		t.Fatal("ending one tree ended its neighbour")
	default:
	}
}
