package llm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestOpenRouterNativeSearch_OffForOneRequest(t *testing.T) {
	t.Parallel()
	requests := make(chan map[string]any, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		requests <- body
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	enabled := orClientWithNativeSearch(t, server.URL, true)
	disabled := orClientWithNativeSearch(t, server.URL, false)
	for _, tc := range []struct {
		name            string
		client          *openAICompatibleClient
		off, wantSearch bool
	}{
		{name: "off for this request", client: enabled, off: true},
		{name: "next request retains search", client: enabled, wantSearch: true},
		{name: "cannot enable disabled search", client: disabled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.client.Chat(t.Context(), "", nil, nativeSearchTools(), func(options *llmwire.ChatOptions) {
				options.NativeSearchOff = tc.off
			})
			require.NoError(t, err)
			body := <-requests
			tools, err := json.Marshal(body["tools"])
			require.NoError(t, err)
			if tc.wantSearch {
				assert.Contains(t, string(tools), "openrouter:web_search")
				assert.EqualValues(t, maxNativeSearchToolCalls, body["max_tool_calls"])
			} else {
				assert.NotContains(t, string(tools), "openrouter:web_search")
				assert.NotContains(t, body, "max_tool_calls")
			}
		})
	}
}
