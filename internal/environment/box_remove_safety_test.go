package environment

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveBox_ChecksTheVolumeFolderBeforeRemovingAnyObject(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	volume, before := replaceBoxVolumeLabels(t, f, "wrong folder")
	container := filepath.Join(f.state, f.box.name, "args.json")
	args, err := os.ReadFile(container)
	require.NoError(t, err)
	err = f.service.RemoveBox(t.Context(), 7, f.folder, true)
	require.Error(t, err)
	after, readErr := os.ReadFile(volume)
	require.NoError(t, readErr)
	assert.Equal(t, before, after)
	current, readErr := os.ReadFile(container)
	require.NoError(t, readErr)
	assert.Equal(t, args, current)
	assert.Empty(t, f.calls(t, "rm"))
	for _, call := range f.calls(t, "volume") {
		assert.NotContains(t, call, "rm")
	}
}

func TestRemoveBox_RefusesWhatItLeavesWithTheBoxName(t *testing.T) {
	for _, object := range []string{"container", "volume"} {
		for _, owner := range []string{"foreign", "unlabelled", "missing folder"} {
			if object == "container" && owner == "missing folder" {
				continue
			}

			for _, withHome := range []bool{false, true} {
				if object == "volume" && !withHome {
					continue
				}

				t.Run(
					object+"/"+owner+"/"+map[bool]string{false: "keep home", true: "remove home"}[withHome],
					func(t *testing.T) {
						f := newBoxFixture(t)
						path := filepath.Join(f.state, f.box.name, "args.json")
						if object == "volume" {
							path, _ = replaceBoxVolumeLabels(t, f, owner)
						} else {
							args := []string{"create", "--name", f.box.name, "--label", boxShapeLabel + "=foreign"}
							if owner == "foreign" {
								args = append(args, "--label", boxHomeLabel+"="+f.box.home+"-other")
							}

							f.docker(t, append(args, "fixture/image", "infinity")...)
						}

						before, err := os.ReadFile(path)
						require.NoError(t, err)
						err = f.service.RemoveBox(t.Context(), 7, f.folder, withHome)
						require.Error(t, err)
						if err != nil {
							assert.Contains(t, err.Error(), object)
							assert.Contains(t, err.Error(), f.box.name)
						}

						after, readErr := os.ReadFile(path)
						require.NoError(t, readErr)
						assert.Equal(t, before, after)
					},
				)
			}
		}
	}
}

func TestRemoveBox_RefusesAContainerThatAppearsAfterRemoval(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	release := holdBoxCall(t, f, "hold-after-rm")
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- f.service.RemoveBox(t.Context(), 7, f.folder, false) }()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(f.state, f.box.name))
		return os.IsNotExist(err)
	}, 5*time.Second, 10*time.Millisecond)
	foreign := f.docker(t, "create", "--name", f.box.name,
		"--label", boxShapeLabel+"=foreign", "fixture/image", "infinity")
	release()
	select {
	case err := <-finished:
		require.Error(t, err)
		if err != nil {
			assert.Contains(t, err.Error(), "container")
			assert.Contains(t, err.Error(), f.box.name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("removal did not finish")
	}

	assert.Equal(t, foreign, f.docker(t, "ps", "--all", "--quiet", "--filter", "name=^"+f.box.name+"$"))
}

func TestRemoveBox_RefusesAVolumeThatAppearsAfterRemoval(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	release := holdBoxCall(t, f, "hold-after-volume-rm")
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- f.service.RemoveBox(t.Context(), 7, f.folder, true) }()
	path := filepath.Join(f.state, "volumes", f.box.name)
	require.Eventually(t, func() bool {
		_, err := os.Stat(path)
		return os.IsNotExist(err)
	}, 5*time.Second, 10*time.Millisecond)
	_, before := replaceBoxVolumeLabels(t, f, "foreign")
	release()
	select {
	case err := <-finished:
		require.Error(t, err)
		if err != nil {
			assert.Contains(t, err.Error(), "volume")
			assert.Contains(t, err.Error(), f.box.name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("removal did not finish")
	}

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestBoxVolumeRefusal_NamesTheVolumeAndBothExpectedLabels(t *testing.T) {
	for _, act := range []string{"create", "replace", "remove", "run"} {
		t.Run(act, func(t *testing.T) {
			f := newBoxFixture(t)
			replaceBoxVolumeLabels(t, f, "foreign")
			var err error

			if act == "remove" {
				err = f.service.RemoveBox(t.Context(), 7, f.folder, true)
			} else {
				err = boxVolumeAct(t, f, act)
			}

			require.Error(t, err)
			if err != nil {
				for _, expected := range []string{f.box.name, boxHomeLabel, f.box.home, boxFolderLabel, f.folder} {
					assert.Contains(t, err.Error(), expected)
				}
			}
		})
	}
}
