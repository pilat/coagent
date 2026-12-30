package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_ReplacesAVolumeFromAnotherFolder(t *testing.T) {
	f := newBoxFixture(t)
	old := filepath.Join(filepath.Dir(f.folder), "old ' folder\nwith newline")
	require.NoError(t, os.Mkdir(old, 0o700))
	seedBoxForCleanup(t, f, f.box.name, old, f.box.home)
	f.enter(t)
	assert.Equal(t, [][]string{{"rm", f.box.name}, {"volume", "rm", f.box.name}}, boxRemovalCalls(t, f, f.box.name))
	require.NoError(t, os.Rename(old, old+".gone"))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	assert.DirExists(t, filepath.Join(f.state, f.box.name))
	assert.FileExists(t, filepath.Join(f.state, "volumes", f.box.name))
}

func TestBox_KeepsAVolumeOnlyForItsFolder(t *testing.T) {
	for _, folderLabel := range []string{"same", "absent", "unlabelled"} {
		t.Run(folderLabel, func(t *testing.T) {
			f := newBoxFixture(t)
			folder := ""
			if folderLabel == "same" {
				folder = f.folder
			}
			if folderLabel == "unlabelled" {
				f.docker(t, "volume", "create", f.box.name)
			}
			seedBoxForCleanup(t, f, f.box.name, folder, f.box.home)
			path := filepath.Join(f.state, "volumes", f.box.name)
			before, err := os.ReadFile(path)
			require.NoError(t, err)
			release, err := f.box.enter(t.Context())
			if release != nil {
				release()
			}

			if folderLabel == "same" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "not labelled")
				assert.Zero(t, f.box.inside)
			}

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, before, after)
			removed := [][]string{{"rm", f.box.name}}
			if folderLabel != "same" {
				removed = append(removed, []string{"rm", f.box.name})
				assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
				assert.Zero(t, f.count(t, "start"))
			}
			assert.Equal(t, removed, boxRemovalCalls(t, f, f.box.name))
		})
	}
}

func TestBox_AVolumeInspectionErrorStopsTheStart(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "fail-volume-ls", "")
	_, err := f.box.enter(t.Context())
	require.ErrorContains(t, err, "fixture volume inspection failed")
	assert.Empty(t, f.calls(t, "create"))
	assert.Empty(t, boxRemovalCalls(t, f, f.box.name))
}

func TestBox_KeepsAVolumeFromAnotherHome(t *testing.T) {
	f := newBoxFixture(t)
	f.docker(t, "volume", "create", "--label", boxHomeLabel+"="+f.box.home+"-other",
		"--label", boxFolderLabel+"="+f.folder+"-other", f.box.name)
	path := filepath.Join(f.state, "volumes", f.box.name)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	release, err := f.box.enter(t.Context())
	if release != nil {
		release()
	}

	require.ErrorContains(t, err, "not labelled")
	assert.Zero(t, f.box.inside)
	assert.Equal(t, 1, f.count(t, "create"))
	assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
	assert.Zero(t, f.count(t, "start"))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	assert.Equal(t, [][]string{{"rm", f.box.name}}, boxRemovalCalls(t, f, f.box.name))
}
