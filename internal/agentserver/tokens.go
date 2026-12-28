package agentserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

type rootKey struct{}

type controlKey struct{}

// Open queues the tree before its token can accept any control command.
func (s *Server) Open(rootID int64, tree sessionwire.Tree) (string, error) {
	data, err := json.Marshal(tree)
	if err != nil {
		return "", fmt.Errorf("encode tree facts: %w", err)
	}

	commands := newControl()
	commands.virtualKeys = tree.VirtualKeys
	commands.enqueue(&agentv1.AttachResponse{Message: &agentv1.AttachResponse_Tree{Tree: data}})
	var raw [32]byte

	// Read terminates the process on entropy failure.
	_, _ = rand.Read(raw[:])
	token := hex.EncodeToString(raw[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	hash := sha256.Sum256([]byte(token))
	s.tokens[hash] = rootID
	s.controls[hash] = commands
	s.current[rootID] = commands

	return token, nil
}

// End invalidates one token and releases its runs and pending requests with err.
func (s *Server) End(token string, err error) {
	hash := sha256.Sum256([]byte(token))

	s.mu.Lock()
	commands := s.controls[hash]
	root := s.tokens[hash]
	delete(s.tokens, hash)
	delete(s.controls, hash)
	s.mu.Unlock()

	if commands != nil {
		commands.end(err)
		s.mu.Lock()
		if commands.attached && s.current[root] == commands {
			delete(s.current, root)
		}
		s.mu.Unlock()
		s.loseRuns(commands, err)
		commands.calls.Wait()
	}
}

func (s *Server) authenticate(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		info, _ := connect.CallInfoForServerContext(ctx)
		token, present := strings.CutPrefix(info.RequestHeader().Get("Authorization"), "Bearer ")

		s.mu.Lock()
		hash := sha256.Sum256([]byte(token))
		root, ok := s.tokens[hash]

		commands := s.controls[hash]
		if present && ok {
			commands.calls.Add(1)
		}
		s.mu.Unlock()

		if !present || !ok {
			return connect.Errorf(connect.CodeUnauthenticated, "the agent's token is not valid")
		}

		ctx = context.WithValue(ctx, rootKey{}, root)
		ctx = context.WithValue(ctx, controlKey{}, commands)

		call := newHandlerCall(commands, spec.Procedure)
		defer call.done()

		ctx = context.WithValue(ctx, callKey{}, call)

		return next(ctx, spec, stream)
	}
}

func (s *Server) caller(ctx context.Context, sessionID int64) (int64, int64, error) {
	record, root, err := s.callerRecord(ctx, sessionID)
	if err != nil {
		return 0, 0, err
	}

	return record.ID, root, nil
}

func (s *Server) callerRecord(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, int64, error) {
	s.joinRun(ctx, sessionID)

	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, 0, callError(err)
	}

	root := record.RootID
	if root == 0 {
		root = record.ID
	}

	if root != ctx.Value(rootKey{}) {
		return nil, 0, connect.Errorf(
			connect.CodePermissionDenied,
			"session %d is outside this agent's tree",
			sessionID,
		)
	}

	return record, root, nil
}

func (s *Server) rootCaller(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error) {
	record, _, err := s.callerRecord(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if err := requireRoot(record); err != nil {
		return nil, err
	}

	return record, nil
}

func requireRoot(record *sessionwire.SessionRecord) error {
	if record.ParentID != 0 {
		return connect.Errorf(connect.CodePermissionDenied, "session %d is a subagent", record.ID)
	}

	return nil
}
