package localapi

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionstore"
)

func (b *apiBackend) OutputFile(
	ctx context.Context,
	id, outputID, offset int64,
	maxBytes int,
) (controllerapi.OutputFileContent, error) {
	if b.outputFile != nil {
		return b.outputFile(ctx, id, outputID, offset, maxBytes)
	}

	return controllerapi.OutputFileContent{}, nil
}

func TestGetOutputFile_Bounds(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	tree := f.webTree(t)
	client := coagentv1connect.NewOutputServiceClient(inProcessClient(t, f, "alpha"))
	for _, test := range []struct {
		req  *coagentv1.GetOutputFileRequest
		want string
	}{
		{req: &coagentv1.GetOutputFileRequest{OutputId: 0, MaxBytes: 1}, want: "output_id must be positive"},
		{req: &coagentv1.GetOutputFileRequest{OutputId: -1, MaxBytes: 1}, want: "output_id must be positive"},
		{req: &coagentv1.GetOutputFileRequest{OutputId: 1, Offset: -1, MaxBytes: 1}, want: "offset must not be negative"},
		{req: &coagentv1.GetOutputFileRequest{OutputId: 1}, want: fmt.Sprintf("max_bytes must be between 1 and %d", controllerapi.MaxOutputFileBytes)},
		{req: &coagentv1.GetOutputFileRequest{OutputId: 1, MaxBytes: -1}, want: fmt.Sprintf("max_bytes must be between 1 and %d", controllerapi.MaxOutputFileBytes)},
		{req: &coagentv1.GetOutputFileRequest{OutputId: 1, MaxBytes: controllerapi.MaxOutputFileBytes + 1}, want: fmt.Sprintf("max_bytes must be between 1 and %d", controllerapi.MaxOutputFileBytes)},
	} {
		req := test.req
		req.SessionId = tree.root
		_, err := client.GetOutputFile(t.Context(), req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, test.want, refusalMessage(t, err))
	}
}

func TestGetOutputFile_ReturnsTheBytesAndTheRemainder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := newAPIFixture(t)
	tree := f.webTree(t)
	root, err := f.store.GetSession(t.Context(), tree.root)
	require.NoError(t, err)
	want := bytes.Repeat([]byte("abcdef"), controllerapi.MaxOutputFileBytes/2)
	file, err := sessionfile.SaveSent(root.ProjectID, root.ID, "report.bin", want)
	require.NoError(t, err)
	_, err = f.store.Commit(t.Context(), sessionstore.Commit{
		SessionID: root.ID,
		Outputs: []sessionstore.Output{{
			Type:       sessionstore.OutputMessage,
			Content:    "file",
			Key:        "tool:file:file:0",
			MessageRef: -1,
			Attributes: map[string]any{sessionstore.OutputAttributeFile: sessionstore.File(file)},
		}},
	})
	require.NoError(t, err)
	rows, err := f.store.ChatOutputs(t.Context(), root.ID, 0, 100)
	require.NoError(t, err)
	row := rows[len(rows)-1]
	f.backend.outputFile = func(ctx context.Context, id, outputID, offset int64, limit int) (controllerapi.OutputFileContent, error) {
		stored, readErr := f.store.OutputFile(ctx, id, outputID)
		if readErr != nil {
			return controllerapi.OutputFileContent{}, readErr
		}

		content, omitted, readErr := sessionfile.ReadSent(root.ProjectID, sessionfile.File(*stored), offset, limit)

		return controllerapi.OutputFileContent{Content: content, OmittedBytes: omitted}, readErr
	}
	client := coagentv1connect.NewOutputServiceClient(inProcessClient(t, f, "alpha"))
	var got []byte
	for offset := int64(0); ; {
		part, readErr := client.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
			SessionId: root.ID,
			OutputId:  row.ID,
			Offset:    offset,
			MaxBytes:  controllerapi.MaxOutputFileBytes,
		})
		require.NoError(t, readErr)
		require.NotEmpty(t, part.GetContent())
		assert.LessOrEqual(t, len(part.GetContent()), controllerapi.MaxOutputFileBytes)
		got = append(got, part.GetContent()...)
		offset += int64(len(part.GetContent()))
		assert.Equal(t, int64(len(want))-offset, part.GetOmittedBytes())
		if part.GetOmittedBytes() == 0 {
			break
		}
	}

	assert.Equal(t, want, got)
	page, err := client.ListOutput(t.Context(), &coagentv1.ListOutputRequest{SessionId: root.ID, Limit: 100})
	require.NoError(t, err)
	require.NotNil(t, page.GetRows()[len(page.GetRows())-1].GetFile())
	assert.Equal(t, file.Path, page.GetRows()[len(page.GetRows())-1].GetFile().GetPath())
}
