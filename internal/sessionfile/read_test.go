package sessionfile

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
)

func TestReadSent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file, err := SaveSent(7, 42, "report.txt", []byte("0123456789"))
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		offset  int64
		limit   int
		want    string
		omitted int64
	}{
		{name: "whole", limit: 100, want: "0123456789"},
		{name: "first part", limit: 3, want: "012", omitted: 7},
		{name: "middle part", offset: 3, limit: 3, want: "345", omitted: 4},
		{name: "last part", offset: 9, limit: 3, want: "9"},
		{name: "at end", offset: 10, limit: 3, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content, omitted, err := ReadSent(7, file, tc.offset, tc.limit)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(content))
			assert.Equal(t, tc.omitted, omitted)
			assert.Equal(t, len(content), cap(content), "allocate only this read's bytes")
		})
	}

	_, _, err = ReadSent(7, file, 11, 3)
	require.ErrorContains(t, err, "size 10")
	_, _, err = ReadSent(7, File{Path: file.Path + ".missing", Size: file.Size}, 0, 3)
	require.ErrorIs(t, err, os.ErrNotExist)

	input, err := SaveInput(7, 42, "input.txt", []byte("input"))
	require.NoError(t, err)
	project, err := coagenthome.ProcessProjectDir(7)
	require.NoError(t, err)
	for _, path := range []string{
		file.Path + "/../report.txt", project + "/sent-files-x/file", input.Path, "relative", project,
	} {
		_, _, err := ReadSent(7, File{Path: path}, 0, 3)
		require.Error(t, err, path)
	}

	_, _, err = ReadSent(8, file, 0, 3)
	require.Error(t, err)
}

func TestReadSent_RefusesALinkOutOfTheDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file, err := SaveSent(7, 42, "report.txt", []byte("report"))
	require.NoError(t, err)
	outside := t.TempDir()
	secret := filepath.Join(outside, "private.txt")
	require.NoError(t, os.WriteFile(secret, []byte("private"), 0o600))

	for _, target := range []string{secret, filepath.Join(outside, "missing.txt"), outside} {
		link := filepath.Join(filepath.Dir(file.Path), filepath.Base(target)+"-link")
		require.NoError(t, os.Symlink(target, link))
		path := link
		if target == outside {
			path = filepath.Join(link, "private.txt")
		}

		content, _, err := ReadSent(7, File{Path: path, Size: file.Size}, 0, 100)
		require.Error(t, err, path)
		assert.Empty(t, content)
	}
}

func TestReadSent_FIFORejectedPromptly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file, err := SaveSent(7, 42, "report.txt", []byte("report"))
	require.NoError(t, err)
	path := filepath.Join(filepath.Dir(file.Path), "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	done := make(chan error, 1)
	go func() {
		_, _, err := ReadSent(7, File{Path: path}, 0, 100)
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, ErrChanged)
	case <-time.After(5 * time.Second):
		t.Fatal("read hung opening a writer-less FIFO")
	}

	_, _, err = ReadSent(7, File{Path: filepath.Dir(file.Path)}, 0, 100)
	require.ErrorIs(t, err, ErrChanged)
}

func TestReadSent_LargeFileReadsOnlyTheRequestedPart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file, err := SaveSent(7, 42, "report.txt", []byte("report"))
	require.NoError(t, err)
	const size = int64(50_000_000)
	require.NoError(t, os.Truncate(file.Path, size))
	file.Size = size
	content, omitted, err := ReadSent(7, file, 0, 3)
	require.NoError(t, err)
	assert.Equal(t, "rep", string(content))
	assert.Equal(t, 3, cap(content))
	assert.Equal(t, size-3, omitted)
}

func TestSaveSent_SharesTheInputNameRule(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"../../report.txt", "a\nb?.pdf", "..", strings.Repeat("я", 150) + ".pdf"} {
		input, err := SaveInput(7, 42, name, []byte("input"))
		require.NoError(t, err)
		sent, err := SaveSent(7, 42, name, []byte("sent"))
		require.NoError(t, err)
		assert.Equal(t, filepath.Base(input.Path), filepath.Base(sent.Path))
		assert.Contains(t, sent.Path, "/project-7/sent-files/42/")
		content, err := os.ReadFile(sent.Path)
		require.NoError(t, err)
		assert.Equal(t, "sent", string(content))
		assert.Equal(t, int64(4), sent.Size)
	}
}
