package localapi

import (
	"context"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/sessionwire"
)

type configurationCall struct {
	name      string
	appReason string
	call      func(context.Context) error
}

func TestConfigurationService_AppsCannotUseAnyOperatorCall(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	conn := f.appClient(t, "beta")
	for _, call := range operatorSettingCalls(conn) {
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()
			err := call.call(t.Context())
			require.Error(t, err)
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			assert.Equal(t, call.appReason, refusalMessage(t, err))
		})
	}
}

func TestConfigurationService_ATreeTokenCannotUseAnyOperatorCall(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	agents := agentserver.New(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	treeToken, err := agents.Open(17, sessionwire.Tree{})
	require.NoError(t, err)
	t.Cleanup(func() { agents.End(treeToken, context.Canceled) })
	conn := server.client(t, "Bearer "+treeToken)
	for _, call := range operatorSettingCalls(conn) {
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()
			err := call.call(t.Context())
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			assert.Equal(t, "invalid bearer token", refusalMessage(t, err))
		})
	}
}

func TestConfigurationService_UnknownTokensStayUnauthenticated(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	conn := server.client(t, "Bearer "+strings.Repeat("unknown", 8))
	for _, call := range operatorSettingCalls(conn) {
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()
			err := call.call(t.Context())
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			assert.Equal(t, "invalid bearer token", refusalMessage(t, err))
		})
	}
}

func TestConfigurationService_MissingTokensStayUnauthenticated(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	for _, call := range operatorSettingCalls(server.client(t, "")) {
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()
			err := call.call(t.Context())
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		})
	}
}

func operatorSettingCalls(conn *connect.Client) []configurationCall {
	configuration := coagentv1connect.NewConfigurationServiceClient(conn)
	boxes := coagentv1connect.NewDiscoveryServiceClient(conn)
	return []configurationCall{
		{name: "ListProviderModels", appReason: "an app cannot ask a provider", call: func(ctx context.Context) error {
			_, err := configuration.ListProviderModels(ctx, &coagentv1.ListProviderModelsRequest{})
			return err
		}},
		{
			name:      "GetConfiguration",
			appReason: "an app cannot read the configuration",
			call: func(ctx context.Context) error {
				_, err := configuration.GetConfiguration(ctx, &coagentv1.GetConfigurationRequest{})
				return err
			},
		},
		{
			name:      "ChangeConfiguration",
			appReason: "an app cannot change the configuration",
			call: func(ctx context.Context) error {
				_, err := configuration.ChangeConfiguration(ctx, &coagentv1.ChangeConfigurationRequest{
					Change: &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{},
				})
				return err
			},
		},
		{
			name:      "ApplyConfiguration",
			appReason: "an app cannot restart the daemon",
			call: func(ctx context.Context) error {
				_, err := configuration.ApplyConfiguration(ctx, &coagentv1.ApplyConfigurationRequest{})
				return err
			},
		},
		{
			name:      "DiscardConfiguration",
			appReason: "an app cannot change the configuration",
			call: func(ctx context.Context) error {
				_, err := configuration.DiscardConfiguration(ctx, &coagentv1.DiscardConfigurationRequest{})
				return err
			},
		},
		{name: "CreateBox", appReason: "an app cannot create boxes", call: func(ctx context.Context) error {
			_, err := boxes.CreateBox(ctx, &coagentv1.CreateBoxRequest{})
			return err
		}},
		{name: "StopBox", appReason: "an app cannot stop boxes", call: func(ctx context.Context) error {
			_, err := boxes.StopBox(ctx, &coagentv1.StopBoxRequest{})
			return err
		}},
		{name: "RemoveBox", appReason: "an app cannot remove boxes", call: func(ctx context.Context) error {
			_, err := boxes.RemoveBox(ctx, &coagentv1.RemoveBoxRequest{HomeFiles: true})
			return err
		}},
	}
}
