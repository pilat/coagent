package llm

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func newProtocolBodyClient(t *testing.T, baseURL string, tc protocolBodyCase) Client {
	t.Helper()
	model := config.ModelEntry{
		ID: tc.model, MaxTokens: 1024, ContextWindow: 100000,
		Reasoning: &config.ReasoningSpec{Supported: true, NativeEffort: true, Efforts: []string{"low", "high"}},
	}
	if tc.driver == "responses" {
		client, err := newOpenAIResponsesClient(baseURL, "key", model)
		require.NoError(t, err)

		return client
	}

	entry := config.ProviderEntry{Driver: tc.driver, APIKey: "key", BaseURL: baseURL}
	client, err := newDrivers(nil)[tc.driver].NewClient(entry, model, DriverClientOpts{NativeSearch: true})
	require.NoError(t, err)

	if typed, ok := client.(*anthropicClient); ok {
		typed.client = anthropic.NewClient(
			option.WithAPIKey("key"), option.WithBaseURL(baseURL), option.WithMaxRetries(0),
		)
	}

	return client
}

func captureProtocolBodies(t *testing.T) (*httptest.Server, <-chan []byte) {
	t.Helper()
	bodies := make(chan []byte, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}

		select {
		case bodies <- body:
		default:
			t.Error("unexpected provider request")
		}

		http.Error(w, "stop", http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	return server, bodies
}
