package agentserver

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

type protocolStore struct {
	Store
	mu       sync.Mutex
	sessions map[int64]*sessionwire.SessionRecord
	calls    []string
	commit   sessionwire.Commit
	result   *sessionwire.CommitResult
	inputs   []*sessionwire.InboxInput
	messages []*transcript.Message
	state    *sessionwire.CompletionCheckState
	read     sessionwire.FileReadRecord
	err      error
	root     int64
	onCommit func(context.Context, sessionwire.Commit) (*sessionwire.CommitResult, error)
}

type eventFunc func(int64, sessionevent.Notification)

func (s *protocolStore) GetSession(_ context.Context, id int64) (*sessionwire.SessionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "GetSession")
	if record := s.sessions[id]; record != nil {
		return record, nil
	}

	return &sessionwire.SessionRecord{ID: id, RootID: 1}, nil
}

func (s *protocolStore) Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "Commit")
	s.commit = commit
	if s.onCommit != nil {
		return s.onCommit(ctx, commit)
	}

	if s.result == nil {
		return &sessionwire.CommitResult{}, s.err
	}

	return s.result, s.err
}

func (s *protocolStore) GetProjectWorkDir(context.Context, int64) (string, error) {
	return "/project", s.err
}

func (s *protocolStore) ListPending(context.Context, int64) ([]*sessionwire.InboxInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "ListPending")
	return s.inputs, s.err
}

func (s *protocolStore) LoadActiveMessages(context.Context, int64) ([]*transcript.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "LoadActiveMessages")
	return s.messages, s.err
}

func (s *protocolStore) LoadCompletionCheckState(context.Context, int64) (*sessionwire.CompletionCheckState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "LoadCompletionCheckState")
	return s.state, s.err
}

func (s *protocolStore) HasBackgroundWakeSource(context.Context, int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "HasBackgroundWakeSource")
	return true, s.err
}

func (s *protocolStore) HasPendingBackgroundWait(_ context.Context, caller int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "HasPendingBackgroundWait")
	s.root = caller

	return true, s.err
}

func (s *protocolStore) HasOutstandingResponseRecovery(context.Context, int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "HasOutstandingResponseRecovery")
	return true, s.err
}

func (s *protocolStore) GetChildSessionStats(_ context.Context, root int64) (int, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "GetChildSessionStats")
	s.root = root
	return 2, 3, s.err
}

func (s *protocolStore) GetSessionTreeUsage(_ context.Context, root int64) (int, int, float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "GetSessionTreeUsage")
	s.root = root
	return 4, 5, 0.25, s.err
}

func (s *protocolStore) LookupRead(context.Context, int64, string) (sessionwire.FileReadRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "LookupRead")
	return s.read, true, s.err
}

func (s *protocolStore) RecordRead(_ context.Context, _ int64, _ string, record sessionwire.FileReadRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, "RecordRead")
	s.read = record
	return s.err
}

func (s *protocolStore) recordedCommit() sessionwire.Commit {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commit
}

func (s *protocolStore) recordedRead() sessionwire.FileReadRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read
}

func (s *protocolStore) resetRead() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read = sessionwire.FileReadRecord{}
}

func (s *protocolStore) clearCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls, s.root = nil, 0
}

func (s *protocolStore) recordedCalls() ([]string, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...), s.root
}

func (f eventFunc) Emit(id int64, notification sessionevent.Notification) { f(id, notification) }

func (eventFunc) RunStarted(int64) {}

func protocolTransport(t *testing.T, server *Server, overHTTP bool) connect.Transport {
	t.Helper()
	if !overHTTP {
		return socketTransport(t, server)
	}

	httpServer := httptest.NewServer(server.http.Handler)
	t.Cleanup(httpServer.Close)
	return connecthttp.NewTransport(httpServer.Client(), httpServer.URL,
		connecthttp.WithReadMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithSendMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithCompressors(),
	)
}

func bearerClient(transport connect.Transport, token string) *connect.Client {
	return connect.NewClient(transport, func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			info, _ := connect.CallInfoForClientContext(ctx)
			if token != "" {
				info.RequestHeader().Set("Authorization", "Bearer "+token)
			}

			return next(ctx, spec)
		}
	})
}

func protocolDatabase(t *testing.T) (*sessionstore.Store, *sql.DB, int64, int64) {
	t.Helper()
	ctx := t.Context()
	db, err := migrate.OpenDB(ctx, filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)
	store := sessionstore.NewStore(db)
	project, err := store.GetOrCreateProject(ctx, t.TempDir())
	require.NoError(t, err)
	root := sessionstoretest.BareRoot(t, db, project, "m", "", nil)
	return store, db, project, root
}
