package localapi

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestConfigurationService_UsesDistinctRefusalCodesAndOnlyTheReason(t *testing.T) {
	t.Parallel()
	stub := &configurationStub{}
	client := configurationClient(t, stub)
	_, err := client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Equal(t, "change is required", refusalMessage(t, err))
	for _, test := range []struct {
		name    string
		failure error
		code    connect.Code
	}{
		{name: "unreadable", failure: fmt.Errorf("%w: permission denied", controllerapi.ErrConfigurationUnreadable), code: connect.CodeUnavailable},
		{name: "stale", failure: fmt.Errorf("%w: read again", controllerapi.ErrConfigurationChanged), code: connect.CodeAborted},
		{name: "ordinary refusal", failure: errors.New("name is not available; choose another"), code: connect.CodeFailedPrecondition},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub.failure = test.failure
			for _, call := range []func() error{
				func() error {
					_, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
					return err
				},
				func() error {
					_, err := client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{Change: &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{}})
					return err
				},
				func() error {
					_, err := client.ApplyConfiguration(t.Context(), &coagentv1.ApplyConfigurationRequest{})
					return err
				},
				func() error {
					_, err := client.DiscardConfiguration(t.Context(), &coagentv1.DiscardConfigurationRequest{})
					return err
				},
			} {
				err := call()
				assert.Equal(t, test.code, connect.CodeOf(err))
				assert.Equal(t, test.failure.Error(), refusalMessage(t, err))
			}
		})
	}
}
