package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_RefusesAVolumeAdoptedAfterTheOwnershipCheck(t *testing.T) {
	for _, act := range []string{"run", "create", "replace"} {
		for _, owner := range []string{"foreign", "wrong folder", "unlabelled", "missing folder"} {
			t.Run(act+"/"+owner, func(t *testing.T) {
				f := newBoxFixture(t)
				if act == "replace" {
					require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
				}

				created := f.count(t, "create")
				volumeCalls := f.count(t, "volume")
				release := holdBoxCall(t, f, "hold-volume-create")
				defer release()
				finished := make(chan error, 1)
				go func() { finished <- boxVolumeAct(t, f, act) }()
				require.Eventually(t, func() bool {
					return slices.ContainsFunc(f.calls(t, "volume")[volumeCalls:], func(call []string) bool {
						return len(call) > 1 && call[1] == "create"
					})
				}, 5*time.Second, 10*time.Millisecond)
				path, before := replaceBoxVolumeLabels(t, f, owner)
				release()
				select {
				case err := <-finished:
					require.Error(t, err)
				case <-time.After(10 * time.Second):
					t.Fatal("box creation did not finish")
				}

				after, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, before, after)
				assert.Equal(t, created+1, f.count(t, "create"))
				assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
				for _, call := range f.calls(t, "volume")[volumeCalls:] {
					assert.NotContains(t, call, "rm")
				}
			})
		}
	}
}

func TestBox_RefusesAVolumeSwappedBeforeTheContainerIsCreated(t *testing.T) {
	for _, act := range []string{"run", "create", "replace"} {
		t.Run(act, func(t *testing.T) {
			f := newBoxFixture(t)
			if act == "replace" {
				require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
			}

			created := f.count(t, "create")
			starts := f.count(t, "start")
			release := holdBoxCall(t, f, "hold-create")
			defer release()
			finished := make(chan error, 1)
			go func() { finished <- boxVolumeAct(t, f, act) }()
			require.Eventually(t, func() bool {
				return f.count(t, "create") == created+1
			}, 5*time.Second, 10*time.Millisecond)
			removed := f.count(t, "rm")
			volumeCalls := f.count(t, "volume")
			path, before := replaceBoxVolumeLabels(t, f, "foreign")
			release()
			select {
			case err := <-finished:
				require.ErrorContains(t, err, "not labelled")
			case <-time.After(10 * time.Second):
				t.Fatal("box creation did not finish")
			}

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, before, after)
			assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
			assert.Equal(t, starts, f.count(t, "start"))
			calls := f.calls(t, "rm")[removed:]
			require.Len(t, calls, 1)
			require.Len(t, calls[0], 2)
			assert.NotEqual(t, f.box.name, calls[0][1], "remove the created id, never a reused name")
			for _, call := range f.calls(t, "volume")[volumeCalls:] {
				assert.NotContains(t, call, "rm")
			}
		})
	}
}

func TestReplaceBox_RefusesAWrongVolumeBeforeRemovingTheOldBox(t *testing.T) {
	for _, owner := range []string{"foreign", "wrong folder", "unlabelled", "missing folder"} {
		t.Run(owner, func(t *testing.T) {
			f := newBoxFixture(t)
			require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
			path, before := replaceBoxVolumeLabels(t, f, owner)
			container := f.box.containerID
			stops := f.count(t, "stop")
			require.ErrorContains(t, f.service.ReplaceBox(t.Context(), 7, f.folder), "not labelled")
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, before, after)
			assert.Equal(t, container, f.docker(t, "ps", "--all", "--quiet", "--filter", "name=^"+f.box.name+"$"))
			assert.Equal(t, stops, f.count(t, "stop"))
			assert.Empty(t, f.calls(t, "rm"))
			assert.Equal(t, 1, f.count(t, "create"))
		})
	}
}

func TestBox_RefusesAHomeVolumeWithoutAFolderLabel(t *testing.T) {
	f := newBoxFixture(t)
	f.docker(t, "volume", "create", "--label", boxHomeLabel+"="+f.box.home, f.box.name)
	path := filepath.Join(f.state, "volumes", f.box.name)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	release, err := f.box.enter(t.Context())
	if release != nil {
		release()
	}

	require.Error(t, err)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.Zero(t, f.box.inside)
	assert.Equal(t, 1, f.count(t, "create"))
	assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
	assert.Zero(t, f.count(t, "start"))
	for _, call := range f.calls(t, "volume") {
		assert.NotContains(t, call, "rm")
	}
}

func boxVolumeAct(t *testing.T, f *boxFixture, act string) error {
	t.Helper()
	switch act {
	case "create":
		return f.service.CreateBox(t.Context(), 7, f.folder)
	case "replace":
		return f.service.ReplaceBox(t.Context(), 7, f.folder)
	default:
		release, err := f.box.enter(t.Context())
		if release != nil {
			release()
		}

		return err
	}
}

func replaceBoxVolumeLabels(t *testing.T, f *boxFixture, owner string) (string, []byte) {
	t.Helper()
	labels := []string{}

	if owner != "unlabelled" {
		home := f.box.home
		folder := f.folder + "-other"
		if owner == "foreign" {
			home += "-other"
			folder = f.folder
		}

		labels = []string{"--label", boxHomeLabel + "=" + home}
		if owner != "missing folder" {
			labels = append(labels, "--label", boxFolderLabel+"="+folder)
		}
	}

	path := filepath.Join(f.state, "volumes", f.box.name)
	data, err := json.Marshal(labels)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return path, data
}
