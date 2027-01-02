package localapi

import (
	"context"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
)

type imageBoxCall struct {
	act       string
	projectID int64
	workDir   string
	image     string
	withHome  bool
}

type imageBoxEnvironment struct {
	environment.Service
	calls     []imageBoxCall
	projectID int64
}

type imageBoxBackend struct {
	managercontrol.Backend
	calls []imageBoxCall
}

func TestBoxCalls_CarryTheImage(t *testing.T) {
	f := newAPIFixture(t)
	workDir := t.TempDir()
	projectID, err := f.store.GetOrCreateProject(t.Context(), workDir)
	require.NoError(t, err)
	e := &imageBoxEnvironment{projectID: projectID}
	b := &imageBoxBackend{Backend: f.backend}
	discovery := managerdiscovery.New(f.store, e, nil)
	dir := t.TempDir()
	applier := configapply.New(
		configops.New(filepath.Join(dir, "config.yaml"), filepath.Join(dir, "secrets")),
		nil,
		nil,
	)
	factory := managercontrol.New(b, f.store, nil, nil, e, discovery, nil, applier, nil)
	transport, err := NewInProcess(t.Context(), factory).Transport("operator")
	require.NoError(t, err)
	client := coagentv1connect.NewDiscoveryServiceClient(connect.NewClient(transport))
	const image = "docker.io/library/node:22"
	for _, replace := range []bool{false, true} {
		_, err = client.CreateBox(
			t.Context(),
			&coagentv1.CreateBoxRequest{WorkDir: workDir, ForImage: image, Replace: replace},
		)
		require.NoError(t, err)
	}
	_, err = client.StopBox(t.Context(), &coagentv1.StopBoxRequest{WorkDir: workDir, ForImage: image})
	require.NoError(t, err)
	_, err = client.RemoveBox(
		t.Context(),
		&coagentv1.RemoveBoxRequest{WorkDir: workDir, ForImage: image, HomeFiles: true},
	)
	require.NoError(t, err)
	assert.Equal(t, []imageBoxCall{{act: "create", projectID: projectID, workDir: workDir, image: image}}, e.calls)
	assert.Equal(t, []imageBoxCall{
		{act: "replace", projectID: projectID, image: image},
		{act: "stop", projectID: projectID, image: image},
		{act: "remove", projectID: projectID, image: image, withHome: true},
	}, b.calls)
	listed, err := client.ListBoxes(t.Context(), &coagentv1.ListBoxesRequest{})
	require.NoError(t, err)
	require.Len(t, listed.GetBoxes(), 1)
	assert.Equal(t, workDir, listed.GetBoxes()[0].GetWorkDir())
	assert.Equal(t, image, listed.GetBoxes()[0].GetForImage())
	for _, act := range []string{"create", "replace", "stop", "remove"} {
		t.Run(act, func(t *testing.T) {
			require.ErrorContains(t, refusedImageCall(t, client, act, workDir), "must not start with '-'")
		})
	}
	assert.Len(t, e.calls, 1)
	assert.Len(t, b.calls, 3)
}

func refusedImageCall(t *testing.T, client coagentv1connect.DiscoveryServiceClient, act, workDir string) error {
	t.Helper()
	switch act {
	case "stop":
		_, err := client.StopBox(
			t.Context(), &coagentv1.StopBoxRequest{WorkDir: workDir, ForImage: "--privileged"},
		)
		return err
	case "remove":
		_, err := client.RemoveBox(
			t.Context(), &coagentv1.RemoveBoxRequest{WorkDir: workDir, ForImage: "--privileged"},
		)
		return err
	default:
		_, err := client.CreateBox(t.Context(), &coagentv1.CreateBoxRequest{
			WorkDir: workDir, ForImage: "--privileged", Replace: act == "replace",
		})
		return err
	}
}

func (e *imageBoxEnvironment) CreateBox(_ context.Context, ref environment.BoxRef) error {
	e.calls = append(
		e.calls,
		imageBoxCall{act: "create", projectID: ref.ProjectID, workDir: ref.WorkDir, image: ref.Image},
	)
	return nil
}

func (e *imageBoxEnvironment) ListBoxes(context.Context) ([]environment.BoxState, error) {
	return []environment.BoxState{
		{ProjectID: e.projectID, ForImage: "docker.io/library/node:22", Image: "docker.io/library/node:22"},
	}, nil
}

func (b *imageBoxBackend) ReplaceBox(_ context.Context, projectID int64, image string) error {
	b.calls = append(b.calls, imageBoxCall{act: "replace", projectID: projectID, image: image})
	return nil
}

func (b *imageBoxBackend) StopBox(_ context.Context, projectID int64, image string) error {
	b.calls = append(b.calls, imageBoxCall{act: "stop", projectID: projectID, image: image})
	return nil
}

func (b *imageBoxBackend) RemoveBox(_ context.Context, projectID int64, image string, withHome bool) error {
	b.calls = append(b.calls, imageBoxCall{act: "remove", projectID: projectID, image: image, withHome: withHome})
	return nil
}
