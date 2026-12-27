package agentserver

import (
	"context"
	"encoding/json"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolModel struct {
	calls    int
	closed   int
	request  llmwire.Request
	response *llmwire.Response
	err      error
	chat     func(context.Context) (*llmwire.Response, error)
}

func (m *protocolModel) Chat(
	ctx context.Context,
	system string,
	messages []llmwire.Message,
	tools []llmwire.ToolSchema,
	options ...llmwire.ChatOption,
) (*llmwire.Response, error) {
	m.calls++
	m.request = llmwire.Request{
		System:   system,
		Messages: messages,
		Tools:    tools,
		Options:  llmwire.ApplyChatOptions(options),
	}
	if m.chat != nil {
		return m.chat(ctx)
	}
	return m.response, m.err
}

func (m *protocolModel) Close() error {
	m.closed++
	return nil
}

func TestChat_OnlyTheModelsTheServerGave(t *testing.T) {
	for _, tc := range []struct {
		name          string
		session       int64
		model, effort string
		closed        bool
	}{
		{name: "unconfigured", session: 1, model: "unknown", effort: "low"},
		{name: "another session", session: 1, model: "other", effort: "low"},
		{name: "another effort", session: 1, model: "given", effort: "high"},
		{name: "never opened", session: 3, model: "given", effort: "low"},
		{name: "closed", session: 1, model: "given", effort: "low", closed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			given, other := &protocolModel{}, &protocolModel{}
			server.OpenRun(1, ModelChoice{Model: "given", Effort: "low", Client: given})
			server.OpenRun(2, ModelChoice{Model: "other", Effort: "low", Client: other})
			if tc.closed {
				endRun(server, 1)
			}
			client := agentv1connect.NewModelServiceClient(
				bearerClient(socketTransport(t, server), openTestTree(t, server, 1)),
			)
			data, err := json.Marshal(llmwire.Request{Model: tc.model, Effort: tc.effort})
			require.NoError(t, err)
			_, err = client.Chat(t.Context(), &agentv1.ChatRequest{SessionId: tc.session, Request: data})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			assert.Zero(t, given.calls)
			assert.Zero(t, other.calls)
		})
	}
}

func TestChat_FirstCallOnANewModelRetiresTheOlderOnes(t *testing.T) {
	t.Parallel()
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	a, b, c := &protocolModel{}, &protocolModel{}, &protocolModel{}
	server.OpenRun(1, ModelChoice{Model: "A", Client: a})
	token := openTestTree(t, server, 1)
	server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	server.SwitchModel(1, ModelChoice{Model: "B", Client: b})
	server.SwitchModel(1, ModelChoice{Model: "C", Client: c})
	client := agentclient.New(socketTransport(t, server), token).Model(1)
	_, err := client.Chat(t.Context(), llmwire.Request{Model: "A"})
	require.NoError(t, err)
	assert.Equal(t, 1, a.calls)
	assert.Zero(t, a.closed)
	_, err = client.Chat(t.Context(), llmwire.Request{Model: "B"})
	require.NoError(t, err)
	assert.Equal(t, 1, b.calls)
	assert.Equal(t, 1, a.closed)
	_, err = client.Chat(t.Context(), llmwire.Request{Model: "A"})
	require.Error(t, err)
	assert.Equal(t, 1, a.calls)
	_, err = client.Chat(t.Context(), llmwire.Request{Model: "C"})
	require.NoError(t, err)
	assert.Equal(t, 1, c.calls)
	assert.Equal(t, 1, b.closed)
	endRun(server, 1)
	endRun(server, 1)
	assert.Equal(t, 1, c.closed)
	after := &protocolModel{}
	server.SwitchModel(1, ModelChoice{Model: "after", Client: after})
	assert.Equal(t, 1, after.closed)
	replacement := &protocolModel{}
	server.OpenRun(1, ModelChoice{Model: "new", Client: replacement})
	server.OpenRun(1, ModelChoice{Model: "A", Client: a})
	assert.Equal(t, 1, replacement.closed)
}

func TestChat_RefusesImagesThatDoNotMatchTheirSlots(t *testing.T) {
	for _, images := range [][][]byte{nil, {[]byte("one"), []byte("two")}} {
		t.Run(string(rune('0'+len(images))), func(t *testing.T) {
			t.Parallel()
			server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			model := &protocolModel{}
			server.OpenRun(1, ModelChoice{Model: "m", Client: model})
			client := agentv1connect.NewModelServiceClient(
				bearerClient(socketTransport(t, server), openTestTree(t, server, 1)),
			)
			data, err := json.Marshal(llmwire.Request{
				Model: "m", Messages: []llmwire.Message{{Images: []llmwire.ImageRef{{Mime: llmwire.MimeImagePng}}}},
			})
			require.NoError(t, err)
			_, err = client.Chat(t.Context(), &agentv1.ChatRequest{SessionId: 1, Request: data, Images: images})
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.Zero(t, model.calls)
		})
	}
}
