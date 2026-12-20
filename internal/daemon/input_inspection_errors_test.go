package daemon

import (
	"errors"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/sessionfile"
)

func TestInputFiles_InspectionFailureKeepsTheSamePrefixForEveryClient(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	file, err := sessionfile.SaveInput(h.projectID, root, "input.txt", []byte("input"))
	require.NoError(t, err)
	h.mgr.environments = refusedReadEnvironment{
		Service: h.mgr.environments,
		cause:   errors.New("inspection agent cannot start"),
	}
	for _, app := range []bool{false, true} {
		client := baselineSessionClient(t, h)
		prefix := "send resolved session message: persist session input: "
		if app {
			client = operatorReadAppClient(t, h)
			prefix = "send app message: "
		}
		_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
			SessionId:      root,
			Text:           "review",
			FilePaths:      []string{file.Path},
			IdempotencyKey: "inspection-failure",
		})
		require.Error(t, err)
		refused, ok := errors.AsType[*connect.Error](err)
		require.True(t, ok)
		assert.Equal(
			t,
			prefix+"inspect input files: start the session's agent: inspection agent cannot start",
			refused.Message(),
		)
	}
}
