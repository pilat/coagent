package agentserver

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestReadProcessOutput_TakesASecondPart(t *testing.T) {
	server, client, _, ctx := controlFixture(t)
	const margin = 64 << 10
	const omitted = 71
	content := bytes.Repeat([]byte("p"), filePartBytes+margin)
	served := serveReadAnswers(
		ctx,
		t,
		client,
		2,
		func(index int, message *agentv1.AttachResponse) *agentv1.AnswerRequest {
			read := message.GetReadFile()
			assert.Equal(t, "captured.output", read.GetProcessOutputPath())
			start := int64(omitted + index*filePartBytes)
			size := int64(omitted + len(content))
			if index == 0 {
				assert.EqualValues(t, -len(content), read.GetOffset())
				assert.EqualValues(t, filePartBytes, read.GetMaxBytes())
			} else {
				assert.Equal(t, start, read.GetOffset())
				assert.EqualValues(t, margin, read.GetMaxBytes())
				size += 100
			}
			part := content[index*filePartBytes : min((index+1)*filePartBytes, len(content))]
			return &agentv1.AnswerRequest{File: &agentv1.FileContent{
				Content:   part,
				Offset:    start,
				SizeBytes: size,
				State:     agentv1.FileState_FILE_STATE_READ,
			}}
		},
	)
	got, err := server.ReadProcessOutput(ctx, 1, "captured.output", int64(len(content)))
	require.NoError(t, err)
	assert.Equal(t, content, got.Content)
	assert.EqualValues(t, omitted, got.OmittedBytes)
	require.NoError(t, <-served)
}

func TestReadSentFile_RestoresMissingAndChanged(t *testing.T) {
	for _, test := range []struct {
		name  string
		state agentv1.FileState
		err   error
	}{
		{
			name:  "missing",
			state: agentv1.FileState_FILE_STATE_MISSING,
			err:   ErrFileMissing,
		},
		{
			name:  "changed",
			state: agentv1.FileState_FILE_STATE_CHANGED,
			err:   sessionfile.ErrChanged,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, client, _, ctx := controlFixture(t)
			served := serveReadAnswers(
				ctx,
				t,
				client,
				1,
				func(_ int, message *agentv1.AttachResponse) *agentv1.AnswerRequest {
					assert.Equal(t, "row-file", message.GetReadFile().GetSentFile().GetPath())
					assert.EqualValues(t, 12, message.GetReadFile().GetSentFile().GetSizeBytes())
					return &agentv1.AnswerRequest{File: &agentv1.FileContent{State: test.state}}
				},
			)
			_, err := server.ReadSentFile(ctx, 1, sessionwire.File{
				Path: "row-file",
				Size: 12,
			}, 0, 12)
			require.ErrorIs(t, err, test.err)
			require.NoError(t, <-served)
		})
	}
}

func TestReadFile_RefusesAnotherPart(t *testing.T) {
	for _, test := range []struct {
		name string
		file *agentv1.FileContent
	}{
		{
			name: "too many bytes",
			file: &agentv1.FileContent{
				Content:   []byte("12345"),
				SizeBytes: 5,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{
			name: "negative offset",
			file: &agentv1.FileContent{
				Offset:    -1,
				SizeBytes: 4,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{
			name: "size below offset",
			file: &agentv1.FileContent{
				Offset:    3,
				SizeBytes: 2,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{
			name: "no state",
			file: &agentv1.FileContent{SizeBytes: 4},
		},
		{
			name: "wrong offset",
			file: &agentv1.FileContent{
				Offset:    1,
				SizeBytes: 4,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{
			name: "wrong size",
			file: &agentv1.FileContent{
				SizeBytes: 5,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{
			name: "past size",
			file: &agentv1.FileContent{
				Content:   []byte("12345"),
				SizeBytes: 4,
				State:     agentv1.FileState_FILE_STATE_READ,
			},
		},
		{name: "no file"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, client, _, ctx := controlFixture(t)
			served := serveReadAnswers(
				ctx,
				t,
				client,
				1,
				func(_ int, _ *agentv1.AttachResponse) *agentv1.AnswerRequest {
					return &agentv1.AnswerRequest{File: test.file}
				},
			)
			_, err := server.ReadSentFile(ctx, 1, sessionwire.File{
				Path: "row-file",
				Size: 4,
			}, 0, 4)
			require.Error(t, err)
			require.NoError(t, <-served)
		})
	}
}

func TestInspectFiles_KeepsTheServersPaths(t *testing.T) {
	for _, count := range []int{2, 1, 3} {
		t.Run(string(rune('0'+count)), func(t *testing.T) {
			server, client, _, ctx := controlFixture(t)
			paths := []string{"/asked/first", "/asked/second"}
			served := serveReadAnswers(
				ctx,
				t,
				client,
				1,
				func(_ int, message *agentv1.AttachResponse) *agentv1.AnswerRequest {
					assert.Equal(t, paths, message.GetInspectFiles().GetPaths())
					answer := &agentv1.AnswerRequest{Path: "/foreign/path"}
					for range count {
						answer.Files = append(answer.Files, &agentv1.InspectedFile{
							SizeBytes: 7,
							Image:     true,
							Uploaded:  true,
							Refusal:   "file refused",
						})
					}
					return answer
				},
			)
			files, err := server.InspectFiles(ctx, 1, paths)
			if count != len(paths) {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Len(t, files, len(paths))
				for index, file := range files {
					assert.Equal(t, paths[index], file.Path)
					assert.EqualValues(t, 7, file.Size)
					assert.True(t, file.Image)
					assert.True(t, file.Uploaded)
					assert.Equal(t, "file refused", file.Refusal)
				}
			}
			require.NoError(t, <-served)
		})
	}
}

func serveReadAnswers(ctx context.Context, t *testing.T, client agentv1connect.AgentServiceClient,
	count int, reply func(index int, message *agentv1.AttachResponse) *agentv1.AnswerRequest,
) <-chan error {
	t.Helper()
	stream := attachControl(ctx, t, client)
	result := make(chan error, 1)
	go func() {
		defer stream.Close()
		for index := range count {
			message, err := stream.Receive()
			if err != nil {
				result <- err
				return
			}
			answer := reply(index, message)
			answer.RequestId = message.GetRequestId()
			if _, err := client.Answer(ctx, answer); err != nil {
				result <- err
				return
			}
		}
		result <- nil
	}()
	return result
}
