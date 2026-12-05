package sessionstore

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/transcript"
)

// A time column read through a subquery or expression loses its declared type and scans as text in
// whichever form wrote it; each form decodes to the same instant.
func TestUntypedTime_ReadsEveryStoredForm(t *testing.T) {
	want := time.Date(2026, 12, 5, 10, 11, 12, 345678901, time.UTC)
	local := want.In(time.FixedZone("CET", 3600))
	for _, tt := range []struct {
		name  string
		value any
		want  time.Time
	}{
		{name: "typed", value: want, want: want},
		{name: "Go String", value: want.String(), want: want},
		{name: "Go String with zone", value: local.String(), want: want},
		{name: "explicit monotonic suffix", value: "2026-12-05 10:11:12.345678901 +0000 UTC m=+12.000000001", want: want},
		{name: "RFC3339Nano", value: want.Format(time.RFC3339Nano), want: want},
		{name: "RFC3339 with offset", value: local.Format(time.RFC3339Nano), want: want},
		{name: "datetime", value: "2026-12-05 10:11:12", want: want.Truncate(time.Second)},
		{name: "datetime with T", value: "2026-12-05T10:11:12", want: want.Truncate(time.Second)},
		{name: "date", value: "2026-12-05", want: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)},
		{name: "garbage", value: "yesterday", want: time.Time{}},
		{name: "NULL", value: nil, want: time.Time{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := untypedTime(tt.value)
			assert.True(t, tt.want.Equal(got), "got %v, want %v", got, tt.want)
		})
	}
	now := time.Now()
	require.Contains(t, now.String(), " m=")
	assert.True(t, now.Round(0).Equal(untypedTime(now.String())), "a live clock reading keeps its m= suffix")
}

// The per-root usage cache adds only newer messages; after more usage lands it still equals a fresh sum.
func TestCaptureProgress_TreeUsageCacheEqualsAFreshComputation(t *testing.T) {
	store, db, projectID := newTestStore(t)
	ctx := t.Context()
	rootID := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)
	child, err := createChild(ctx, store, projectID, rootID, rootID, "general", "m", "")
	require.NoError(t, err)
	usage := func(session int64, prompt, completion, cacheRead, cacheWrite int, cost float64) {
		t.Helper()
		raw, err := json.Marshal(llmwire.MessageUsage{
			PromptTokens: prompt, CompletionTokens: completion, CacheTokens: cacheRead, CacheWriteTokens: cacheWrite,
		})
		require.NoError(t, err)
		_, err = appendMessage(ctx, store, session, &transcript.Message{
			Role: llmwire.RoleAssistant, Content: "work", CostUSD: cost, Usage: raw,
		})
		require.NoError(t, err)
	}
	fresh := func() *ProgressFacts {
		t.Helper()
		facts, err := NewStore(db).CaptureProgress(ctx, rootID)
		require.NoError(t, err)
		return facts
	}
	same := func(want, got *ProgressFacts) {
		t.Helper()
		assert.Equal(t, [4]int{want.PromptTokens, want.CompletionTokens, want.CacheReadTokens, want.CacheWriteTokens},
			[4]int{got.PromptTokens, got.CompletionTokens, got.CacheReadTokens, got.CacheWriteTokens})
		assert.InDelta(t, want.CostUSD, got.CostUSD, 1e-9)
	}

	empty, err := store.CaptureProgress(ctx, rootID)
	require.NoError(t, err)
	same(&ProgressFacts{}, empty)

	usage(rootID, 1000, 100, 400, 50, 0.1)
	usage(child, 500, 50, 0, 20, 0.02)
	first, err := store.CaptureProgress(ctx, rootID)
	require.NoError(t, err)
	same(&ProgressFacts{
		PromptTokens: 1500, CompletionTokens: 150, CacheReadTokens: 400, CacheWriteTokens: 70,
		CostUSD: 0.12,
	}, first)

	usage(child, 300, 30, 100, 0, 0.03)
	other := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)
	usage(other, 9999, 999, 9, 9, 9)
	usage(rootID, 200, 20, 0, 0, 0.01)
	cached, err := store.CaptureProgress(ctx, rootID)
	require.NoError(t, err)
	same(fresh(), cached)
	same(&ProgressFacts{
		PromptTokens: 2000, CompletionTokens: 200, CacheReadTokens: 500, CacheWriteTokens: 70,
		CostUSD: 0.16,
	}, cached)

	again, err := store.CaptureProgress(ctx, rootID)
	require.NoError(t, err)
	same(cached, again)
}

// The idle-parts cache keys on this mark: an append raises newest, a compaction lowers the count.
func TestActiveMessagesMark_ChangesWithTheActiveTranscript(t *testing.T) {
	store, db, projectID := newTestStore(t)
	ctx := t.Context()
	rootID := sessionstoretest.BareRoot(t, db, projectID, "m", "", nil)
	mark := func() [2]int64 {
		t.Helper()
		count, newest, err := store.ActiveMessagesMark(ctx, rootID)
		require.NoError(t, err)
		return [2]int64{count, newest}
	}
	assert.Equal(t, [2]int64{0, 0}, mark())
	first, err := appendMessage(ctx, store, rootID, &transcript.Message{Role: llmwire.RoleUser, Content: "a"})
	require.NoError(t, err)
	second, err := appendMessage(ctx, store, rootID, &transcript.Message{Role: llmwire.RoleAssistant, Content: "b"})
	require.NoError(t, err)
	assert.Equal(t, [2]int64{2, second}, mark())
	require.NoError(t, compactHead(ctx, store, []int64{first}))
	compacted := mark()
	assert.NotEqual(t, [2]int64{2, second}, compacted, "compaction changes the mark")
}
