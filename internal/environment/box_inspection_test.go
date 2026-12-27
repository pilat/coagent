package environment

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_AFailedInspectionDoesNotEndItsNeighbour(t *testing.T) {
	for _, phase := range []string{"joining", "admission", "unreachable"} {
		t.Run(phase, func(t *testing.T) {
			f := newBoxFixture(t)
			a := f.start(t, "sleep 300")
			boxStarted(t, a)
			var b *boxAgent
			if phase == "admission" {
				held := f.marker(t, "hold-exec", "")
				before := f.count(t, "exec")
				b = f.start(t, "sleep 300")
				require.Eventually(
					t,
					func() bool { return f.count(t, "exec") > before },
					5*time.Second,
					10*time.Millisecond,
				)
				f.marker(t, "fail-inspect", "inspection refused")
				require.NoError(t, os.Remove(held))
			} else {
				f.marker(t, "fail-inspect", "inspection refused")
				if phase == "unreachable" {
					f.marker(t, "fail-ps", "engine cannot be asked")
				}
				b = f.start(t, "sleep 300")
			}
			boxDone(t, b)
			require.ErrorContains(t, b.Err(), "inspection refused")
			assert.Zero(t, f.count(t, "stop"))
			select {
			case <-a.Done():
				t.Fatal("an inspection failure ended the neighbouring agent")
			default:
			}
		})
	}
}
