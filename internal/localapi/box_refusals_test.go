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
	current := strings.Repeat("current", 4)
	startup := strings.Repeat("startup", 4)
	for _, test := range []struct {
		name, reason, want string
		unreadable         bool
	}{
		{name: "current secrets", reason: "Docker refused " + current + " and " + startup, want: "Docker refused [REDACTED] and [REDACTED]"},
		{
			name: "unreadable files", reason: "Docker refused " + current + " and " + startup,
			want: "the reason cannot be shown because the configuration or secrets file cannot be read; check them on the server", unreadable: true,
		},
		{
			name: "late replacement", reason: "the old box is removed, but the new one could not be made: " + current,
			want: "the old box is removed, but the new one could not be made: [REDACTED]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			client := boxRefusalClient(t, test.reason, startup, current, test.unreadable, true)
			assert.Contains(t, test.reason, current, "positive control: Docker's stderr holds the current value")
			for name, call := range refusedBoxCalls(t, client) {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					err := call()
					require.Error(t, err)
					assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
					assert.Equal(t, test.want, refusalMessage(t, err))
					assert.NotContains(t, err.Error(), current)
					assert.NotContains(t, err.Error(), startup)
				})
			}
		})
	}
}

func TestBoxCalls_AnUnregisteredFolderDoesNotRepeatItsPath(t *testing.T) {
	t.Parallel()
	client := boxRefusalClient(t, "", "", "", false, false)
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

func (e *boxRefusalEnvironment) CreateBox(context.Context, int64, string) error {
	return e.failure
}

func (b *boxRefusalBackend) ReplaceBox(context.Context, int64) error {
	return b.failure
}

func (b *boxRefusalBackend) RemoveBox(context.Context, int64, bool) error {
	return b.failure
}

func boxRefusalClient(
	t *testing.T,
	reason, startup, current string,
	unreadable, registered bool,
) coagentv1connect.DiscoveryServiceClient {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	secrets := filepath.Join(dir, "secrets")
	require.NoError(t, os.WriteFile(path, []byte("box:\n  image: team/box\n"), 0o600))
	applier := configapply.New(configops.New(path, secrets), []string{startup}, nil)
	require.NoError(t, os.WriteFile(secrets, []byte("CURRENT="+current+"\n"), 0o600))
	if unreadable {
		require.NoError(t, os.Rename(path, path+".kept"))
		require.NoError(t, os.Rename(secrets, secrets+".kept"))
		require.NoError(t, os.Mkdir(path, 0o700))
		require.NoError(t, os.Mkdir(secrets, 0o700))
	}
	store := &boxRefusalStore{}
	if registered {
		store.projects = []sessionstore.ProjectRow{{ID: 7, WorkDir: "/project"}}
	}
	failure := errors.New(reason)
	factory := managercontrol.New(
		&boxRefusalBackend{failure: failure}, store,
		&boxRefusalEnvironment{failure: failure}, nil, nil, applier,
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
		"remove": func() error {
			_, err := client.RemoveBox(t.Context(), &coagentv1.RemoveBoxRequest{WorkDir: "/project"})
			return err
		},
	}
}
