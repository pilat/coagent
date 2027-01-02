//go:build integration && linux

package environment

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestBoxEngine_ListsABoxWhileItRunsAndAfterItStopped(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	listed := BoxState{
		ProjectID:   7,
		ContainerID: f.box.containerID,
		Image:       config.BoxConfig{}.ImageName(),
		Running:     true,
	}
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{listed}, boxes)

	a.Kill()
	engineDone(t, a)
	listed.Running = false
	boxes, err = f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{listed}, boxes)
}
