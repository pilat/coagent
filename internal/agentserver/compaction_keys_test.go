package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCommit_CompactionKeysAcceptOnlyLoopPhases(t *testing.T) {
	store, _, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	for _, phase := range []string{"deferred", "started", "succeeded", "parked", "nothing", "failed", "signal", "sent", "unknown"} {
		t.Run(phase, func(t *testing.T) {
			key := "input:7:compact:" + phase
			result, err := client.Commit(t.Context(), sessionwire.Commit{
				SessionID: root,
				Outputs: []sessionwire.Output{{
					Type:       sessionwire.OutputMessage,
					Content:    phase,
					Key:        key,
					MessageRef: -1,
				}},
			})
			if phase == "signal" || phase == "sent" || phase == "unknown" {
				require.Error(t, err)
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.Len(t, result.Outputs, 1)
			assert.Equal(t, phase, result.Outputs[0].Content)
		})
	}
}
