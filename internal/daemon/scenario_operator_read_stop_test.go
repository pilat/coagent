package daemon

import (
	"context"
	"errors"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/pilat/coagent/api/coagent/agent/v1"
	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/localapi"
)

type heldInspectReadAnswer struct {
	agent.Server
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

// Answer holds inspection after disk checks so /stop interrupts an unfinished send.
func (a *heldInspectReadAnswer) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	if len(request.GetFiles()) > 0 {
		a.once.Do(func() { close(a.entered) })
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-a.release:
		}
	}
	return a.Server.Answer(ctx, request)
}

func TestScenario_AnAppsSendDuringAStopIsUnavailable(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	defer closeOnce(release)
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &heldInspectReadAnswer{
			Server:  server,
			entered: entered,
			release: release,
		}
	}
	root := h.createRoot(nil)
	client := operatorReadAppClient(t, h)
	upload, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: root,
		Name:      "input.txt",
		Content:   []byte("input bytes"),
	})
	require.NoError(t, err)
	sent := make(chan error, 1)
	go func() {
		_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
			SessionId:      root,
			Text:           "review",
			FilePaths:      []string{upload.GetPath()},
			IdempotencyKey: "send-during-stop",
		})
		sent <- err
	}()
	waitForScenarioSignal(t, entered, "uploaded-file inspection before its answer")
	stopped := make(chan error, 1)
	go func() {
		_, err := newTestController(h.mgr).ForManager("alpha").StopSession(t.Context(),
			controllerapi.SessionStopData{SessionID: root})
		stopped <- err
	}()
	require.NoError(t, receiveRetirementValue(t, stopped))
	err = receiveRetirementValue(t, sent)
	require.Error(t, err)
	refused, ok := errors.AsType[*connect.Error](err)
	require.True(t, ok)
	assert.Equal(t, connect.CodeUnavailable, refused.Code())
	assert.Contains(t, refused.Message(), controllerapi.ErrUnavailable.Error())
	assert.NotContains(t, refused.Message(), "an app may name only files uploaded")
	inputs, _, err := h.store.SessionInputs(t.Context(), root, 0, 100)
	require.NoError(t, err)
	for _, input := range inputs {
		assert.NotEqual(t, "review", input.Content)
	}
}

func operatorReadAppClient(t *testing.T, h *harness) coagentv1connect.SessionServiceClient {
	t.Helper()
	factory := appReadControllers{ManagerControllerFactory: newTestController(h.mgr)}
	transport, err := localapi.NewInProcess(t.Context(), factory).Transport("reader")
	require.NoError(t, err)
	return coagentv1connect.NewSessionServiceClient(connect.NewClient(transport))
}
