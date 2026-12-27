package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestMaxModelRequest_HoldsTheLargestTurn(t *testing.T) {
	request := llmwire.Request{
		Model:  "test-model",
		System: strings.Repeat("s", 1<<20),
		Messages: []llmwire.Message{{
			Role:    llmwire.RoleUser,
			Content: strings.Repeat("text", 2_000_000),
		}},
	}
	data, err := json.Marshal(request)
	require.NoError(t, err)
	wire := &agentv1.ChatRequest{
		SessionId: 1,
		Request:   data,
		Images:    [][]byte{make([]byte, imageBytesHighWater*3/4)},
	}
	require.LessOrEqual(t, proto.Size(wire), llmwire.MaxModelRequestBytes,
		"the image high-water mark, a two-million-token context, and prompt must fit together")
}
