package daemon

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestOutputFile_APIRefusalText(t *testing.T) {
	for _, kind := range []string{"missing row", "no file", "changed", "missing copy", "offset"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			h := newHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("fourteen bytes"))
			require.NoError(t, err)
			output := sessionstore.Output{
				Type:       sessionstore.OutputMessage,
				Content:    "file",
				Key:        "tool:send:file:0",
				MessageRef: -1,
				Attributes: map[string]any{sessionstore.OutputAttributeFile: sessionstore.File(file)},
			}
			if kind == "no file" {
				output.Attributes = nil
			}
			_, err = h.store.Commit(h.ctx, sessionstore.Commit{
				SessionID: root,
				Outputs:   []sessionstore.Output{output},
			})
			require.NoError(t, err)
			rowID := h.outbox(root)[0].ID
			var offset int64
			var want string
			switch kind {
			case "missing row":
				rowID++
				want = fmt.Sprintf("read output file: output %d has no file", rowID)
			case "no file":
				want = fmt.Sprintf("read output file: output %d has no file", rowID)
			case "changed":
				require.NoError(t, os.WriteFile(file.Path, []byte("short"), 0o600))
				want = fmt.Sprintf("read output file: the sent file of output %d has changed on disk", rowID)
			case "missing copy":
				require.NoError(t, os.Rename(file.Path, file.Path+".kept"))
				want = fmt.Sprintf("read output file: the sent file of output %d is no longer on disk", rowID)
			case "offset":
				offset = file.Size + 1
				want = fmt.Sprintf("read output file: output %d: offset exceeds sent file size 14", rowID)
			}
			transport, err := localapi.NewInProcess(t.Context(), newTestController(h.mgr)).Transport("alpha")
			require.NoError(t, err)
			client := coagentv1connect.NewOutputServiceClient(connect.NewClient(transport))
			_, err = client.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
				SessionId: root,
				OutputId:  rowID,
				Offset:    offset,
				MaxBytes:  100,
			})
			require.Error(t, err)
			refused, ok := errors.AsType[*connect.Error](err)
			require.True(t, ok)
			assert.Equal(t, want, refused.Message())
		})
	}
}
