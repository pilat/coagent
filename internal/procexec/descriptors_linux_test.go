//go:build linux

package procexec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestCloseDescriptorsOnExec_PreservesStdioAndMarksInheritedPipes(t *testing.T) {
	var before [3]int
	for fd := range before {
		before[fd] = descriptorFlags(t, fd)
	}

	var pipe [2]int
	require.NoError(t, unix.Pipe(pipe[:]))
	t.Cleanup(func() {
		for _, fd := range pipe {
			assert.NoError(t, unix.Close(fd))
		}
	})
	for _, fd := range pipe {
		require.Zero(t, descriptorFlags(t, fd)&unix.FD_CLOEXEC)
	}

	require.NoError(t, CloseDescriptorsOnExec())
	for _, fd := range pipe {
		assert.NotZero(t, descriptorFlags(t, fd)&unix.FD_CLOEXEC,
			"inherited pipe descriptor %d remains open across exec", fd)
	}
	for fd, flags := range before {
		assert.Equal(t, flags, descriptorFlags(t, fd), "standard descriptor %d flags changed", fd)
	}
}

func descriptorFlags(t *testing.T, fd int) int {
	t.Helper()
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	require.NoError(t, err)

	return flags
}
