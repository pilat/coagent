package coagenthome

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

type swappingSkillFS struct {
	fs.FS
	path   string
	before func()
}

type boundarySkillFolder struct{ files fs.FS }

func TestOpenSkillFolder_RefusesPipesWithoutWaiting(t *testing.T) {
	for _, name := range []string{"folder", "SKILL.md", "reference"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			path := filepath.Join(home, DirName, skillsDirName, "walk")
			writeHomeSource(t, filepath.Join(path, "SKILL.md"), "document")
			writeHomeSource(t, filepath.Join(path, "reference"), "reference")
			target := path
			if name != "folder" {
				target = filepath.Join(path, name)
			}
			folder, err := OpenSkillFolder("walk")
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, folder.Close()) })
			_, err = fs.ReadDir(folder.FS(), ".")
			require.NoError(t, err)
			require.NoError(t, os.Rename(target, target+"-saved"))
			require.NoError(t, syscall.Mkfifo(target, 0o600))
			done := make(chan error, 1)
			go func() {
				if name == "folder" {
					opened, err := OpenSkillFolder("walk")
					if err == nil {
						_ = opened.Close()
					}
					done <- err
					return
				}
				_, err := fs.ReadFile(folder.FS(), name)
				done <- err
			}()
			select {
			case err := <-done:
				require.Error(t, err)
			case <-time.After(3 * time.Second):
				fd, err := syscall.Open(target, syscall.O_RDWR|syscall.O_NONBLOCK, 0)
				if err == nil {
					_ = syscall.Close(fd)
				}
				t.Fatal("opening a global skill pipe blocked")
			}
		})
	}
}

func TestOpenSkillFolder_RefusesAListedDirectorySwappedForAHiddenLink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, DirName, skillsDirName, "walk")
	writeHomeSource(t, filepath.Join(path, "SKILL.md"), "document")
	writeHomeSource(t, filepath.Join(path, "examples", "d", "good"), "good")
	writeHomeSource(t, filepath.Join(path, ".git", "config"), "private hidden data")
	raw, err := sessionwire.ReadSkillFiles(os.DirFS(filepath.Dir(path)), ".")
	require.NoError(t, err)
	folder, err := OpenSkillFolder("walk")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, folder.Close()) })
	files := swappingSkillFS{FS: folder.FS(), path: "examples/d", before: func() {
		original := filepath.Join(path, "examples", "d")
		require.NoError(t, os.Rename(original, original+"-saved"))
		require.NoError(t, os.Symlink("../.git", original))
	}}
	got, err := sessionwire.ReadSkillFolders(raw, func(string) (boundarySkillFolder, error) {
		return boundarySkillFolder{files: files}, nil
	})
	require.NoError(t, err)
	require.Len(t, got, 1)
	for _, file := range got[0].Files {
		assert.NotContains(t, string(file.Content), "private hidden data")
	}
	assert.Contains(t, got[0].Skipped, "examples/d (cannot be read)")
}

func (s swappingSkillFS) Open(name string) (fs.File, error) {
	if name == s.path {
		s.before()
	}
	return s.FS.Open(name)
}

func (f boundarySkillFolder) FS() fs.FS  { return f.files }
func (boundarySkillFolder) Close() error { return nil }
