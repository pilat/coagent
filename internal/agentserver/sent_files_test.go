package agentserver

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func TestCheckSentFile(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(fmt.Sprintf("HTTP=%t", overHTTP), func(t *testing.T) {
			store, db, project, root := protocolDatabase(t)
			foreign := sessionstoretest.BareRoot(t, db, project, "m", "", nil)
			server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			token := openTestTree(t, server, root)
			transport := protocolTransport(t, server, overHTTP)
			client := agentv1connect.NewSentFileServiceClient(bearerClient(transport, token))
			const registered = "made-up-stream-secret"

			for _, tc := range []struct {
				name   string
				values []string
				parts  []string
				found  bool
			}{
				{name: "no secret", values: []string{registered}, parts: []string{"ordinary bytes"}},
				{name: "empty bytes", values: []string{registered}, parts: []string{""}},
				{name: "inside part", values: []string{registered}, parts: []string{"before " + registered + " after"}, found: true},
				{name: "three small parts", values: []string{registered}, parts: []string{registered[:2], registered[2:4], registered[4:]}, found: true},
				{
					name: "short overlapping secret", values: []string{"short-secret", "prefix-short-secret-suffix"},
					parts: []string{"short-", "secret"}, found: true,
				},
				{
					name: "long overlapping secret", values: []string{"short-secret", "prefix-short-secret-suffix"},
					parts: []string{"prefix-short", "-secret-suffix"}, found: true,
				},
				{name: "empty registry", parts: []string{registered}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					logger.SetRedactedValues(tc.values)
					t.Cleanup(func() { logger.SetRedactedValues(nil) })
					assert.Equal(t, tc.found, checkSentParts(t, client, root, tc.parts))
				})
			}

			for split := 1; split < len(registered); split++ {
				t.Run(fmt.Sprintf("split at byte %d", split), func(t *testing.T) {
					logger.SetRedactedValues([]string{registered})
					t.Cleanup(func() { logger.SetRedactedValues(nil) })
					assert.True(
						t,
						checkSentParts(
							t,
							client,
							root,
							[]string{"before " + registered[:split], registered[split:] + " after"},
						),
					)
				})
			}

			t.Run("client chunk boundary", func(t *testing.T) {
				logger.SetRedactedValues([]string{registered})
				t.Cleanup(func() { logger.SetRedactedValues(nil) })
				content := strings.Repeat("x", (1<<20)-len(registered)/2) + registered + " after"
				found, err := agentclient.New(transport, token).SentFileHasSecret(t.Context(), root, []byte(content))
				require.NoError(t, err)
				assert.True(t, found)
			})

			t.Run("another tree", func(t *testing.T) {
				stream, err := client.CheckSentFile(t.Context())
				require.NoError(t, err)
				_ = stream.Send(&agentv1.CheckSentFileRequest{SessionId: foreign, Content: []byte("ordinary bytes")})
				_, err = stream.CloseAndReceive()
				require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

				_, err = agentclient.New(transport, token).SentFileHasSecret(
					t.Context(), foreign, []byte(strings.Repeat("x", 2<<20)),
				)
				require.EqualError(t, err, fmt.Sprintf("session %d is outside this agent's tree", foreign))
			})

			t.Run("cancelled call", func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				_, err := agentclient.New(transport, token).SentFileHasSecret(ctx, root, []byte("ordinary bytes"))
				require.ErrorIs(t, err, context.Canceled)
			})

			t.Run("expired call", func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 0)
				defer cancel()
				_, err := agentclient.New(transport, token).SentFileHasSecret(ctx, root, []byte("ordinary bytes"))
				require.ErrorIs(t, err, context.DeadlineExceeded)
			})

			t.Run("cancelled during stream", func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				stream, err := client.CheckSentFile(ctx)
				require.NoError(t, err)
				require.NoError(
					t,
					stream.Send(&agentv1.CheckSentFileRequest{SessionId: root, Content: []byte("ordinary bytes")}),
				)
				cancel()
				_, err = stream.CloseAndReceive()
				assert.Error(t, err)
			})
		})
	}
}

func checkSentParts(
	t *testing.T,
	client agentv1connect.SentFileServiceClient,
	sessionID int64,
	parts []string,
) bool {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.CheckSentFile(ctx)
	require.NoError(t, err)

	for i, part := range parts {
		id := int64(0)
		if i == 0 {
			id = sessionID
		}

		require.NoError(t, stream.Send(&agentv1.CheckSentFileRequest{SessionId: id, Content: []byte(part)}))
	}

	result, err := stream.CloseAndReceive()
	require.NoError(t, err)

	return result.GetContainsSecret()
}
