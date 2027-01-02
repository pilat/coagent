package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/logger"
)

func TestListBoxes_ReportsTheBoxesOfThisHomeAndTouchesNothing(t *testing.T) {
	f := newBoxFixture(t)
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, boxes, "a project without a run has no box")
	calls := f.calls(t, "ps")
	assert.Equal(t, []string{
		"ps", "--all", "--no-trunc", "--filter", boxHomeFilter(f.box.home), "--format", boxListing,
	}, calls[len(calls)-1])

	f.enter(t)
	other := f.box.home + "-other"
	seedBoxForCleanup(t, f, volumeName(other, 8), f.folder, other)
	seedBoxForCleanup(t, f, "made-by-hand-7", f.folder, f.box.home)
	running := BoxState{
		ProjectID:   7,
		ContainerID: f.box.containerID,
		Image:       config.BoxConfig{}.ImageName(),
		Running:     true,
	}
	boxes, err = f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{running}, boxes)

	require.NoError(t, f.box.leave(t.Context(), "", false))
	before := f.calls(t, "ps")
	starts, stops, creates := f.count(t, "start"), f.count(t, "stop"), f.count(t, "create")
	stopped := running
	stopped.Running = false
	boxes, err = f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{stopped}, boxes)
	assert.Len(t, f.calls(t, "ps"), len(before)+1)
	assert.Equal(t, []int{starts, stops, creates},
		[]int{f.count(t, "start"), f.count(t, "stop"), f.count(t, "create")})
	for _, state := range []string{"created", "paused", "restarting", "removing", "dead", "unrecognized"} {
		require.NoError(t, os.WriteFile(filepath.Join(f.state, f.box.name, "state"), []byte(state), 0o600))
		boxes, err = f.service.ListBoxes(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []BoxState{stopped}, boxes, state)
	}
}

func TestListBoxes_SaysWhyDockerDidNotAnswer(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.state, "fail-ps"), []byte("no daemon at the socket"), 0o600))
	_, err := f.service.ListBoxes(t.Context())
	require.ErrorContains(t, err, "no daemon at the socket")
}

func TestListBoxes_MasksDockerErrors(t *testing.T) {
	f := newBoxFixture(t)
	value := strings.Repeat("listing-example-", 4)
	logger.SetRedactedValues([]string{value})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	f.marker(t, "fail-ps", "listing refused "+value+" while connecting")
	_, err := f.service.ListBoxes(t.Context())
	require.Error(t, err)
	require.ErrorContains(t, err, "listing refused [REDACTED] while connecting")
	assert.NotContains(t, err.Error(), value)
}

func TestListBoxes_RejectsMalformedListing(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	for _, test := range []struct {
		name  string
		state string
	}{
		{name: "missing state", state: ""},
		{name: "blank state", state: "\t"},
		{name: "missing image", state: "running\n"},
		{name: "blank image", state: "running \t\nforeign stopped"},
		{name: "missing name after a valid row", state: "running image:good\n"},
		{name: "malformed foreign row", state: "running image:good\nforeign"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f.marker(t, filepath.Join(f.box.name, "state"), test.state)
			boxes, err := f.service.ListBoxes(t.Context())
			assert.Nil(t, boxes)
			require.EqualError(t, err, "docker returned an invalid box listing")
		})
	}
}
