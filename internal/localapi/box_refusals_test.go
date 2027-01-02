package localapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	"github.com/pilat/coagent/internal/sessionstore"
)

type boxRefusalStore struct {
	managercontrol.Store
	projects []sessionstore.ProjectRow
}

type boxRefusalEnvironment struct {
	environment.Service
	failure error
}

type boxRefusalBackend struct {
	managercontrol.Backend
	failure error
}

func TestBoxCalls_ReturnOnlyAMaskedReason(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("registered", 3)
	for _, test := range []struct {
		name, reason, want string
	}{
		{name: "registered value", reason: "Docker refused " + value, want: "Docker refused [REDACTED]"},
		{
			name: "late replacement", reason: "the old box is removed, but the new one could not be made: " + value,
			want: "the old box is removed, but the new one could not be made: [REDACTED]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			client := boxRefusalClient(t, test.reason, value, true)
			assert.Contains(t, test.reason, value, "positive control: Docker's stderr holds the registered value")
			for name, call := range refusedBoxCalls(t, client) {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					err := call()
					require.Error(t, err)
					assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
					assert.Equal(t, test.want, refusalMessage(t, err))
					assert.NotContains(t, err.Error(), value)
				})
			}
		})
	}
}

func TestBoxCalls_AnUnregisteredFolderDoesNotRepeatItsPath(t *testing.T) {
	t.Parallel()
	client := boxRefusalClient(t, "", "", false)
	for name, call := range refusedBoxCalls(t, client) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := call()
			require.Error(t, err)
			assert.Equal(t, "no project at this folder", refusalMessage(t, err))
		})
	}
}

func (s *boxRefusalStore) ListProjects(context.Context) ([]sessionstore.ProjectRow, error) {
	return s.projects, nil
}

func (e *boxRefusalEnvironment) CreateBox(context.Context, environment.BoxRef) error {
	return e.failure
}

func (b *boxRefusalBackend) ReplaceBox(context.Context, int64, string) error {
	return b.failure
}

func (b *boxRefusalBackend) StopBox(context.Context, int64, string) error {
	return b.failure
}

func (b *boxRefusalBackend) RemoveBox(context.Context, int64, string, bool) error {
	return b.failure
}

func boxRefusalClient(
	t *testing.T,
	reason, value string,
	registered bool,
) coagentv1connect.DiscoveryServiceClient {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	secrets := filepath.Join(dir, "secrets")
	require.NoError(t, os.WriteFile(path, []byte("box:\n  image: team/box\n"), 0o600))
	applier := configapply.New(configops.New(path, secrets), []string{value}, nil)
	store := &boxRefusalStore{}
	if registered {
		store.projects = []sessionstore.ProjectRow{{ID: 7, WorkDir: "/project"}}
	}
	failure := errors.New(reason)
	factory := managercontrol.New(
		&boxRefusalBackend{failure: failure}, store, nil, nil,
		&boxRefusalEnvironment{failure: failure}, nil, nil, applier, nil,
	)
	transport, err := NewInProcess(t.Context(), factory).Transport("operator")
	require.NoError(t, err)
	return coagentv1connect.NewDiscoveryServiceClient(connect.NewClient(transport))
}

func refusedBoxCalls(t *testing.T, client coagentv1connect.DiscoveryServiceClient) map[string]func() error {
	t.Helper()
	return map[string]func() error{
		"create": func() error {
			_, err := client.CreateBox(t.Context(), &coagentv1.CreateBoxRequest{WorkDir: "/project"})
			return err
		},
		"replace": func() error {
			_, err := client.CreateBox(t.Context(), &coagentv1.CreateBoxRequest{WorkDir: "/project", Replace: true})
			return err
		},
		"stop": func() error {
			_, err := client.StopBox(t.Context(), &coagentv1.StopBoxRequest{WorkDir: "/project"})
			return err
		},
		"remove": func() error {
			_, err := client.RemoveBox(t.Context(), &coagentv1.RemoveBoxRequest{WorkDir: "/project"})
			return err
		},
	}
}
