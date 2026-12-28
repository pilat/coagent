//go:build unix

package safefile

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadersRefuseWhatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	pipe := filepath.Join(dir, "pipe")
	require.NoError(t, os.WriteFile(file, []byte("content"), 0o600))
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	project, err := OpenProject(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, project.Close()) })

	for name, read := range map[string]func(string) ([]byte, error){
		"ReadRegular":      ReadRegular,
		"Project.ReadFile": project.ReadFile,
	} {
		t.Run(name, func(t *testing.T) {
			content, err := read(file)
			require.NoError(t, err)
			assert.Equal(t, "content", string(content))
			_, err = read(dir)
			require.Error(t, err)

			refused := make(chan error, 1)
			go func() {
				_, err := read(pipe)
				refused <- err
			}()
			select {
			case err := <-refused:
				require.ErrorContains(t, err, "not a regular file")
			case <-time.After(5 * time.Second):
				t.Fatal("hung on a pipe without a writer")
			}
		})
	}
}

func TestReadersLeaveAWaitingWriterAlone(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	project, err := OpenProject(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, project.Close()) })

	released := make(chan struct{})
	go func() {
		writer, err := os.OpenFile(pipe, os.O_WRONLY, 0)
		if err == nil {
			_ = writer.Close()
		}
		close(released)
	}()

	for range 50 {
		_, err := ReadRegular(pipe)
		require.Error(t, err)
		_, err = project.ReadFile(pipe)
		require.Error(t, err)
		time.Sleep(time.Millisecond)
	}

	select {
	case <-released:
		t.Fatal("a refused read released the pipe's writer")
	default:
	}

	reader, err := os.OpenFile(pipe, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	select {
	case <-released:
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not meet its real reader")
	}
}
