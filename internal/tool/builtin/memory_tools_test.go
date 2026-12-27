package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type fakeCuratedStore struct {
	listCalls       int
	saveID          int64
	saveErr         error
	saved           []string
	deleted         []int64
	deletedSessions []int64
	deleteErr       error
	remaining       []sessionwire.Memory
	listErr         error
}

var _ Memories = (*fakeCuratedStore)(nil)

func (s *fakeCuratedStore) SaveMemory(_ context.Context, _ int64, text string) (int64, error) {
	s.saved = append(s.saved, text)
	return s.saveID, s.saveErr
}

func (s *fakeCuratedStore) DeleteMemory(_ context.Context, sessionID, id int64) error {
	s.deleted = append(s.deleted, id)
	s.deletedSessions = append(s.deletedSessions, sessionID)

	return s.deleteErr
}

func (s *fakeCuratedStore) ListMemories(_ context.Context, _ int64) ([]sessionwire.Memory, error) {
	s.listCalls++

	return s.remaining, s.listErr
}

func TestMemoryDeleteSurfacesTheLedgerRefusal(t *testing.T) {
	f := newLedgerFixture(t.Context(), t)
	pidB, err := f.sessions.GetOrCreateProject(t.Context(), t.TempDir())
	require.NoError(t, err)
	sessionB := sessionstoretest.BareRoot(t, f.db, pidB, "model", "", nil)
	store := f.ledgers
	idB, err := store.SaveMemory(context.Background(), sessionB, "memory for B")
	require.NoError(t, err)
	raw, err := json.Marshal(memoryDeleteParams{ID: idB})
	require.NoError(t, err)
	_, err = NewMemoryDeleteTool(store, f.rootID).Execute(context.Background(), raw)
	require.EqualError(t, err, fmt.Sprintf("delete memory: memory %d not found", idB))
	remaining, err := store.ListMemories(context.Background(), sessionB)
	require.NoError(t, err)
	require.Len(t, remaining, 1, "project B's memory must survive")
}

func TestMemorySaveTextLengthBoundary(t *testing.T) {
	tests := []struct {
		name      string
		length    int
		wantSaved bool
		wantText  string
	}{
		{
			name:      "exactly at the cap is saved",
			length:    sessionwire.MemoryMaxTextLen,
			wantSaved: true,
			wantText:  "Saved memory 7",
		},
		{
			name:      "one over the cap is refused",
			length:    sessionwire.MemoryMaxTextLen + 1,
			wantSaved: false,
			wantText:  "Text too long",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeCuratedStore{saveID: 7}
			saveTool := NewMemorySaveTool(store, 1)

			raw, err := json.Marshal(memorySaveParams{Text: strings.Repeat("m", tt.length)})
			require.NoError(t, err)

			result, err := saveTool.Execute(context.Background(), raw)
			require.NoError(t, err)

			assert.Contains(t, result.Output, tt.wantText)
			assert.Equal(t, tt.wantSaved, len(store.saved) == 1)
		})
	}
}

func TestMemorySaveCountBoundary(t *testing.T) {
	tests := []struct {
		name      string
		count     int
		wantSaved bool
		wantText  string
	}{
		{
			name:      "one below the cap is saved",
			count:     sessionwire.MemoryMaxCount - 1,
			wantSaved: true,
			wantText:  "(50/50)",
		},
		{
			name:      "at the cap is refused",
			count:     sessionwire.MemoryMaxCount,
			wantSaved: false,
			wantText:  "Memory limit reached (50/50)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeCuratedStore{remaining: make([]sessionwire.Memory, tt.count), saveID: 3}

			saveTool := NewMemorySaveTool(store, 1)

			result, err := saveTool.Execute(context.Background(), json.RawMessage(`{"text":"note"}`))
			require.NoError(t, err)

			assert.Contains(t, result.Output, tt.wantText)
			assert.Equal(t, tt.wantSaved, len(store.saved) == 1)
			assert.Equal(t, 1, store.listCalls)
		})
	}
}

func TestMemorySaveSurfacesStoreErrors(t *testing.T) {
	tests := []struct {
		name    string
		store   *fakeCuratedStore
		raw     string
		wantErr string
	}{
		{name: "malformed json", store: &fakeCuratedStore{}, raw: `{`, wantErr: "invalid parameters"},
		{name: "empty text", store: &fakeCuratedStore{}, raw: `{"text":""}`, wantErr: "text is required"},
		{
			name:    "count fails",
			store:   &fakeCuratedStore{listErr: errors.New("db down")},
			raw:     `{"text":"note"}`,
			wantErr: "count memories: db down",
		},
		{
			name:    "save fails",
			store:   &fakeCuratedStore{saveErr: errors.New("disk full")},
			raw:     `{"text":"note"}`,
			wantErr: "save memory: disk full",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewMemorySaveTool(tt.store, 1).Execute(context.Background(), json.RawMessage(tt.raw))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestMemoryDeleteListsRemaining(t *testing.T) {
	store := &fakeCuratedStore{remaining: []sessionwire.Memory{{ID: 2, Text: "kept"}}}

	result, err := NewMemoryDeleteTool(store, 42).
		Execute(context.Background(), json.RawMessage(`{"id":5}`))
	require.NoError(t, err)

	assert.Equal(t, []int64{5}, store.deleted)
	assert.Equal(t, []int64{42}, store.deletedSessions, "the delete must carry the calling session")
	assert.Equal(t, 1, store.listCalls)
	assert.Equal(t, "Deleted memory 5. Remaining memories (1):\n- [2] kept\n", result.Output)
}

func TestMemoryDeleteReportsEmptyRemainder(t *testing.T) {
	result, err := NewMemoryDeleteTool(&fakeCuratedStore{}, 1).
		Execute(context.Background(), json.RawMessage(`{"id":5}`))
	require.NoError(t, err)

	assert.Equal(t, "Deleted memory 5. Remaining memories (0):\n(none)", result.Output)
}

func TestMemoryDeleteReportsListFailureWithoutFailingTheDelete(t *testing.T) {
	store := &fakeCuratedStore{listErr: errors.New("db down")}

	result, err := NewMemoryDeleteTool(store, 1).
		Execute(context.Background(), json.RawMessage(`{"id":5}`))
	require.NoError(t, err)

	assert.Equal(t, []int64{5}, store.deleted)
	assert.Contains(t, result.Output, "Deleted memory 5. (Could not list remaining: db down)")
}

func TestMemoryDeleteSurfacesErrors(t *testing.T) {
	tests := []struct {
		name    string
		store   *fakeCuratedStore
		raw     string
		wantErr string
	}{
		{name: "malformed json", store: &fakeCuratedStore{}, raw: `{`, wantErr: "invalid parameters"},
		{name: "missing id", store: &fakeCuratedStore{}, raw: `{"id":0}`, wantErr: "id is required"},
		{
			name:    "delete fails",
			store:   &fakeCuratedStore{deleteErr: errors.New("locked")},
			raw:     `{"id":9}`,
			wantErr: "delete memory: locked",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewMemoryDeleteTool(tt.store, 1).Execute(context.Background(), json.RawMessage(tt.raw))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}
