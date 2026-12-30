package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestListProviderModels_UntrustedFailuresHaveOnlyOurWords(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"redirect", "not HTTP", "timeout", "not JSON", "not a list", "bad id"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			private := strings.Repeat("invented", 3)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch kind {
				case "redirect":
					w.Header().Set("Location", "http://%"+private)
					w.WriteHeader(http.StatusFound)
				case "not HTTP":
					hijacker, ok := w.(http.Hijacker)
					require.True(t, ok)
					conn, _, err := hijacker.Hijack()
					require.NoError(t, err)
					_, _ = fmt.Fprint(conn, private+"\r\n\r\n")
					_ = conn.Close()
				case "timeout":
					<-r.Context().Done()
				case "not JSON":
					_, _ = fmt.Fprint(w, private)
				case "not a list":
					_, _ = fmt.Fprintf(w, `{"message":%q}`, private)
				case "bad id":
					_, _ = fmt.Fprint(w, `{"data":[{}]}`)
				}
			}))
			defer server.Close()
			ctx := t.Context()
			if kind == "timeout" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 30*time.Millisecond)
				defer cancel()
			}
			_, err := ListProviderModels(
				ctx,
				config.ProviderEntry{Driver: driverOpenAI, BaseURL: server.URL, APIKey: private},
			)
			require.Error(t, err)
			_, advice, ok := strings.Cut(err.Error(), ";")
			assert.True(t, ok)
			assert.NotEmpty(t, strings.TrimSpace(advice))
			assert.NotContains(t, err.Error(), private)
			assert.NotContains(t, err.Error(), server.URL)
		})
	}
}

func TestListProviderModels_AnthropicUsesOneSDKPageWithoutRetries(t *testing.T) {
	key := strings.Repeat("invented", 3)
	status, calls := http.StatusOK, 0
	reply := `{"data":[{"id":"claude-one","type":"model","display_name":"One","created_at":"2026-01-01T00:00:00Z"}],"has_more":true,"last_id":"claude-one","first_id":"claude-one"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "/v1/models", r.URL.Path)
		assert.Equal(t, "1000", r.URL.Query().Get("limit"))
		assert.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":"authentication_error","message":%q}}`, key[:6])
			return
		}
		_, _ = fmt.Fprint(w, reply)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	entry := config.ProviderEntry{Driver: driverAnthropic, APIKey: key}
	ids, err := ListProviderModels(t.Context(), entry)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude-one"}, ids)
	assert.Equal(t, 1, calls)
	status = http.StatusUnauthorized
	_, err = ListProviderModels(t.Context(), entry)
	require.EqualError(
		t,
		err,
		"the key was refused (401 Unauthorized); check its value in the secrets file, or pick another name",
	)
	assert.Equal(t, 2, calls)
	status = http.StatusServiceUnavailable
	_, err = ListProviderModels(t.Context(), entry)
	require.ErrorContains(t, err, "; try again later")
	assert.Equal(t, 3, calls)
	status, reply = http.StatusOK, `{}`
	_, err = ListProviderModels(t.Context(), entry)
	require.ErrorContains(t, err, "; check the base URL")
	assert.Equal(t, 4, calls)
}

func TestListProviderModels_MissingAccountDoesNotQuoteThePath(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "not-an-account.json")
	_, err := ListProviderModels(t.Context(), config.ProviderEntry{Driver: driverGoogleSA, SAFile: path})
	require.EqualError(t, err, "the service account file cannot be read or is not one; check its path on the server")
	assert.NotContains(t, err.Error(), path)
}

func TestCheckCatalog_AFailedFetchDoesNotPoisonTheNextCheck(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	status := http.StatusServiceUnavailable
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/models", r.URL.Path)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, fakeOpenRouterBody)
	}))
	defer server.Close()
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{
		Providers: map[string]config.ProviderEntry{"router": {Driver: driverOpenRouter, BaseURL: server.URL}},
		Models:    []config.ModelEntry{{ID: "anthropic/claude-opus-5", Provider: "router"}},
	}}
	require.ErrorContains(t, CheckCatalog(t.Context(), cfg), "catalog unavailable")
	status = http.StatusOK
	require.NoError(t, CheckCatalog(t.Context(), cfg))
	assert.Equal(t, 900000, cfg.UnifiedConfig.Models[0].ContextWindow)
	status = http.StatusServiceUnavailable
	require.NoError(t, CheckCatalog(t.Context(), cfg), "the validated disk copy remains usable")
}
