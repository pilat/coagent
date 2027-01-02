package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestBoxImages_AContainerForAnotherImageIsNeverChanged(t *testing.T) {
	for _, act := range []string{"run", "create", "replace", "remove", "remove home"} {
		t.Run(act, func(t *testing.T) {
			f := newBoxFixture(t)
			ref := f.imageRef()
			require.NoError(t, f.service.CreateBox(t.Context(), ref))
			b, err := f.service.projectBox(ref)
			require.NoError(t, err)
			path := filepath.Join(f.state, b.name, "args.json")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			var args []string
			require.NoError(t, json.Unmarshal(data, &args))
			for i, arg := range args {
				if strings.HasPrefix(arg, boxImageLabel+"=") {
					args[i] = boxImageLabel + "=another:image"
				}
			}
			before, err := json.Marshal(args)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, before, 0o600))
			stops, removals, creations := f.count(t, "stop"), f.count(t, "rm"), f.count(t, "create")
			switch act {
			case "run":
				var release func()
				release, err = b.enter(t.Context())
				if release != nil {
					release()
				}
			case "create":
				err = f.service.CreateBox(t.Context(), ref)
			case "replace":
				err = f.service.ReplaceBox(t.Context(), ref)
			default:
				err = f.service.RemoveBox(t.Context(), ref, act == "remove home")
			}
			require.Error(t, err)
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, before, after)
			assert.Equal(
				t,
				[]int{stops, removals, creations},
				[]int{f.count(t, "stop"), f.count(t, "rm"), f.count(t, "create")},
			)
			listed, err := f.service.ListBoxes(t.Context())
			require.NoError(t, err)
			assert.Empty(t, listed)
		})
	}
}

func TestBoxImages_AnExistingDefaultBoxKeepsItsNameVolumeAndShape(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.ref()))
	path := filepath.Join(f.state, f.box.name, "args.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var args []string
	require.NoError(t, json.Unmarshal(data, &args))
	i := slices.Index(args, boxImageLabel+"=")
	require.Positive(t, i)
	args = slices.Delete(args, i-1, i+1)
	before, err := json.Marshal(args)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, before, 0o600))
	next := New(nil, nil).(*svc)
	b, err := next.projectBox(f.ref())
	require.NoError(t, err)
	release, err := b.enter(t.Context())
	require.NoError(t, err)
	release()
	require.NoError(t, b.leave(t.Context(), "", false))
	assert.Equal(t, f.box.name, b.name)
	assert.Equal(t, f.box.volume, b.volume)
	assert.Equal(t, f.box.containerID, b.containerID)
	assert.Equal(t, 1, f.count(t, "create"))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	listed, err := next.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(
		t,
		[]BoxState{{ProjectID: 7, ContainerID: b.containerID, Image: config.BoxConfig{}.ImageName()}},
		listed,
	)
}

func TestBoxImages_ForeignVolumeUsersRefuseBeforeAnyRemoval(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.imageRef()))
	f.docker(
		t,
		"create",
		"--name",
		"foreign",
		"--label",
		boxShapeLabel+"=foreign",
		"--mount=type=volume,src="+f.box.volume+",dst=/home",
		"fixture/image",
		"infinity",
	)
	require.ErrorContains(t, f.service.RemoveBox(t.Context(), f.imageRef(), true), "foreign uses the same home files")
	assert.Zero(t, f.count(t, "rm"))
}

func TestBoxImages_AnExplicitDefaultImageHasItsOwnBox(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.ref()))
	ref := f.ref()
	ref.Image = config.BoxConfig{}.ImageName()
	require.NoError(t, f.service.CreateBox(t.Context(), ref))
	b, err := f.service.projectBox(ref)
	require.NoError(t, err)
	assert.NotEqual(t, f.box.name, b.name)
	assert.Equal(t, f.box.volume, b.volume)
	assert.Equal(t, 2, f.count(t, "create"))
}
