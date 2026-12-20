package agentserver

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestConfigurationPayloadsSurviveTheWire(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			for _, filled := range []bool{false, true} {
				t.Run(map[bool]string{false: "zero", true: "filled"}[filled], func(t *testing.T) {
					owner := &protocolConfiguration{results: []sessionwire.SearchResult{{}}}
					if filled {
						owner.read = "current document 100%: %s %w %%"
						fillPayload(t, reflect.ValueOf(&owner.edit).Elem())
						fillPayload(t, reflect.ValueOf(&owner.results[0]).Elem())
					}

					server := configurationProtocolServer(owner)
					server.OpenRun(2, ModelChoice{Client: &protocolModel{}})
					server.openGrant(2, 1, "/config")
					client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
					document, err := client.ReadConfig(t.Context(), 2)
					require.NoError(t, err)
					assert.Equal(t, owner.read, document)
					result, err := client.EditConfig(t.Context(), 2, "complete document 100%")
					require.NoError(t, err)
					assert.Equal(t, owner.edit, result)
					assert.Equal(t, int64(2), owner.caller)
					assert.Equal(t, "complete document 100%", owner.document)
					results, err := client.SearchWeb(t.Context(), 2, "query 100%", 7)
					require.NoError(t, err)
					assert.Equal(t, owner.results, results)
					assert.Equal(t, "query 100%", owner.query)
					assert.Equal(t, 7, owner.maxResults)
					_, err = client.SearchWeb(t.Context(), 2, "large count", math.MaxInt)
					require.NoError(t, err)
					assert.Equal(t, math.MaxInt, owner.maxResults)
				})
			}
		})
	}
}

func TestConfigurationCallsRefuseSubagentsBeforeTheirOwner(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			owner := &protocolConfiguration{}
			server := configurationProtocolServer(owner)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
			_, err := client.ReadConfig(t.Context(), 3)
			require.EqualError(t, err, "session 3 is a subagent")
			_, err = client.EditConfig(t.Context(), 3, "complete document")
			require.EqualError(t, err, "session 3 is a subagent")
			assert.Zero(t, owner.calls)
			_, err = client.SearchWeb(t.Context(), 3, "query", 0)
			require.NoError(t, err)
			assert.Equal(t, 1, owner.calls)
		})
	}
}

func TestConfigurationErrorsKeepTheirTextAndCancellation(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			for _, failure := range []error{
				errors.New("progress 100%: %s %w %%"),
				fmt.Errorf("cancelled at 100%%: %w", context.Canceled),
				fmt.Errorf("deadline at 100%%: %w", context.DeadlineExceeded),
			} {
				owner := &protocolConfiguration{err: failure}
				server := configurationProtocolServer(owner)
				server.OpenRun(2, ModelChoice{Client: &protocolModel{}})
				server.openGrant(2, 1, "/config")
				client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
				_, readErr := client.ReadConfig(t.Context(), 2)
				_, editErr := client.EditConfig(t.Context(), 2, "complete document")
				_, searchErr := client.SearchWeb(t.Context(), 2, "query", 0)
				for _, err := range []error{readErr, editErr, searchErr} {
					require.EqualError(t, err, failure.Error())
					assert.Equal(t, errors.Is(failure, context.Canceled), errors.Is(err, context.Canceled))
					assert.Equal(
						t,
						errors.Is(failure, context.DeadlineExceeded),
						errors.Is(err, context.DeadlineExceeded),
					)
				}
			}
		})
	}
}

func TestSearchErrorsMaskRegisteredSecretsAndKeepCancellation(t *testing.T) {
	secret := "private-search-credential"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })

	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		for _, overHTTP := range []bool{false, true} {
			owner := &protocolConfiguration{err: fmt.Errorf("provider %s 100%%: %w", secret, cause)}
			server := configurationProtocolServer(owner)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
			_, err := client.SearchWeb(t.Context(), 2, "query", 0)
			require.ErrorIs(t, err, cause)
			assert.NotContains(t, err.Error(), secret)
			assert.Contains(t, err.Error(), "[REDACTED] 100%")
			directContext := context.WithValue(t.Context(), rootKey{}, int64(2))
			_, err = server.WebSearch(directContext, &agentv1.WebSearchRequest{SessionId: 2, Query: "query"})
			require.Error(t, err)
			assert.NotContains(t, err.Error(), secret)
			assert.Equal(t, connect.CodeOf(callError(cause)), connect.CodeOf(err))
		}
	}
}
