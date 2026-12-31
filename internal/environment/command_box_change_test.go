package environment

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunCommand_AWorkingCommandGuardsOnlyItsBox(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.ref()))
	tree := f.tree()
	tree.Image = pipelineImage
	ctx, cancel := context.WithCancel(t.Context())
	run := f.command(ctx, tree, Command{Script: "touch command-ready; exec sleep 300"})
	t.Cleanup(func() {
		cancel()
		run.wait(t)
	})
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(f.folder, "command-ready"))

		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	require.ErrorIs(t, f.service.ReplaceBox(t.Context(), f.imageRef()), ErrBoxInUse)
	require.ErrorIs(t, f.service.RemoveBox(t.Context(), f.imageRef(), false), ErrBoxInUse)
	require.NoError(t, f.service.ReplaceBox(t.Context(), f.ref()))
	require.NoError(t, f.service.RemoveBox(t.Context(), f.ref(), false))
	select {
	case <-run.done:
		t.Fatalf("changing another box ended the command: %v", run.err)
	default:
	}
}
