package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolToolCase struct {
	want protocolToolCall
	call func(context.Context, *agentclient.Client) error
}

func TestSubagentAndOrchestratorCallsActForTheCallingSession(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			owner := &protocolToolOwner{}
			server := New(&protocolStore{}, nil, nil, owner, owner, nil, nil, nil, nil, nil, nil, nil)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1))

			for _, tc := range protocolToolCases() {
				t.Run(tc.want.method, func(t *testing.T) {
					owner.reset()
					require.NoError(t, tc.call(t.Context(), client))
					assert.Equal(t, []protocolToolCall{tc.want}, owner.recorded())
				})
			}
		})
	}
}

func TestSubagentAndOrchestratorErrorsKeepTheirText(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			for _, failure := range []error{
				errors.New("progress 100%: %s %w %%"),
				fmt.Errorf("cancelled at 100%%: %w", context.Canceled),
				fmt.Errorf("deadline at 100%%: %w", context.DeadlineExceeded),
			} {
				t.Run(failure.Error(), func(t *testing.T) {
					owner := &protocolToolOwner{err: failure}
					server := New(&protocolStore{}, nil, nil, owner, owner, nil, nil, nil, nil, nil, nil, nil)
					client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1))

					for _, tc := range protocolToolCases() {
						t.Run(tc.want.method, func(t *testing.T) {
							owner.reset()
							err := tc.call(t.Context(), client)
							require.EqualError(t, err, failure.Error())
							assert.Equal(t, []protocolToolCall{tc.want}, owner.recorded())

							for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
								assert.Equal(t, errors.Is(failure, cause), errors.Is(err, cause))
							}
						})
					}
				})
			}
		})
	}
}

func protocolToolCases() []protocolToolCase {
	spawn := sessionwire.SubagentSpawn{
		ParentID:       2,
		AgentType:      "reviewer",
		AgentModel:     "type-model",
		Prompt:         "work",
		Model:          "fast",
		ReasoningLevel: "high",
		Blocking:       true,
		TaskCallID:     "task-call",
	}

	session := orchestrator.SpawnRequest{
		Project:  "project",
		Worktree: "branch",
		Prompt:   "work",
		Model:    "fast",
		Effort:   "high",
	}

	return []protocolToolCase{
		{
			want: protocolToolCall{method: "LinkPending", caller: 2, callID: "task-call"},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.LinkPending(ctx, 2, "task-call")

				return err
			},
		},
		{
			want: protocolToolCall{method: "Spawn", caller: 2, spawn: spawn},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.Spawn(ctx, spawn)

				return err
			},
		},
		{
			want: protocolToolCall{method: "Result", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.Result(ctx, 2, 31)

				return err
			},
		},
		{
			want: protocolToolCall{
				method: "SendToChild",
				caller: 2,
				target: 31,
				callID: "send-call",
				text:   "follow-up",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.SendToChild(ctx, 2, 31, "send-call", "follow-up")

				return err
			},
		},
		{
			want: protocolToolCall{method: "StopChild", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.StopChild(ctx, 2, 31)

				return err
			},
		},
		{
			want: protocolToolCall{method: "ListSessions", caller: 2, text: "filter"},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.ListSessions(ctx, 2, "filter")

				return err
			},
		},
		{
			want: protocolToolCall{
				method: "SendToSession",
				caller: 2,
				target: 31,
				text:   "message",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.SendToSession(ctx, 2, 31, "message")

				return err
			},
		},
		{
			want: protocolToolCall{method: "SpawnSession", caller: 2, session: session},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.SpawnSession(ctx, 2, session)

				return err
			},
		},
		{
			want: protocolToolCall{
				method: "ReadSession",
				caller: 2,
				target: 31,
				latest: true,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.ReadSession(ctx, 2, 31, true)

				return err
			},
		},
		{
			want: protocolToolCall{method: "Subscribe", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.Subscribe(ctx, 2, 31)

				return err
			},
		},
		{
			want: protocolToolCall{method: "Unsubscribe", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.Unsubscribe(ctx, 2, 31)

				return err
			},
		},
		{
			want: protocolToolCall{method: "StopSession", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.StopSession(ctx, 2, 31)

				return err
			},
		},
		{
			want: protocolToolCall{method: "KillSession", caller: 2, target: 31},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.KillSession(ctx, 2, 31)

				return err
			},
		},
	}
}
