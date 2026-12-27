package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type runModelAgent struct {
	agent.Server
	requests *[]llmwire.Request
}

type runModelRecorder struct {
	model    session.Model
	requests *[]llmwire.Request
}

type runModelCase struct {
	name, recordedModel, recordedEffort, model, effort string
}

type runModelStore struct{ agentserver.Store }

func TestOpenSessionUsesTheGrantedModelChoice(t *testing.T) {
	for _, tc := range []runModelCase{
		{name: "ordinary", recordedModel: "fake-model", recordedEffort: "high", model: "fake-model", effort: "high"},
		{name: "empty effort", recordedModel: "fake-model", model: "fake-model", effort: "medium"},
		{name: "empty model", recordedEffort: "low", model: "fake-model", effort: "low"},
		{name: "removed model", recordedModel: "removed", recordedEffort: "low", model: "fake-model", effort: "low"},
		{name: "no effort levels", recordedModel: "plain-model", model: "plain-model", effort: "medium"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRunModelChoice(t, tc)
		})
	}
}

func TestPrepareClientInput_RunsARemovedModelOnTheDefault(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{
		Providers: map[string]config.ProviderEntry{
			"fixture": {Driver: "openrouter", BaseURL: "http://127.0.0.1:1", APIKey: "test-key"},
		},
		Models: []config.ModelEntry{{ID: "default", Provider: "fixture"}, {ID: "other", Provider: "fixture"}},
	}}
	s := &Service{
		config: cfg,
		agents: &treeAgents{
			server: agentserver.New(runModelStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil),
		},
	}
	token, err := s.agents.server.Open(1, sessionwire.Tree{})
	require.NoError(t, err)
	agent := agentclient.New(testAgentTransport(t, s.agents.server), token)

	for stored, want := range map[string]string{"removed": "default", "other": "other", "": "default"} {
		record := &sessionwire.SessionRecord{ID: 1, Model: stored}
		choice, err := s.openModel(t.Context(), record)
		require.NoError(t, err)
		assert.Equal(t, want, choice.Model, stored)
		assert.Equal(t, stored, record.Model, "the record keeps its model")
		s.agents.server.Activate(1, sessionwire.Opening{Record: record}, false, true)
		require.NoError(t, agent.ReportRunEnd(t.Context(), record.ID, sessionwire.RunEnd{}))
	}
}

func (runModelStore) GetSession(_ context.Context, id int64) (*sessionwire.SessionRecord, error) {
	return &sessionwire.SessionRecord{
		ID:     id,
		RootID: 1,
	}, nil
}

func TestOpenModelWithoutConfiguredModelsKeepsItsError(t *testing.T) {
	for _, tc := range []struct {
		name, model, want string
		unified           *config.UnifiedConfig
	}{
		{name: "no unified config", model: "missing", want: "create LLM client: no unified config loaded"},
		{name: "empty catalog", unified: &config.UnifiedConfig{}, want: "create LLM client: no model configured"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Service{config: &config.Config{Model: tc.model, UnifiedConfig: tc.unified}}
			_, err := s.openModel(t.Context(), &sessionwire.SessionRecord{ID: 1})
			require.EqualError(t, err, tc.want)
		})
	}
}

func (a *runModelAgent) Model(id int64) session.Model {
	return &runModelRecorder{model: a.Server.Model(id), requests: a.requests}
}

func (r *runModelRecorder) Chat(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
	*r.requests = append(*r.requests, request)

	return r.model.Chat(ctx, request)
}

func assertRunModelChoice(t *testing.T, tc runModelCase) {
	t.Helper()
	h := newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
		cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
			reasoningModelEntry("fake-model", []string{"low", "medium", "high"}, "high"),
			{ID: "plain-model", ContextWindow: 200000},
		}}
	}})
	var requests []llmwire.Request
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &runModelAgent{Server: server, requests: &requests}
	}
	root := h.createRoot(nil)
	require.NoError(t, h.store.UpdateSessionModel(h.ctx, root, tc.recordedModel, tc.recordedEffort))
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: root, Source: sessionwire.InputSourceUser, Content: "answer using the granted choice",
	})
	require.NoError(t, err)
	core, logs := observer.New(zap.WarnLevel)
	ctx := logger.ToContext(h.ctx, zap.New(core))
	run, _, err := h.mgr.activateRun(ctx, &runner{
		sessionID: root,
		workDir:   h.workDir(),
	})
	require.NoError(t, err)
	result, err := run.Wait(ctx)
	require.NoError(t, err)
	require.Empty(t, result.RunError, "the server must accept the model and effort its run names")
	require.Empty(t, result.OpenError)
	assert.True(t, result.Answered)
	assert.Equal(t, "done", lastAssistantTextDTO(h.messages(root)))
	require.NotEmpty(t, requests)

	for _, request := range requests {
		assert.Equal(t, tc.model, request.Model)
		assert.Equal(t, tc.effort, request.Effort)
	}

	assertRunModelWarning(t, logs, root, tc)
}

func assertRunModelWarning(t *testing.T, logs *observer.ObservedLogs, root int64, tc runModelCase) {
	t.Helper()
	warnings := logs.FilterMessage("recorded_model_not_configured").All()
	if tc.recordedModel == "removed" {
		require.Len(t, warnings, 1)
		assert.Equal(t, "session.model", warnings[0].LoggerName)
		assert.Equal(t, map[string]any{
			"session_id": root, "recorded": tc.recordedModel, "running": tc.model,
		}, warnings[0].ContextMap())
	} else {
		assert.Empty(t, warnings)
	}
}
