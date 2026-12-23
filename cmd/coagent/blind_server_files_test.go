//go:build integration && linux && amd64

package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func (s *blindServer) inputTurn(t *testing.T, id int64) int64 {
	t.Helper()
	defer s.check(t, "first input")
	f := s.fixture
	upload, err := f.sessions.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: id,
		Name:      "uploaded.txt",
		Content:   []byte("uploaded text\n"),
	})
	require.NoError(t, err)
	var mu sync.Mutex
	var first processModelRequest
	f.provider.set(func(request processModelRequest) processModelReply {
		mu.Lock()
		if len(first.Messages) == 0 {
			first = request
		}
		mu.Unlock()
		return blindFileReply(request)
	})
	_, err = f.sessions.SendInput(t.Context(), &coagentv1.SendInputRequest{
		SessionId:      id,
		Text:           "e2e:files",
		IdempotencyKey: "project-input",
		FilePaths:      []string{filepath.Join(f.project, "payload.txt"), upload.GetPath()},
	})
	s.check(t, "first input")
	require.NoError(t, err)
	f.await(t, id, "files-confirmed")
	f.idle(t, id)
	s.check(t, "first turn")
	mu.Lock()
	request := first
	mu.Unlock()
	text := blindRequestText(request)
	require.Contains(t, text, "violet lantern")
	for _, note := range []string{"name: payload.txt", "name: uploaded.txt", "size: 16B", "size: 14B", upload.GetPath()} {
		require.Contains(t, text, note)
	}
	var sent int64
	for _, row := range f.rows[id] {
		if row.GetFile() != nil {
			sent = row.GetId()
		}
	}
	require.Positive(t, sent, "no sent-file output was delivered")
	s.download(t, id, sent)
	return sent
}

func blindFileReply(request processModelRequest) processModelReply {
	if result, ok := request.result("read-project"); !ok {
		return processCall("read-project", "read", map[string]any{"file_path": "payload.txt"})
	} else if !strings.Contains(result, "project payload") {
		return processModelReply{Text: "project-read-failed"}
	}
	if result, ok := request.result("project-bash"); !ok {
		return processCall(
			"project-bash",
			"bash",
			map[string]any{"command": "cat payload.txt; printf 'bash-confirmed\\n'"},
		)
	} else if !strings.Contains(result, "bash-confirmed") || !strings.Contains(result, "project payload") {
		return processModelReply{Text: "project-bash-failed"}
	}
	if _, ok := request.result("send-project"); !ok {
		return processCall("send-project", "send_file", map[string]any{"file_path": "payload.txt"})
	}
	return processModelReply{Text: "files-confirmed"}
}

func (s *blindServer) download(t *testing.T, id, outputID int64) {
	t.Helper()
	defer s.check(t, "download")
	response, err := s.fixture.outputs.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
		SessionId: id,
		OutputId:  outputID,
		MaxBytes:  1024,
	})
	s.check(t, "download")
	require.NoError(t, err)
	require.Equal(t, "project payload\n", string(response.GetContent()))
	require.Zero(t, response.GetOmittedBytes())
}

func (s *blindServer) readTurn(t *testing.T, id int64, marker string) {
	t.Helper()
	defer s.check(t, marker+" turn")
	f := s.fixture
	callID := "read-" + marker
	f.provider.set(func(request processModelRequest) processModelReply {
		if result, ok := request.result(callID); !ok {
			return processCall(callID, "read", map[string]any{"file_path": "payload.txt"})
		} else if !strings.Contains(result, "project payload") {
			return processModelReply{Text: "read-failed"}
		}
		return processModelReply{Text: marker + "-confirmed"}
	})
	f.send(t, id, "e2e:"+marker)
	f.await(t, id, marker+"-confirmed")
	f.idle(t, id)
}

func (s *blindServer) backgroundTurn(t *testing.T, id int64) string {
	t.Helper()
	defer s.check(t, "background process")
	f := s.fixture
	f.provider.set(func(request processModelRequest) processModelReply {
		if _, ok := request.result("project-background"); !ok {
			return processCall("project-background", "bash", map[string]any{
				"command":    "printf 'background-visible\\n'; exec sleep 120",
				"background": true,
			})
		}
		return processModelReply{Text: "background-confirmed"}
	})
	f.send(t, id, "e2e:background")
	f.await(t, id, "background-confirmed")
	var processID string
	require.Eventually(t, func() bool {
		for _, process := range f.processes(t, id) {
			if process.GetState() == "running" {
				processID = process.GetId()
				return true
			}
		}
		return false
	}, 10*time.Second, 10*time.Millisecond)
	s.backgroundOutput(t, id, processID, "running")
	return processID
}

func (s *blindServer) backgroundOutput(t *testing.T, id int64, processID, state string) {
	t.Helper()
	require.Eventually(t, func() bool {
		response, err := s.fixture.sessions.GetBackgroundProcessOutput(
			t.Context(),
			&coagentv1.GetBackgroundProcessOutputRequest{
				SessionId: id,
				ProcessId: processID,
				MaxBytes:  4096,
			},
		)
		require.NoError(t, err)
		return response.GetProcess().GetState() == state &&
			strings.Contains(string(response.GetOutput()), "background-visible")
	}, 10*time.Second, 10*time.Millisecond, "background output/state %s was not served", state)
}

func blindRequestText(request processModelRequest) string {
	var text strings.Builder
	for _, message := range request.Messages {
		_, _ = fmt.Fprintln(&text, processMessageText(message.Content))
	}
	return text.String()
}
