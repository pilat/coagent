package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

var (
	_ agent.Server        = (*waitingFileAnswer)(nil)
	_ environment.Service = (*readStartEnvironment)(nil)
)

type waitingFileAnswer struct {
	agent.Server
	first   *atomic.Bool
	entered chan struct{}
}

type readStartEnvironment struct {
	environment.Service
	fail *atomic.Bool
}

func TestHarnessScenario_SentFileArrivesAfterItsAgentWasAway(t *testing.T) {
	entered := make(chan struct{})
	var first atomic.Bool
	h := newDelayedTelegramHarnessWithReads(t, sentFileModel,
		func(server agent.Server) agent.Server {
			return &waitingFileAnswer{
				Server:  server,
				first:   &first,
				entered: entered,
			}
		}, nil)
	id, row := prepareOperatorReadBacklog(t, h)
	manager := newChatTelegramManager(t, h)
	arrived := recordOperatorReadAnswer(h, manager, id, row.Name)
	require.NoError(t, manager.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, manager.Stop(context.Background())) })
	awaitOperatorReadEvent(t, entered, "first agent's file answer")
	for _, call := range h.recorder.snapshot() {
		assert.NotContains(t, []string{"sendDocument", "sendPhoto"}, call.Method)
		assert.NotContains(t, call.Text, "not delivered")
	}
	_, err := h.controller.StopSession(t.Context(), controllerapi.SessionStopData{SessionID: id})
	require.NoError(t, err)
	awaitOperatorReadEvent(t, arrived, "the later answer after the retried file")
	awaitChatTail(t, h, id)
	require.NoError(t, manager.Stop(context.Background()))
	assertOperatorReadDelivery(t, h.recorder.snapshot(), id, row.Name, true)
}

func TestHarnessScenario_AFileWhoseAgentCannotStartDoesNotStopTheChat(t *testing.T) {
	var fail atomic.Bool
	var first atomic.Bool
	entered := make(chan struct{})
	h := newDelayedTelegramHarnessWithReads(t, sentFileModel,
		func(server agent.Server) agent.Server {
			return &waitingFileAnswer{
				Server:  server,
				first:   &first,
				entered: entered,
			}
		},
		func(service environment.Service) environment.Service {
			return &readStartEnvironment{
				Service: service,
				fail:    &fail,
			}
		})
	id, row := prepareOperatorReadBacklog(t, h)
	manager := newChatTelegramManager(t, h)
	arrived := recordOperatorReadAnswer(h, manager, id, row.Name)
	require.NoError(t, manager.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, manager.Stop(context.Background())) })
	awaitOperatorReadEvent(t, entered, "first agent's file answer")
	fail.Store(true)
	_, err := h.controller.StopSession(t.Context(), controllerapi.SessionStopData{SessionID: id})
	require.NoError(t, err)
	awaitOperatorReadEvent(t, arrived, "the later answer after the refused file")
	awaitChatTail(t, h, id)
	require.NoError(t, manager.Stop(context.Background()))
	calls := h.recorder.snapshot()
	assertOperatorReadDelivery(t, calls, id, row.Name, false)
	assert.True(t, hasTelegramMessage(calls, textToTelegramHTML(fmt.Sprintf(
		"⚠ output #%d not delivered: read output file: output %d: start the session's agent: project directory is gone",
		row.ID,
		row.ID,
	))), "%+v", calls)
}

func (s *waitingFileAnswer) Answer(ctx context.Context, answer *agentv1.AnswerRequest) error {
	if answer.GetFile() != nil && s.first.CompareAndSwap(false, true) {
		close(s.entered)
		<-ctx.Done()
		return ctx.Err()
	}

	return s.Server.Answer(ctx, answer)
}

func (e *readStartEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	if e.fail.Load() {
		done := make(chan struct{})
		close(done)
		return &telegramAgent{
			cancel:  func() {},
			started: make(chan struct{}),
			done:    done,
			err:     errors.New("project directory is gone"),
		}
	}

	return e.Service.StartAgent(tree, token)
}

func sentFileModel(_ *config.Config) (llm.Client, error) {
	return sentFileClient{}, nil
}

func prepareOperatorReadBacklog(t *testing.T, h *delayedTelegramHarness) (int64, controllerapi.ChatOutput) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(h.workDir, "report.txt"), []byte("exact report bytes"), 0o600))
	events := h.bus.SubscribeAll()
	defer h.bus.UnsubscribeAll(events)
	id := h.produceBeforeManager(t)
	awaitOperatorReadIdle(t, events, id)
	chat := h.controller.(controllerapi.ChatFocusController)
	key := strconv.FormatInt(harnessChatID, 10)
	require.NoError(t, chat.SetChatFocus(t.Context(), key, id))
	rows, err := chat.ChatOutputs(t.Context(), key, id, 0, 100)
	require.NoError(t, err)
	for _, row := range rows {
		if row.File != nil {
			return id, row
		}
	}
	t.Fatal("send_file produced no file row")
	return 0, controllerapi.ChatOutput{}
}

func awaitOperatorReadIdle(t *testing.T, events <-chan controllerapi.SessionNotification, id int64) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case event := <-events:
			if event.SessionID == id && event.Notification.Type == sessionevent.NotifyStateChanged &&
				event.Notification.Status == controllerapi.StateIdle {
				return
			}
		case <-timer.C:
			t.Fatal("the session did not finish its sent-file run")
		}
	}
}

func recordOperatorReadAnswer(h *delayedTelegramHarness, manager *Manager, id int64, name string) <-chan struct{} {
	arrived := make(chan struct{})
	var once sync.Once
	answer := fmt.Sprintf("<b>#%d %s</b>\n\ndelayed telegram answer", id, name)
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		response, err := h.recorder.RoundTrip(request)
		if hasTelegramMessage(h.recorder.snapshot(), answer) {
			once.Do(func() { close(arrived) })
		}
		return response, err
	})}
	manager.httpClient = client
	manager.fileClient = client
	return arrived
}

func awaitOperatorReadEvent(t *testing.T, event <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-event:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func assertOperatorReadDelivery(t *testing.T, calls []delayedTelegramCall, id int64, name string, sent bool) {
	t.Helper()
	fileIndex := -1
	answerIndex := -1
	var files []delayedTelegramCall
	wantAnswer := fmt.Sprintf("<b>#%d %s</b>\n\ndelayed telegram answer", id, name)
	for index, call := range calls {
		if call.Method == "sendDocument" || call.Method == "sendPhoto" {
			files = append(files, call)
			fileIndex = index
		}
		if call.Method == "sendMessage" && call.Text == wantAnswer {
			answerIndex = index
		}
		if sent {
			assert.NotContains(t, call.Text, "not delivered", call.Text)
		}
	}
	assert.GreaterOrEqual(t, answerIndex, 0)
	if !sent {
		assert.Empty(t, files)
		return
	}
	require.Len(t, files, 1)
	assert.Equal(t, []byte("exact report bytes"), files[0].Content)
	assert.Equal(t, "report.txt", files[0].FileName)
	assert.Less(t, fileIndex, answerIndex)
}
