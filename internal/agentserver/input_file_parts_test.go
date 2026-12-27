package agentserver

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func TestSaveInputFile_SendsItsPartsInOrder(t *testing.T) {
	for _, test := range []struct {
		name  string
		size  int
		parts int
	}{
		{
			name:  "empty",
			parts: 1,
		},
		{
			name:  "one full part",
			size:  filePartBytes,
			parts: 1,
		},
		{
			name:  "two and a half parts",
			size:  5 * filePartBytes / 2,
			parts: 3,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, client, _, ctx := controlFixture(t)
			content := bytes.Repeat([]byte("u"), test.size)
			received := make([]byte, 0, len(content))
			served := serveReadAnswers(
				ctx,
				t,
				client,
				test.parts,
				func(index int, message *agentv1.AttachResponse) *agentv1.AnswerRequest {
					part := message.GetPutFile()
					assert.EqualValues(t, 13, part.GetSessionId())
					assert.Equal(t, "upload.txt", part.GetName())
					assert.EqualValues(t, len(received), part.GetOffset())
					assert.LessOrEqual(t, len(part.GetContent()), filePartBytes)
					if index == 0 {
						assert.Empty(t, part.GetPath())
					} else {
						assert.Equal(t, "/input-files/kept/upload.txt", part.GetPath())
					}
					received = append(received, part.GetContent()...)
					return &agentv1.AnswerRequest{Path: "/input-files/kept/upload.txt"}
				},
			)
			path, err := server.SaveInputFile(ctx, 1, 13, "upload.txt", content)
			require.NoError(t, err)
			require.NoError(t, <-served)
			assert.Equal(t, "/input-files/kept/upload.txt", path)
			assert.Equal(t, content, received)
		})
	}
}
