package procexec

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloseExtraFiles_ClosesFilesAndClearsCommand(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = reader.Close()
		assert.NoError(t, writer.Close())
	})

	cmd := &exec.Cmd{ExtraFiles: []*os.File{reader}}

	CloseExtraFiles(cmd)

	_, err = reader.Stat()
	require.ErrorIs(t, err, os.ErrClosed)
	assert.Nil(t, cmd.ExtraFiles)
}
