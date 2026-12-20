package agent

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type readAnswersServer struct {
	*scriptedServer
	results chan *agentv1.AnswerRequest
}

func TestAgent_AStopArrivesWhileAReadIsSlow(t *testing.T) {
	script, build := newScriptedServer(t)
	server := &readAnswersServer{
		scriptedServer: script,
		results:        make(chan *agentv1.AnswerRequest, 4),
	}
	reading := make(chan struct{})
	ended := make(chan struct{})
	chat := make(chan struct{})
	var sources atomic.Int32
	script.onSources = func(ctx context.Context, id int64) (sessionwire.Sources, error) {
		if sources.Add(1) == 1 {
			return sessionwire.Sources{}, nil
		}
		close(reading)
		<-ctx.Done()
		close(ended)
		return sessionwire.Sources{}, ctx.Err()
	}
	script.onChat = func(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
		close(chat)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	cancel, done := startAgent(t, New(server, build))
	script.controls <- activateMessage(1)
	receive(t, chat)
	script.controls <- &agentv1.AttachResponse{
		RequestId: 1,
		Message: &agentv1.AttachResponse_ListSkills{ListSkills: &agentv1.ListSkills{
			SessionId: 1,
		}},
	}
	receive(t, reading)
	script.controls <- stopMessage(1)
	assert.Equal(t, int64(1), receive(t, script.ends).id)
	path := filepath.Join(t.TempDir(), "report.txt")
	require.NoError(t, os.WriteFile(path, []byte("report"), 0o600))
	script.controls <- inspectMessage(2, path)
	answer := receive(t, server.results)
	assert.Equal(t, uint64(2), answer.GetRequestId())
	require.Empty(t, answer.GetError())
	require.Len(t, answer.GetFiles(), 1)
	assert.Equal(t, int64(6), answer.GetFiles()[0].GetSizeBytes())
	cancel()
	receive(t, ended)
	receive(t, done)
	assert.Empty(t, server.results, "an ended read must leave its request to the server's agent-end path")
}

func TestAgent_APanickingReadAnswersAndTheAgentGoesOn(t *testing.T) {
	script, build := newScriptedServer(t)
	script.onSources = func(context.Context, int64) (sessionwire.Sources, error) {
		panic("fixture read panic")
	}
	server := &readAnswersServer{
		scriptedServer: script,
		results:        make(chan *agentv1.AnswerRequest, 4),
	}
	cancel, done := startAgent(t, New(server, build))
	script.controls <- &agentv1.AttachResponse{
		RequestId: 1,
		Message: &agentv1.AttachResponse_ListSkills{ListSkills: &agentv1.ListSkills{
			SessionId: 1,
		}},
	}
	answer := receive(t, server.results)
	assert.Equal(t, uint64(1), answer.GetRequestId())
	assert.Contains(t, answer.GetError(), "fixture read panic")
	script.controls <- inspectMessage(2, filepath.Join(t.TempDir(), "missing"))
	answer = receive(t, server.results)
	assert.Equal(t, uint64(2), answer.GetRequestId())
	require.Empty(t, answer.GetError())
	require.Len(t, answer.GetFiles(), 1)
	assert.Contains(t, answer.GetFiles()[0].GetRefusal(), "no such file")
	cancel()
	receive(t, done)
}

func TestAgent_InspectsNothingWithoutItsTree(t *testing.T) {
	for _, name := range []string{"missing", "malformed", "empty directory", "missing sandbox"} {
		t.Run(name, func(t *testing.T) {
			script, build := newScriptedServer(t)
			first := <-script.controls
			switch name {
			case "malformed":
				script.controls <- &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Tree{
					Tree: []byte(`{"work_dir":17}`),
				}}
			case "empty directory":
				script.controls <- treeMessage(t, sessionwire.Tree{Sandbox: &sessionwire.Sandbox{}})
			case "missing sandbox":
				script.controls <- treeMessage(t, sessionwire.Tree{WorkDir: t.TempDir()})
			default:
				assert.NotEmpty(t, first.GetTree())
			}
			server := &readAnswersServer{
				scriptedServer: script,
				results:        make(chan *agentv1.AnswerRequest, 1),
			}
			path := filepath.Join(t.TempDir(), "private")
			require.NoError(t, os.WriteFile(path, []byte("private"), 0o600))
			cancel, done := startAgent(t, New(server, build))
			script.controls <- inspectMessage(1, path)
			answer := receive(t, server.results)
			assert.NotEmpty(t, answer.GetError())
			assert.Empty(t, answer.GetFiles())
			cancel()
			receive(t, done)
		})
	}
}

func (s *readAnswersServer) Answer(ctx context.Context, request *agentv1.AnswerRequest) error {
	s.results <- request
	return s.scriptedServer.Answer(ctx, request)
}

func inspectMessage(id uint64, path string) *agentv1.AttachResponse {
	return &agentv1.AttachResponse{
		RequestId: id,
		Message: &agentv1.AttachResponse_InspectFiles{InspectFiles: &agentv1.InspectFiles{
			Paths: []string{path},
		}},
	}
}
