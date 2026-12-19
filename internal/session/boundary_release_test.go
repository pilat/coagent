package session

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type boundaryReleaseEvents struct {
	order *[]string
}

type boundaryReleaseStore struct {
	Store
	order *[]string
}

func TestBoundaryInputReleaseDistinguishesStaleResultsFromHumanRejections(t *testing.T) {
	for _, tc := range []struct {
		name       string
		source     sessionwire.InputSource
		content    string
		attributes map[string]any
		order      []string
		outputs    int
	}{
		{
			name:       "stale call result",
			source:     sessionwire.InputSourceCallResult,
			content:    "stale result",
			attributes: map[string]any{"call_id": "stale-call", "tool_id": "sleep"},
			order:      []string{"commit"},
		},
		{
			name:    "rejected human skill",
			source:  sessionwire.InputSourceUser,
			content: "/skill nosuch",
			order:   []string{"working:false", "commit"},
			outputs: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
			_, err := store.Enqueue(t.Context(), sessionstore.Input{
				SessionID:  s.id,
				Source:     tc.source,
				Content:    tc.content,
				Attributes: tc.attributes,
			})
			require.NoError(t, err)

			var order []string
			s.events = boundaryReleaseEvents{order: &order}
			s.store = &boundaryReleaseStore{
				Store: s.store,
				order: &order,
			}
			_, err = s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			assert.Equal(t, tc.order, order)
			pending, err := store.ListPending(t.Context(), s.id)
			require.NoError(t, err)
			assert.Empty(t, pending)
			outputs, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			assert.Len(t, outputs, tc.outputs)
		})
	}
}

func (e boundaryReleaseEvents) Emit(notification sessionevent.Notification) {
	if notification.Type == sessionevent.NotifyModelWorking {
		working, ok := notification.Attributes[workingAttribute].(bool)
		if ok {
			*e.order = append(*e.order, "working:"+strconv.FormatBool(working))
		}
	}
}

func (s *boundaryReleaseStore) Commit(
	ctx context.Context,
	commit sessionwire.Commit,
) (*sessionwire.CommitResult, error) {
	*s.order = append(*s.order, "commit")

	return s.Store.Commit(ctx, commit)
}
