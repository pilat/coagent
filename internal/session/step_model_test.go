package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/transcript"
)

// Metadata is plain text until the real read result supplies a durable image reference.
func TestImageTurns_ReadThroughDriverProjection(t *testing.T) {
	ctx := context.Background()

	workDir := t.TempDir()
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13}
	imagePath := filepath.Join(workDir, "image.png")
	require.NoError(t, os.WriteFile(imagePath, png, 0o600))

	stack, err := builtin.BuildStack(ctx, builtin.StackConfig{
		Tree: sessionwire.Tree{
			WorkDir: workDir,
			Sandbox: &sessionwire.Sandbox{},
		},
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })

	dbPath := filepath.Join(t.TempDir(), "session.db")
	db, err := migrate.OpenDB(ctx, dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)

	res, err := db.ExecContext(
		ctx, `INSERT INTO projects (work_dir, name) VALUES (?, ?)`, t.TempDir(), "test",
	)
	require.NoError(t, err)
	projectID, err := res.LastInsertId()
	require.NoError(t, err)
	store := sessionstore.NewStore(db)
	sess := sessionstoretest.BareRoot(t, db, projectID, "model", "", nil)

	s := newTestAgent()
	s.id, s.rootID, s.store = sess, sess, store
	s.registry = stack.Registry
	s.ms = newMessageStore(store, sess)

	// The synthetic upload turn is plain text everywhere — no refs exist yet.
	require.NoError(t, appendTestUser(ctx, s.ms,
		"The user attached a file:\n- name: photo.jpg\n- size: 12B\n- path: "+imagePath+
			"\n\nUse the read tool on this path to view the image."))

	calls := []llmwire.ToolCall{{ID: "c1", Name: "read", Arguments: json.RawMessage(`{"file_path":"image.png"}`)}}
	require.NoError(t, appendTestAssistant(
		ctx, s.ms,
		&llmwire.Response{Text: "", ToolCalls: calls},
	))
	require.NoError(t, executeToolCalls(ctx, s, calls))

	require.NoError(t, s.ms.reloadMessages(ctx))
	msgs := s.ms.getMessages()

	require.Len(t, msgs[2].Images, 1, "the read result row persists its image ref")
	ref := msgs[2].Images[0]
	canonicalImagePath, err := filepath.EvalSymlinks(imagePath)
	require.NoError(t, err)
	assert.Equal(t, canonicalImagePath, ref.Path)
	assert.Equal(t, llmwire.MimeImagePng, ref.Mime)
	assert.Empty(t, msgs[1].Images, "the synthetic upload turn itself never carries refs")

	for _, tt := range []struct {
		name         string
		modalities   []string
		wantB64      bool
		wantNoPixels bool
	}{
		{name: "vision model receives pixels", modalities: []string{"text", "image"}, wantB64: true},
		{name: "text-only model degrades", modalities: nil, wantNoPixels: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex

			var body string

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)

				mu.Lock()
				body = string(raw)
				mu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
					"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
				}`))
			}))
			t.Cleanup(server.Close)

			cfg := &config.Config{Model: "m"}
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Providers: map[string]config.ProviderEntry{
					"p": {Driver: "openai", APIKey: "key", BaseURL: server.URL},
				},
				Models: []config.ModelEntry{{
					ID: "m", Provider: "p", MaxTokens: 128, ContextWindow: 100000,
					InputModalities: tt.modalities,
				}},
			}

			clientV, err := llm.NewClientWithModel(cfg, "m")
			require.NoError(t, err)

			t.Cleanup(func() { require.NoError(t, clientV.Close()) })
			s.imageAuthorizer = stack.Access()
			resp, chatErr := clientV.Chat(ctx, "", s.withImages(ctx, msgs, tt.modalities), nil)
			require.NoError(t, chatErr)
			assert.Equal(t, "ok", resp.Text)

			mu.Lock()
			defer mu.Unlock()

			if tt.wantB64 {
				assert.Contains(t, body, base64.StdEncoding.EncodeToString(png))
			}

			if tt.wantNoPixels {
				assert.NotContains(t, body, "image_url")
				assert.Contains(t, body, llmwire.ImagePlaceholder(llmwire.ImageOmitReasonNoVision))
			}
		})
	}
}

func TestCallLLMRecordsTheProviderBaseline(t *testing.T) {
	agent := newTestAgent()
	agent.model = &loopScriptLLM{responses: []*llmwire.Response{
		{Text: "done", Usage: &llmwire.MessageUsage{PromptTokens: 5000}},
	}}
	setTestMessages(agent, buildMessagesWithTokens(1000))

	err := agent.modelStep(t.Context(), &runState{})
	require.NoError(t, err)

	base := agent.loadContextBaseline()
	require.NotNil(t, base)
	assert.Equal(t, 5000, base.promptTokens)
	assert.Equal(t, 1, base.messageCount, "the position is the transcript as sent, before the reply landed")

	size, estimated := agent.projectContextSize()
	assert.False(t, estimated)
	// The assistant reply ("done") is the tail the measurement did not cover.
	assert.Equal(t, 5000+transcript.EstimateTokens(agent.ms.getMessages()[1:]), size)
}

func TestCallLLMLeavesTheProjectionEstimatedWithoutUsage(t *testing.T) {
	agent := newTestAgent()
	agent.model = &loopScriptLLM{responses: []*llmwire.Response{
		{Text: "done", Usage: &llmwire.MessageUsage{PromptTokens: 0}},
	}}
	setTestMessages(agent, buildMessagesWithTokens(1000))

	err := agent.modelStep(t.Context(), &runState{})
	require.NoError(t, err)

	assert.Nil(t, agent.loadContextBaseline(), "a provider that reports zero has measured nothing")

	_, estimated := agent.projectContextSize()
	assert.True(t, estimated)
}

// The second turn of a tool-calling conversation is the one that 400s when the
// first turn's reasoning payload is dropped, so assert it reaches the client.
func TestLoopReplaysReasoningPayloadOnTheNextTurn(t *testing.T) {
	var secondTurn []llmwire.Message

	llmClient := &loopScriptLLM{onCall: func(call int, msgs []llmwire.Message) (*llmwire.Response, error) {
		if call == 1 {
			return &llmwire.Response{
				FinishType:   "tool_calls",
				ToolCalls:    []llmwire.ToolCall{{ID: "tc_1", Name: "read", Arguments: []byte(`{}`)}},
				ReasoningRaw: reasoningBlob,
			}, nil
		}

		secondTurn = msgs

		return &llmwire.Response{Text: "done"}, nil
	}}

	agent := newTestAgent(&stubTool{id: "read", result: "content"})
	agent.model = llmClient

	_, err := runTestLoop(t, agent)
	require.NoError(t, err)

	var assistant *llmwire.Message

	for i := range secondTurn {
		if secondTurn[i].Role == llmwire.RoleAssistant {
			assistant = &secondTurn[i]
			break
		}
	}

	require.NotNil(t, assistant, "the first turn's assistant message must be in the second request")
	assert.JSONEq(t, string(reasoningBlob), string(assistant.ReasoningRaw))
}
