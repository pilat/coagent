package localapi

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/controllerapi"
)

type configurationStub struct {
	*discoveryStub
	current    *controllerapi.ConfigurationInfo
	failure    error
	revision   string
	change     controllerapi.ConfigurationChange
	applied    string
	discarded  string
	boxWorkDir string
	replace    bool
	homeFiles  bool
	provider   controllerapi.ProviderInfo
}

func TestConfigurationService_MapsEveryFieldAndDifference(t *testing.T) {
	t.Parallel()
	saved := &controllerapi.ConfigurationSettings{
		DefaultBoxImage: "team/box:new",
		BoxSecrets:      []controllerapi.SecretInfo{{Name: "FORGE", Hosts: []string{"new.example.com"}}},
		BoxSSHNames:     []string{"build", "nas"},
	}
	inUse := &controllerapi.ConfigurationSettings{
		DefaultBoxImage: "team/box:old",
		BoxSecrets:      []controllerapi.SecretInfo{{Name: "FORGE", Hosts: []string{"old.example.com"}}},
	}
	stub := &configurationStub{current: &controllerapi.ConfigurationInfo{
		Revision:       "read-revision",
		Saved:          saved,
		Problem:        "masked problem",
		InUse:          inUse,
		RestartPending: true,
		RolledBack:     true,
		SecretNames:    []string{"FORGE", "MONITOR"},
		SSHNames: []controllerapi.SSHNameInfo{
			{Name: "gate", Problem: "no such settings"},
			{Name: "nas", User: "deploy", Port: "2222"},
		},
		Refused: []controllerapi.ConfigurationDifference{
			{Kind: controllerapi.DifferenceOther, Change: controllerapi.DifferenceChanged},
		},
	}}
	want := &coagentv1.GetConfigurationResponse{
		Revision:       "read-revision",
		Problem:        "masked problem",
		RestartPending: true,
		RolledBack:     true,
		Saved: &coagentv1.Configuration{
			DefaultBoxImage: "team/box:new",
			BoxSecrets:      []*coagentv1.Secret{{Name: "FORGE", Hosts: []string{"new.example.com"}}},
			BoxSshNames:     []string{"build", "nas"},
		},
		InUse: &coagentv1.Configuration{
			DefaultBoxImage: "team/box:old",
			BoxSecrets:      []*coagentv1.Secret{{Name: "FORGE", Hosts: []string{"old.example.com"}}},
		},
		SecretNames: []string{"FORGE", "MONITOR"},
		SshNames: []*coagentv1.SSHName{
			{Name: "gate", Problem: "no such settings"},
			{Name: "nas", User: "deploy", Port: "2222"},
		},
		Refused: []*coagentv1.ConfigurationDifference{
			{
				Kind:   coagentv1.ConfigurationDifference_KIND_OTHER,
				Change: coagentv1.ConfigurationDifference_CHANGE_CHANGED,
			},
		},
	}
	kinds := []struct {
		source string
		wire   coagentv1.ConfigurationDifference_Kind
	}{
		{source: configapply.KindBoxImage, wire: coagentv1.ConfigurationDifference_KIND_DEFAULT_BOX_IMAGE},
		{source: configapply.KindBoxSecret, wire: coagentv1.ConfigurationDifference_KIND_BOX_SECRET},
		{source: configapply.KindBoxSSHName, wire: coagentv1.ConfigurationDifference_KIND_BOX_SSH_NAME},
		{source: configapply.KindOther, wire: coagentv1.ConfigurationDifference_KIND_OTHER},
		{source: configapply.KindProvider, wire: coagentv1.ConfigurationDifference_KIND_PROVIDER},
		{source: configapply.KindModel, wire: coagentv1.ConfigurationDifference_KIND_MODEL},
		{source: configapply.KindDefaultModel, wire: coagentv1.ConfigurationDifference_KIND_DEFAULT_MODEL},
	}
	changes := []struct {
		source string
		wire   coagentv1.ConfigurationDifference_Change
	}{
		{source: configapply.Added, wire: coagentv1.ConfigurationDifference_CHANGE_ADDED},
		{source: configapply.Changed, wire: coagentv1.ConfigurationDifference_CHANGE_CHANGED},
		{source: configapply.Removed, wire: coagentv1.ConfigurationDifference_CHANGE_REMOVED},
	}
	for _, kind := range kinds {
		for _, change := range changes {
			stub.current.Pending = append(stub.current.Pending, controllerapi.ConfigurationDifference{
				Kind: controllerapi.DifferenceKind(
					kind.source,
				),
				Name:   "FORGE",
				Change: controllerapi.DifferenceChange(change.source),
			})
			want.Pending = append(
				want.Pending,
				&coagentv1.ConfigurationDifference{Kind: kind.wire, Name: "FORGE", Change: change.wire},
			)
		}
	}
	got, err := configurationClient(t, stub).GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, got), "want %v; got %v", want, got)
}

func TestConfigurationService_KeepsAbsentViewsAbsent(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		saved, inUse *controllerapi.ConfigurationSettings
	}{
		{name: "both absent"},
		{name: "saved absent", inUse: &controllerapi.ConfigurationSettings{DefaultBoxImage: "in-use"}},
		{name: "in use absent", saved: &controllerapi.ConfigurationSettings{DefaultBoxImage: "saved"}},
		{name: "empty views present", saved: &controllerapi.ConfigurationSettings{}, inUse: &controllerapi.ConfigurationSettings{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stub := &configurationStub{current: &controllerapi.ConfigurationInfo{Saved: test.saved, InUse: test.inUse}}
			got, err := configurationClient(t, stub).GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
			require.NoError(t, err)
			assert.Equal(t, test.saved == nil, got.Saved == nil)
			assert.Equal(t, test.inUse == nil, got.InUse == nil)
		})
	}
}

func TestConfigurationService_ForwardsTypedChangesAndRevisions(t *testing.T) {
	t.Parallel()
	stub := &configurationStub{}
	client := configurationClient(t, stub)
	image := "team/box:new"
	empty := ""
	for _, test := range []struct {
		name string
		req  *coagentv1.ChangeConfigurationRequest
		want controllerapi.ConfigurationChange
	}{
		{
			name: "image",
			req: &coagentv1.ChangeConfigurationRequest{
				Change: &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{DefaultBoxImage: image},
			},
			want: controllerapi.ConfigurationChange{DefaultBoxImage: &image},
		},
		{
			name: "default image",
			req: &coagentv1.ChangeConfigurationRequest{
				Change: &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{},
			},
			want: controllerapi.ConfigurationChange{DefaultBoxImage: &empty},
		},
		{
			name: "put secret",
			req: &coagentv1.ChangeConfigurationRequest{
				Change: &coagentv1.ChangeConfigurationRequest_PutBoxSecret{
					PutBoxSecret: &coagentv1.Secret{Name: "FORGE", Hosts: []string{"api.example.com", "new.example.com"}},
				},
			},
			want: controllerapi.ConfigurationChange{
				PutBoxSecret: &controllerapi.SecretInfo{Name: "FORGE", Hosts: []string{"api.example.com", "new.example.com"}},
			},
		},
		{
			name: "remove secret",
			req: &coagentv1.ChangeConfigurationRequest{
				Change: &coagentv1.ChangeConfigurationRequest_RemoveBoxSecret{RemoveBoxSecret: "FORGE"},
			},
			want: controllerapi.ConfigurationChange{RemoveBoxSecret: "FORGE"},
		},
		{
			name: "add SSH name",
			req:  &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_AddBoxSshName{AddBoxSshName: "nas"}},
			want: controllerapi.ConfigurationChange{AddBoxSSHName: "nas"},
		},
		{
			name: "remove SSH name",
			req:  &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_RemoveBoxSshName{RemoveBoxSshName: "nas"}},
			want: controllerapi.ConfigurationChange{RemoveBoxSSHName: "nas"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.req.Revision = "opened-revision"
			got, err := client.ChangeConfiguration(t.Context(), test.req)
			require.NoError(t, err)
			assert.Equal(t, "opened-revision", stub.revision)
			assert.Equal(t, test.want, stub.change)
			assert.Equal(t, "written-revision", got.GetRevision())
		})
	}
	_, err := client.ApplyConfiguration(t.Context(), &coagentv1.ApplyConfigurationRequest{Revision: "apply-revision"})
	require.NoError(t, err)
	assert.Equal(t, "apply-revision", stub.applied)
	got, err := client.DiscardConfiguration(
		t.Context(),
		&coagentv1.DiscardConfigurationRequest{Revision: "discard-revision"},
	)
	require.NoError(t, err)
	assert.Equal(t, "discard-revision", stub.discarded)
	assert.Equal(t, "restored-revision", got.GetRevision())
}

func TestConfigurationService_ForwardsBoxFields(t *testing.T) {
	t.Parallel()
	stub := &configurationStub{}
	client := coagentv1connect.NewDiscoveryServiceClient(configurationConnection(t, stub))
	workDir := t.TempDir()
	for _, replace := range []bool{false, true} {
		_, err := client.CreateBox(t.Context(), &coagentv1.CreateBoxRequest{WorkDir: workDir, Replace: replace})
		require.NoError(t, err)
		assert.Equal(t, workDir, stub.boxWorkDir)
		assert.Equal(t, replace, stub.replace)
	}
	for _, homeFiles := range []bool{false, true} {
		_, err := client.RemoveBox(t.Context(), &coagentv1.RemoveBoxRequest{WorkDir: workDir, HomeFiles: homeFiles})
		require.NoError(t, err)
		assert.Equal(t, workDir, stub.boxWorkDir)
		assert.Equal(t, homeFiles, stub.homeFiles)
	}
}

func (s *configurationStub) Configuration(context.Context) (*controllerapi.ConfigurationInfo, error) {
	return s.current, s.failure
}

func (s *configurationStub) ListProviderModels(
	_ context.Context,
	provider controllerapi.ProviderInfo,
) ([]string, error) {
	s.provider = provider
	return []string{"one", "two"}, s.failure
}

func (s *configurationStub) ChangeConfiguration(
	_ context.Context,
	revision string,
	change controllerapi.ConfigurationChange,
) (string, error) {
	s.revision = revision
	s.change = change
	return "written-revision", s.failure
}

func (s *configurationStub) ApplyConfiguration(_ context.Context, revision string) error {
	s.applied = revision
	return s.failure
}

func (s *configurationStub) DiscardConfiguration(_ context.Context, revision string) (string, error) {
	s.discarded = revision
	return "restored-revision", s.failure
}

func (s *configurationStub) CreateBox(_ context.Context, workDir, _ string, replace bool) error {
	s.boxWorkDir = workDir
	s.replace = replace
	return s.failure
}

func (s *configurationStub) RemoveBox(_ context.Context, workDir, _ string, homeFiles bool) error {
	s.boxWorkDir = workDir
	s.homeFiles = homeFiles
	return s.failure
}

func configurationConnection(t *testing.T, stub *configurationStub) *connect.Client {
	t.Helper()
	stub.discoveryStub = &discoveryStub{}
	transport, err := NewInProcess(t.Context(), apiStubFactory{control: stub}).Transport("operator")
	require.NoError(t, err)
	return connect.NewClient(transport)
}

func configurationClient(t *testing.T, stub *configurationStub) coagentv1connect.ConfigurationServiceClient {
	t.Helper()
	return coagentv1connect.NewConfigurationServiceClient(configurationConnection(t, stub))
}
