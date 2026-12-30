package llm

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"golang.org/x/oauth2"

	"github.com/pilat/coagent/internal/catalog"
	"github.com/pilat/coagent/internal/config"
)

const (
	providerModelsTimeout  = 15 * time.Second
	maxProviderModelsBytes = 16 << 20
	anthropicModelsPage    = 1000

	checkAddress        = "check the address and that the service runs; the server itself makes the call"
	invalidProviderList = "the address answers, but not as this kind of provider; check the base URL, it usually ends in /v1"
)

// CheckCatalog resolves the models of a configuration that is not in use yet, as a start with it would.
func CheckCatalog(ctx context.Context, cfg *config.Config) error {
	// A fresh fetcher: the shared one remembers a failed download for the life of the process.
	return enrichWithResolutions(ctx, cfg, newDrivers(catalog.New()), catalog.LoadResolutions(ctx))
}

// ListProviderModels checks access without a completion. Errors never quote a provider's answer,
// which may repeat part of the key; they name the failure and the next step.
func ListProviderModels(ctx context.Context, entry config.ProviderEntry) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, providerModelsTimeout)
	defer cancel()

	switch entry.Driver {
	case driverAnthropic:
		return listAnthropicModels(ctx, entry)
	case driverOpenAI:
		return listOpenAIModels(ctx, entry, "/models")
	case driverOpenRouter:
		// OpenRouter serves /models to anybody; only this list needs a valid key.
		return listOpenAIModels(ctx, entry, "/models/user")
	case driverGoogleSA:
		return nil, checkGoogleAccount(ctx, entry)
	default:
		return nil, errors.New("the provider kind is not supported; choose another kind")
	}
}

func listAnthropicModels(ctx context.Context, entry config.ProviderEntry) ([]string, error) {
	client := anthropic.NewClient(option.WithAPIKey(entry.APIKey), option.WithMaxRetries(0))

	page, err := client.Models.List(ctx, anthropic.ModelListParams{Limit: anthropic.Int(anthropicModelsPage)})
	if refused, ok := errors.AsType[*anthropic.Error](err); ok {
		return nil, providerStatusError(refused.StatusCode)
	}

	if err != nil {
		return nil, providerNetworkError(err)
	}

	if page == nil || page.Data == nil {
		return nil, errors.New(invalidProviderList)
	}

	ids := make([]string, 0, len(page.Data))
	for _, model := range page.Data {
		if model.ID == "" {
			return nil, errors.New(invalidProviderList)
		}

		ids = append(ids, model.ID)
	}

	return ids, nil
}

func listOpenAIModels(ctx context.Context, entry config.ProviderEntry, path string) ([]string, error) {
	if entry.BaseURL == "" {
		return nil, errors.New("the provider has no base URL; enter the address of its API")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.BaseURL+path, http.NoBody)
	if err != nil {
		return nil, errors.New("the base URL is not an address; check the base URL")
	}

	request.Header.Set("Authorization", "Bearer "+entry.APIKey)

	response, err := (&http.Client{}).Do(request)
	if err != nil {
		return nil, providerNetworkError(err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, providerStatusError(response.StatusCode)
	}

	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	if err := json.NewDecoder(io.LimitReader(response.Body, maxProviderModelsBytes)).
		Decode(&list); err != nil ||
		list.Data == nil {
		return nil, errors.New(invalidProviderList)
	}

	ids := make([]string, 0, len(list.Data))
	for _, model := range list.Data {
		if model.ID == "" {
			return nil, errors.New("the address answers without model ids; check the base URL, it usually ends in /v1")
		}

		ids = append(ids, model.ID)
	}

	return ids, nil
}

// checkGoogleAccount proves the account only: Google's OpenAI endpoint has no list of models.
func checkGoogleAccount(ctx context.Context, entry config.ProviderEntry) error {
	if deadline, ok := ctx.Deadline(); ok {
		client := &http.Client{Timeout: max(time.Until(deadline), time.Nanosecond)}
		ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	}

	source, err := newGoogleTokenSource(ctx, entry.SAFile)
	if err != nil {
		return errors.New("the service account file cannot be read or is not one; check its path on the server")
	}

	if _, err := source.Token(); err != nil {
		return errors.New(
			"the service account was refused by Google, or Google cannot be reached; check the file and the server's network",
		)
	}

	return nil
}

func providerStatusError(status int) error {
	answer := fmt.Sprintf("%d %s", status, http.StatusText(status))

	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("the key was refused (%s); check its value in the secrets file, or pick another name", answer)
	case http.StatusNotFound:
		return fmt.Errorf(
			"the address answers %s, not as this kind of provider; check the base URL, it usually ends in /v1", answer)
	default:
		return fmt.Errorf("the provider answered %s; try again later", answer)
	}
}

// providerNetworkError names the failure in our own words: the library's text can quote the address or the answer.
func providerNetworkError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("no answer within %s; "+checkAddress, providerModelsTimeout)
	}

	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return errors.New("the host name of the base URL is not known; check the base URL")
	}

	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return errors.New("the server does not trust the certificate of this address; check the base URL")
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return errors.New("no answer: connection refused; " + checkAddress)
	}

	return errors.New("no answer at the base URL; " + checkAddress)
}
