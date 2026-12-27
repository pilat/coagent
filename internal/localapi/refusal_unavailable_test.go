package localapi

import (
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestRefusal_UnavailableKeepsItsText(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("read output file: %w", controllerapi.ErrUnavailable)
	refused := refusal(t.Context(), err)
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(refused))
	var remote *connect.Error
	if assert.ErrorAs(t, refused, &remote) {
		assert.Equal(t, err.Error(), remote.Message())
	}
}
