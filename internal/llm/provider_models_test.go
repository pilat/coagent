package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestListProviderModels(t *testing.T) {
	t.Parallel()
	key := strings.Repeat("made-up", 3)
	status := http.StatusOK

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("Incorrect API key provided: " + key[:6] + "***" + key[17:]))

			return
		}

		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": r.URL.Path}}})
	}))
	defer server.Close()

	entry := config.ProviderEntry{Driver: driverOpenAI, BaseURL: server.URL + "/v1/", APIKey: key}
	models, err := ListProviderModels(t.Context(), entry)
	require.NoError(t, err)
	assert.Equal(t, []string{"/v1//models"}, models)

	entry.Driver = driverOpenRouter
	models, err = ListProviderModels(t.Context(), entry)
	require.NoError(t, err)
	assert.Equal(t, []string{"/v1//models/user"}, models, "the public list would accept any key")

	wrong := entry
	wrong.APIKey += "x"
	_, err = ListProviderModels(t.Context(), wrong)
	require.EqualError(t, err,
		"the key was refused (401 Unauthorized); check its value in the secrets file, or pick another name")

	status = http.StatusNotFound
	_, err = ListProviderModels(t.Context(), entry)
	require.ErrorContains(t, err, "check the base URL")

	server.Close()
	_, err = ListProviderModels(t.Context(), entry)
	require.ErrorContains(t, err, "no answer")
	assert.NotContains(t, err.Error(), "/v1")
}

func TestListProviderModels_AppendsTheEndpointAsARunDoes(t *testing.T) {
	t.Parallel()
	key := strings.Repeat("invented", 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1", r.URL.Path)
		assert.Equal(t, "region=eu/models", r.URL.RawQuery)
		assert.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	address := strings.Replace(server.URL, "://", "://user:password@", 1) + "/v1?region=eu"
	models, err := ListProviderModels(
		t.Context(),
		config.ProviderEntry{Driver: driverOpenAI, APIKey: key, BaseURL: address},
	)
	require.NoError(t, err)
	assert.Empty(t, models)
}

func TestListProviderModels_AnOpenAIProviderNeedsItsAddress(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := ListProviderModels(ctx, config.ProviderEntry{Driver: driverOpenAI, APIKey: strings.Repeat("invented", 3)})
	require.EqualError(t, err, "the provider has no base URL; enter the address of its API")
}
