package daemon

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBackgroundProcessOutput_ANonRegularFileKeepsItsErrorText(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	process := seedReadableProcess(t, h, root, root, "directory-output", "call", nil)
	require.NoError(t, os.Rename(process.OutputPath, process.OutputPath+".saved"))
	require.NoError(t, os.Mkdir(process.OutputPath, 0o700))

	_, err := toolCallController(t, h).BackgroundProcessOutput(t.Context(), root, process.ID, 100)
	require.EqualError(t, err,
		"read background process output: read background process output: captured output is not a regular file")
}
