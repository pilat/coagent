package telegram

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/managerdelivery"
)

type fileTestClient struct {
	coagentv1connect.OutputServiceClient
	read func(*coagentv1.GetOutputFileRequest) (*coagentv1.GetOutputFileResponse, error)
}

func (c fileTestClient) GetOutputFile(
	_ context.Context,
	req *coagentv1.GetOutputFileRequest,
) (*coagentv1.GetOutputFileResponse, error) {
	return c.read(req)
}

func TestSendFile_PictureGoesAsAPhotoAndFallsBack(t *testing.T) {
	t.Parallel()

	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	for _, test := range []struct {
		name      string
		content   []byte
		responses []string
		methods   []string
	}{
		{name: "png", content: png, methods: []string{"sendPhoto"}},
		{
			name: "refused photo", content: png,
			responses: []string{`{"ok":false,"error_code":400,"description":"bad photo"}`},
			methods:   []string{"sendPhoto", "sendDocument"},
		},
		{name: "oversize png", content: append(bytes.Clone(png), make([]byte, maxPhotoBytes)...), methods: []string{"sendDocument"}},
		{name: "pdf", content: []byte("%PDF-1.0 report"), methods: []string{"sendDocument"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := &delayedTelegramRecorder{uploadResponses: test.responses}
			m := fileTestManager(t, test.content)
			m.fileClient = &http.Client{Transport: recorder}
			result := (&outputTransport{manager: m}).SendFile(
				t.Context(),
				7,
				managerdelivery.ChatRow{
					ID:   11,
					File: &managerdelivery.ChatFile{Path: "/copy/report.png", Size: int64(len(test.content))},
				},
				"**#7 project**",
			)
			require.Equal(t, managerdelivery.SendOK, result.Class, result.Reason)
			calls := recorder.snapshot()
			require.Len(t, calls, len(test.methods))
			for i, call := range calls {
				assert.Equal(t, test.methods[i], call.Method)
				assert.Equal(t, test.content, call.Content)
				assert.Equal(t, "report.png", call.FileName)
				assert.Equal(t, "<b>#7 project</b>", call.Text)
				assert.Equal(t, tgParseModeHTML, call.ParseMode)
				assert.EqualValues(t, harnessChatID, call.ChatID)
			}
		})
	}
}

func TestSendFile_UploadDeadlineIsPermanent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := fileTestManager(t, []byte("report"))
		m.fileClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()

			return nil, req.Context().Err()
		})}
		result := (&outputTransport{manager: m}).SendFile(
			t.Context(),
			7,
			managerdelivery.ChatRow{
				ID:   11,
				File: &managerdelivery.ChatFile{Path: "/copy/report.txt", Size: 6},
			},
			"**#7 project**",
		)
		assert.Equal(t, managerdelivery.SendRowPermanent, result.Class)
		assert.Equal(t, "Telegram did not take the file within 10 minutes", result.Reason)
	})
}

func TestOutputFile_ReadsPartsInOrderAndRejectsAnEmptyRead(t *testing.T) {
	t.Parallel()

	for _, empty := range []bool{false, true} {
		t.Run(map[bool]string{false: "parts", true: "empty part"}[empty], func(t *testing.T) {
			t.Parallel()

			var offsets []int64
			m := &Manager{
				api: apiClients{
					outputs: fileTestClient{
						read: func(req *coagentv1.GetOutputFileRequest) (*coagentv1.GetOutputFileResponse, error) {
							offsets = append(offsets, req.GetOffset())
							assert.EqualValues(t, controllerapi.MaxOutputFileBytes, req.GetMaxBytes())
							assert.EqualValues(t, 7, req.GetSessionId())
							assert.EqualValues(t, 11, req.GetOutputId())
							if empty {
								return &coagentv1.GetOutputFileResponse{OmittedBytes: 2}, nil
							}

							part := []byte("abcdef")[req.GetOffset():min(req.GetOffset()+2, 6)]

							return &coagentv1.GetOutputFileResponse{
								Content:      part,
								OmittedBytes: 6 - req.GetOffset() - int64(len(part)),
							}, nil
						},
					},
				},
			}
			content, err := m.outputFile(t.Context(), 7, managerdelivery.ChatRow{
				ID:   11,
				File: &managerdelivery.ChatFile{Size: 6},
			})
			if empty {
				require.ErrorContains(t, err, "no bytes while bytes remain")
				assert.Nil(t, content)
				assert.Equal(t, []int64{0}, offsets)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "abcdef", string(content))
			assert.Equal(t, 6, cap(content))
			assert.Equal(t, []int64{0, 2, 4}, offsets)
		})
	}
}

func fileTestManager(t *testing.T, content []byte) *Manager {
	t.Helper()

	return &Manager{
		cfg: config.ManagerEntry{BotToken: "test-token", AllowedUserIDs: []int64{harnessChatID}},
		api: apiClients{
			outputs: fileTestClient{
				read: func(req *coagentv1.GetOutputFileRequest) (*coagentv1.GetOutputFileResponse, error) {
					end := min(int64(len(content)), req.GetOffset()+int64(req.GetMaxBytes()))

					return &coagentv1.GetOutputFileResponse{
						Content:      content[req.GetOffset():end],
						OmittedBytes: int64(len(content)) - end,
					}, nil
				},
			},
		},
	}
}
