package agentserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"connectrpc.com/connect/v2"
)

type rootKey struct{}

// Open replaces a tree's token and keeps only its hash.
func (s *Server) Open(rootID int64) string {
	var raw [32]byte

	// Read terminates the process on entropy failure.
	_, _ = rand.Read(raw[:])
	token := hex.EncodeToString(raw[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, root := range s.tokens {
		if root == rootID {
			delete(s.tokens, hash)
		}
	}

	s.tokens[sha256.Sum256([]byte(token))] = rootID

	return token
}

// End invalidates a tree's token; callers must first join its runners.
func (s *Server) End(rootID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, root := range s.tokens {
		if root == rootID {
			delete(s.tokens, hash)
		}
	}
}

func (s *Server) authenticate(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		info, _ := connect.CallInfoForServerContext(ctx)
		token, present := strings.CutPrefix(info.RequestHeader().Get("Authorization"), "Bearer ")

		s.mu.Lock()
		root, ok := s.tokens[sha256.Sum256([]byte(token))]
		s.mu.Unlock()

		if !present || !ok {
			return connect.Errorf(connect.CodeUnauthenticated, "the agent's token is not valid")
		}

		return next(context.WithValue(ctx, rootKey{}, root), spec, stream)
	}
}

func (s *Server) caller(ctx context.Context, sessionID int64) (int64, int64, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return 0, 0, storeError(err)
	}

	root := record.RootID
	if root == 0 {
		root = record.ID
	}

	if root != ctx.Value(rootKey{}) {
		return 0, 0, connect.Errorf(connect.CodePermissionDenied, "session %d is outside this agent's tree", sessionID)
	}

	return record.ID, root, nil
}
