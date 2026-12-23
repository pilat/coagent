package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolBodyCase struct {
	name, driver, model string
	searchOff           bool
	responsesReplay     bool
}

type protocolBodyStore struct{ agentserver.Store }

func TestAgentProtocolPreservesProviderRequestBodies(t *testing.T) {
	for _, tc := range []protocolBodyCase{
		{name: "anthropic", driver: driverAnthropic, model: "claude-x"},
		{name: "responses", driver: "responses", model: "gpt-x", responsesReplay: true},
		{name: "responses foreign reasoning", driver: "responses", model: "gpt-x"},
		{name: "compatible", driver: driverOpenAI, model: "gpt-x"},
		{name: "router anthropic", driver: driverOpenRouter, model: "anthropic/claude-x"},
		{name: "router openai", driver: driverOpenRouter, model: "openai/gpt-x"},
		{name: "router search off", driver: driverOpenRouter, model: "openai/gpt-x", searchOff: true},
	} {
		for _, older := range []bool{false, true} {
			age := "fresh"
			if older {
				age = "stored"
			}

			t.Run(tc.name+"/"+age, func(t *testing.T) {
				assertProtocolProviderBody(t, tc, older)
			})
		}
	}
}

func (protocolBodyStore) GetSession(_ context.Context, id int64) (*sessionwire.SessionRecord, error) {
	return &sessionwire.SessionRecord{ID: id, RootID: 1}, nil
}

func assertProtocolProviderBody(t *testing.T, tc protocolBodyCase, older bool) {
	t.Helper()
	httpServer, bodies := captureProtocolBodies(t)
	client := newProtocolBodyClient(t, httpServer.URL, tc)
	client.SetReasoningLevel("high")
	client.SetSessionID("7:9")
	server := agentserver.New(protocolBodyStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	server.OpenRun(1, agentserver.ModelChoice{Model: tc.model, Effort: "high", Client: client})
	token, err := server.Open(1, sessionwire.Tree{})
	require.NoError(t, err)
	agent := agentclient.New(agentSocketTransport(t, server), token)
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	t.Cleanup(func() {
		require.NoError(t, agent.ReportRunEnd(context.WithoutCancel(t.Context()), 1, sessionwire.RunEnd{}))
		_, err := run.Wait(context.WithoutCancel(t.Context()))
		require.NoError(t, err)
	})
	remote := agent.Model(1)
	request := protocolConversation(tc.model, older, tc.responsesReplay)
	request.Options.NativeSearchOff = tc.searchOff
	require.Contains(t, request.Messages[0].Content, "\u2028")

	_, err = client.Chat(
		t.Context(),
		request.System,
		request.Messages,
		request.Tools,
		func(options *llmwire.ChatOptions) {
			*options = request.Options
		},
	)
	require.ErrorContains(t, err, "stop")

	request = protocolConversation(tc.model, older, tc.responsesReplay)
	request.Options.NativeSearchOff = tc.searchOff
	_, err = remote.Chat(t.Context(), request)
	require.ErrorContains(t, err, "stop")
	require.Len(t, bodies, 2)
	before, after := <-bodies, <-bodies
	require.NotEmpty(t, before)
	assert.Equal(t, string(before), string(after))
	assertProtocolBodyContents(t, before, tc, older)
}

func assertProtocolBodyContents(t *testing.T, body []byte, tc protocolBodyCase, older bool) {
	t.Helper()
	var decoded map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &decoded))
	text := string(body)
	png := protocolMessages(tc.model, older, false)[0].Images[0].Data
	assert.Equal(t, 2, strings.Count(text, base64.StdEncoding.EncodeToString(png)))
	assert.Contains(t, text, llmwire.ImagePlaceholder(llmwire.ImageOmitReasonUnreadable))
	assert.Contains(t, text, llmwire.ImagePlaceholder(llmwire.ImageOmitReasonNoVision))
	assert.Contains(t, text, `\u2028`)
	assert.NotContains(t, text, "nilparams")
	assert.NotContains(t, text, "emptyparams")
	assert.Contains(t, text, "nullparams")
	if tc.driver != driverAnthropic {
		assert.Contains(t, text, "12345678901234567890")
	}

	key := "max_tokens"
	if tc.driver == "responses" {
		key = "max_output_tokens"
	}

	assert.JSONEq(t, "300", string(decoded[key]))
	assertProtocolReasoning(t, text, tc, older)
	if tc.driver == driverOpenRouter {
		assert.Equal(t, !tc.searchOff, strings.Contains(text, "openrouter:web_search"))
	}
}

func assertProtocolReasoning(t *testing.T, text string, tc protocolBodyCase, older bool) {
	t.Helper()
	if tc.driver == driverOpenAI || (tc.driver == "responses" && !tc.responsesReplay) {
		assert.NotContains(t, text, "signature")

		return
	}

	signature := `"signature":"sig=="`
	if older {
		signature = `"signature":"s"`
	}

	if tc.driver == "responses" {
		signature = strings.Replace(signature, "signature", "encrypted_content", 1)
	}

	assert.Contains(t, text, signature)
}
