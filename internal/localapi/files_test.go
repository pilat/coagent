package localapi

import (
	"bytes"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestUploadFile_PassesNameAndBytes(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	client := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	content := []byte{0, 1, 0xff, 2}

	response, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id, Name: "отчёт за май.pdf", Content: content,
	})

	require.NoError(t, err)
	assert.Equal(t, "/uploaded/отчёт за май.pdf", response.GetPath())

	for _, test := range []struct {
		request *coagentv1.UploadFileRequest
		want    string
	}{
		{
			request: &coagentv1.UploadFileRequest{SessionId: 0, Name: "file", Content: content},
			want:    "session_id must be positive",
		},
		{
			request: &coagentv1.UploadFileRequest{SessionId: -1, Name: "file", Content: content},
			want:    "session_id must be positive",
		},
		{
			request: &coagentv1.UploadFileRequest{SessionId: id, Name: "file"},
			want:    "content must not be empty",
		},
	} {
		_, err := client.UploadFile(t.Context(), test.request)

		require.Error(t, err)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, test.want, refusalMessage(t, err))
	}

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	assert.Equal(t, []apiUpload{{sessionID: id, name: "отчёт за май.pdf", content: content}}, f.backend.uploads)
}

func TestUploadFile_OverTheRequestBoundIsRefused(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	h := f.start(t)
	id := f.root(t, h, "alpha")
	client := coagentv1connect.NewSessionServiceClient(h.client(t, "Bearer "+f.tokens["alpha"]))

	_, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id, Name: "large.bin", Content: make([]byte, maxRequestBytes),
	})

	require.Error(t, err)
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "8388608")

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	assert.Empty(t, f.backend.uploads)
}

func TestUploadFile_TheWebClientsLargestFileIsAccepted(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	listener, _ := loopbackListener(t)
	h := f.serveLoopback(t, listener, nil)
	id := f.root(t, h, "alpha")
	client := coagentv1connect.NewSessionServiceClient(h.tcpClient(t, "Bearer "+f.tokens["alpha"], "http://"+h.addr))
	name := string(bytes.Repeat([]byte("n"), 255))
	// MAX_FILE in web/src/lib/files.ts; the rest of the request must fit in the 4 KiB left.
	content := bytes.Repeat([]byte{0xa5}, 8<<20-4096)

	response, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id, Name: name, Content: content,
	})

	require.NoError(t, err)
	assert.Equal(t, "/uploaded/"+name, response.GetPath())

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	require.Len(t, f.backend.uploads, 1)
	assert.Equal(t, id, f.backend.uploads[0].sessionID)
	assert.Equal(t, name, f.backend.uploads[0].name)
	assert.True(t, bytes.Equal(content, f.backend.uploads[0].content), "the backend must get every byte")
}

func TestInProcess_UploadTakesMoreThanTheHTTPBound(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	client := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	content := bytes.Repeat([]byte{0xa5}, 9<<20)

	response, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id, Name: "large.bin", Content: content,
	})

	require.NoError(t, err)
	assert.Equal(t, "/uploaded/large.bin", response.GetPath())

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	require.Len(t, f.backend.uploads, 1)
	assert.Equal(t, id, f.backend.uploads[0].sessionID)
	assert.Equal(t, "large.bin", f.backend.uploads[0].name)
	assert.Equal(t, content, f.backend.uploads[0].content)
}

func TestSendInput_FilesMayStandAlone(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	client := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	paths := []string{"/uploaded/report.pdf", "/uploaded/screenshot.png"}

	var expected []apiSend

	for i, text := range []string{"", " \n\t", "  review this\n"} {
		key := fmt.Sprint(i)

		_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
			SessionId: id, Text: text, FilePaths: paths, IdempotencyKey: key,
		})

		require.NoError(t, err)

		if i < 2 {
			text = ""
		}

		expected = append(expected, apiSend{sessionID: id, text: text, key: "alpha:" + key, paths: paths})
	}

	f.backend.mu.Lock()
	defer f.backend.mu.Unlock()

	assert.Equal(t, expected, f.backend.sends)
}

func TestWebReads_ListInputsCarriesFiles(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	files := []sessionwire.File{{Path: "/uploaded/report.pdf", Size: 13}, {Path: "/uploaded/image.png", Size: 42}}

	for _, text := range []string{"quarterly numbers", ""} {
		_, err := f.store.Enqueue(t.Context(), sessionstore.Input{
			SessionID: id, Source: sessionwire.InputSourceUser, Content: text, Files: files, FileNote: "the file note",
		})

		require.NoError(t, err)
	}

	client := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))

	response, err := client.ListInputs(t.Context(), &coagentv1.ListInputsRequest{SessionId: id, Limit: 10})

	require.NoError(t, err)
	require.Len(t, response.GetInputs(), 2)
	assert.Equal(t, "quarterly numbers", response.GetInputs()[0].GetText())
	assert.Empty(t, response.GetInputs()[1].GetText())

	for _, input := range response.GetInputs() {
		require.Len(t, input.GetFiles(), 2)

		for i, file := range files {
			assert.Equal(t, file.Path, input.GetFiles()[i].GetPath())
			assert.Equal(t, file.Size, input.GetFiles()[i].GetSizeBytes())
		}
	}
}
