package daemon

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"github.com/pilat/coagent/internal/transcript"
)

// idlePartsCache keeps each idle root's last computed conversation parts until its active transcript changes.
type idlePartsCache struct {
	mu      sync.Mutex
	entries map[int64]idleParts
}

type idleParts struct {
	count, newest        int64
	measured             int
	parts                map[string]int
	measuredConversation int
}

// idleConversationParts returns a copy the caller may change.
func (s *Service) idleConversationParts(ctx context.Context, rootID int64, measured int) (map[string]int, int, error) {
	count, newest, err := s.store.ActiveMessagesMark(ctx, rootID)
	if err != nil {
		return nil, 0, fmt.Errorf("session context parts: %w", err)
	}

	cache := &s.idleParts
	cache.mu.Lock()
	entry, ok := cache.entries[rootID]
	cache.mu.Unlock()

	if ok && entry.count == count && entry.newest == newest && entry.measured == measured {
		return maps.Clone(entry.parts), entry.measuredConversation, nil
	}

	stored, err := s.store.LoadActiveMessages(ctx, rootID)
	if err != nil {
		return nil, 0, fmt.Errorf("session context parts: %w", err)
	}

	parts, measuredConversation, err := transcript.ConversationParts(stored, measured)
	if err != nil {
		return nil, 0, fmt.Errorf("session context parts: %w", err)
	}

	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = make(map[int64]idleParts)
	}

	cache.entries[rootID] = idleParts{
		count: count, newest: newest, measured: measured,
		parts: maps.Clone(parts), measuredConversation: measuredConversation,
	}
	cache.mu.Unlock()

	return parts, measuredConversation, nil
}
