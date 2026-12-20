package telegram

import (
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/managerdelivery"
)

func TestSendFile_ClassifiesReadFailures(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		code  connect.Code
		class managerdelivery.SendClass
	}{
		{
			name:  "unavailable",
			code:  connect.CodeUnavailable,
			class: managerdelivery.SendTransient,
		},
		{
			name:  "failed precondition",
			code:  connect.CodeFailedPrecondition,
			class: managerdelivery.SendRowPermanent,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			manager := fileTestManager(t, nil)
			manager.api.outputs = fileTestClient{
				read: func(_ *coagentv1.GetOutputFileRequest) (*coagentv1.GetOutputFileResponse, error) {
					return nil, connect.NewError(test.code, "the read's own reason")
				},
			}
			result := (&outputTransport{manager: manager}).SendFile(t.Context(), 7, managerdelivery.ChatRow{
				ID:   11,
				File: &managerdelivery.ChatFile{Path: "/copy/report.txt"},
			}, "report")
			assert.Equal(t, test.class, result.Class)
			assert.Contains(t, result.Reason, "the read's own reason")
		})
	}
}
