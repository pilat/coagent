package localapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestGetOutputFile_AuthorizedAsListOutputAcrossLifecycle(t *testing.T) {
	t.Parallel()

	for _, app := range []bool{false, true} {
		t.Run(map[bool]string{false: "operator", true: "app"}[app], func(t *testing.T) {
			t.Parallel()

			f := newAPIFixture(t)
			tree := f.webTree(t)
			killed := f.webTree(t)
			_, err := f.store.MarkSessionKilledWithOutput(t.Context(), killed.root, 0)
			require.NoError(t, err)
			replaced := f.webTree(t)
			_, _, err = f.store.ReplaceRoot(t.Context(), replaced.root, "replacement", replaced.dir)
			require.NoError(t, err)
			conn := inProcessClient(t, f, "alpha")
			if app {
				conn = f.appClient(t, "beta", tree.dir, killed.dir, replaced.dir)
			}

			client := coagentv1connect.NewOutputServiceClient(conn)
			var requested []int64
			f.backend.outputFile = func(_ context.Context, id, _, _ int64, _ int) (controllerapi.OutputFileContent, error) {
				requested = append(requested, id)

				return controllerapi.OutputFileContent{}, nil
			}

			for _, id := range []int64{tree.root, killed.root, replaced.root, tree.child, unknownID} {
				_, listErr := client.ListOutput(t.Context(), &coagentv1.ListOutputRequest{SessionId: id, Limit: 10})
				_, fileErr := client.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
					SessionId: id, OutputId: 1, MaxBytes: 1,
				})
				assert.Equal(t, listErr == nil, fileErr == nil, "session %d", id)
				if listErr != nil {
					assert.Equal(t, refusalMessage(t, listErr), refusalMessage(t, fileErr))
				}
			}

			assert.Equal(t, []int64{tree.root, killed.root, replaced.root}, requested)
		})
	}
}
