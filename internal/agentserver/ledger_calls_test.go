package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLedgerCallsActForTheCallingSession(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			record := &sessionwire.SessionRecord{
				ID:        2,
				ProjectID: 7,
			}
			owner := &protocolLedgers{}
			server := newProtocolLedgerServer(record, owner)
			server.OpenRun(record.ID, ModelChoice{Client: &protocolModel{}})
			store, ok := server.store.(*protocolLedgerStore)
			require.True(t, ok)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, record.ID))

			for _, tc := range protocolLedgerCases(record) {
				t.Run(tc.name, func(t *testing.T) {
					server.openGrant(record.ID, 1, tc.command)
					owner.reset()
					store.clearCalls()
					require.NoError(t, tc.call(t.Context(), client))
					assert.Equal(t, []protocolLedgerCall{tc.want}, owner.recorded())
					calls, _ := store.recordedCalls()
					wantCalls := []string{"GetSession"}
					if tc.command == "/config" {
						wantCalls = append(wantCalls, "Commit")
					}
					assert.Equal(t, wantCalls, calls)
				})
			}
		})
	}
}

func TestLedgerErrorsKeepTheirText(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			for _, failure := range []error{
				errors.New("progress 100%: %s %w %%"),
				fmt.Errorf("cancelled at 100%%: %w", context.Canceled),
				fmt.Errorf("deadline at 100%%: %w", context.DeadlineExceeded),
			} {
				t.Run(failure.Error(), func(t *testing.T) {
					record := &sessionwire.SessionRecord{
						ID:        2,
						ProjectID: 7,
					}
					owner := &protocolLedgers{err: failure}
					server := newProtocolLedgerServer(record, owner)
					server.OpenRun(record.ID, ModelChoice{Client: &protocolModel{}})
					client := agentclient.New(
						protocolTransport(t, server, overHTTP),
						openTestTree(t, server, record.ID),
					)

					for _, tc := range protocolLedgerCases(record) {
						t.Run(tc.name, func(t *testing.T) {
							server.openGrant(record.ID, 1, tc.command)
							owner.reset()
							err := tc.call(t.Context(), client)
							require.EqualError(t, err, failure.Error())
							assert.Equal(t, []protocolLedgerCall{tc.want}, owner.recorded())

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

func newProtocolLedgerServer(record *sessionwire.SessionRecord, owner *protocolLedgers) *Server {
	store := &protocolLedgerStore{
		protocolStore: &protocolStore{
			sessions: map[int64]*sessionwire.SessionRecord{record.ID: record},
		},
		owner: owner,
	}

	return New(store, nil, nil, nil, nil, owner, owner, owner, owner, nil, nil, nil)
}
