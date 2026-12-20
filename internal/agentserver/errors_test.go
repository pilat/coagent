package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStoreErrorsKeepTheirText(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		identity bool
	}{
		{name: "input resolved", err: sessionwire.ErrInputResolved, identity: true},
		{name: "process missing", err: sessionwire.ErrProcessNotFound, identity: true},
		{name: "cancelled", err: context.Canceled, identity: true},
		{name: "deadline", err: context.DeadlineExceeded, identity: true},
		{name: "stopping", err: sessionstore.ErrSessionStopping},
		{name: "output conflict", err: sessionstore.ErrOutputConflict},
		{name: "completion conflict", err: sessionstore.ErrCompletionCheckConflict},
		{name: "percent signs", err: errors.New("progress 100%: %s %w %%")},
	}
	for _, overHTTP := range []bool{false, true} {
		transport := map[bool]string{false: "inprocess", true: "http"}[overHTTP]
		for _, tc := range cases {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				wrapped := fmt.Errorf("history operation: %w", tc.err)
				server := New(&protocolStore{err: wrapped}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 1))
				_, commitErr := client.Commit(t.Context(), sessionwire.Commit{SessionID: 1})
				_, _, readErr := client.LookupRead(t.Context(), 1, "file")
				recordErr := client.RecordRead(t.Context(), 1, "file", sessionwire.FileReadRecord{})
				for _, err := range []error{commitErr, readErr, recordErr} {
					require.EqualError(t, err, wrapped.Error())
					if tc.identity {
						assert.ErrorIs(t, err, tc.err)
					} else {
						assert.NotErrorIs(t, err, tc.err)
					}
				}
			})
		}
	}
}
