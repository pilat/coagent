package llm

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestCheckGoogleAccount_TheDeadlineBoundsASilentTokenEndpoint(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	}))
	defer func() {
		close(release)
		server.Close()
	}()
	path := serviceAccountFile(t, server.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- checkGoogleAccount(ctx, config.ProviderEntry{SAFile: path}) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the token request never reached the local server")
	}
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("the account check ignored its deadline")
	}
}

func TestGoogleAccount_AnOAuthClientFileIsRefusedForChecksAndRuns(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "oauth-client.json")
	clientID, clientSecret := strings.Repeat("client", 3), strings.Repeat("unused", 3)
	data, err := json.Marshal(map[string]any{"installed": map[string]any{
		"client_id":     clientID,
		"client_secret": clientSecret,
		"auth_uri":      "https://example.com/auth",
		"token_uri":     "https://example.com/" + t.Name(),
		"redirect_uris": []string{"http://localhost"},
	}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	entry := config.ProviderEntry{Driver: driverGoogleSA, BaseURL: "https://example.com/v1", SAFile: path}
	assert.NotPanics(t, func() {
		_, err = ListProviderModels(t.Context(), entry)
		assert.EqualError(t, err, "the service account file cannot be read or is not one; check its path on the server")
	})
	_, err = (&googleSADriver{}).NewClient(entry, config.ModelEntry{ID: "one"}, DriverClientOpts{})
	require.Error(t, err)
}

func serviceAccountFile(t *testing.T, tokenURI string) string {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(private),
	})
	data, err := json.Marshal(map[string]string{
		"type":         "service_account",
		"client_email": "test@example.com",
		"token_uri":    tokenURI,
		"private_key":  string(encoded),
	})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "account.json")
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return path
}
