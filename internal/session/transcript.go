package session

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

// compactionFraction is the share of the context window at which auto-compaction
// fires. The /status 🔴 band reuses it as its cutoff.
const compactionFraction = llmwire.ContextInputFraction

// Image byte/count pressure marks (D4/D5). Bytes are base64 wire sizes: the
// observed incident wall sits at 35.8/38.8 MB, one observation of a
// load-dependent time wall, so the trigger keeps a ×3 margin. Counts use
// Bedrock's published per-request limit. Low-water is half of high-water on
// both axes, giving the boundary hysteresis of roughly one image batch.
const (
	imageBytesHighWater = 12 << 20 // 12 MB base64 — compaction trigger
	imageBytesLowWater  = 6 << 20  // 6 MB base64 — tail ceiling
	imageCountHighWater = 20       // compaction trigger
	imageCountLowWater  = 10       // tail ceiling
)

// messageStore manages the agent's conversation message history with optional persistence.
type messageStore struct {
	mu       sync.Mutex
	messages []llmwire.Message
	rowIDs   []int64
	store    Store // nil = in-memory only (tests without persistence)
	sessID   int64 // session ID for persistence
	frames   tool.FrameRule
}

const supersededBrowserFrame = "[browser frame replaced — its task facts are in the task_state of the next call]"

// contextBaseline is the last real measurement: the provider's own cache-
// inclusive PromptTokens and how many transcript messages it covered.
type contextBaseline struct {
	promptTokens int
	messageCount int
}

// PendingExternalCalls is deliberately global over the active transcript.
// External work is causal state: a later user or synthetic event cannot
// supersede it merely by becoming the latest turn.
func (s *Session) PendingExternalCalls() []transcript.PendingToolCall {
	calls := transcript.UnresolvedCalls(s.ms.getMessages(), func(tc llmwire.ToolCall) bool {
		return s.stagedCalls[tc.ID] == tc.Name
	})

	result := make([]transcript.PendingToolCall, 0, len(calls))

	for _, call := range calls {
		result = append(result, transcript.PendingToolCall{ID: call.ID, Name: call.Name})
	}

	return result
}

// HasPendingWork includes host continuation rows so restarts retain unfinished turns.
func (s *Session) HasPendingWork() bool {
	if len(s.PendingExternalCalls()) > 0 {
		return false
	}

	return s.unansweredWork()
}

func newMessageStore(
	store Store,
	sessID int64,
	frameRules ...tool.FrameRule,
) *messageStore {
	var frames tool.FrameRule
	if len(frameRules) > 0 {
		frames = frameRules[0]
	}

	return &messageStore{
		messages: make([]llmwire.Message, 0),
		rowIDs:   make([]int64, 0),
		store:    store,
		sessID:   sessID,
		frames:   frames,
	}
}

func compactionEntries(messages []llmwire.Message, rowIDs []int64) ([]sessionwire.CompactionEntry, error) {
	if len(messages) != len(rowIDs) {
		return nil, fmt.Errorf("serialize %d compaction messages with %d row ids", len(messages), len(rowIDs))
	}

	entries := make([]sessionwire.CompactionEntry, len(messages))
	for i := range messages {
		if rowIDs[i] != 0 {
			entries[i].ExistingID = rowIDs[i]

			continue
		}

		message, err := storedMessage(&messages[i])
		if err != nil {
			return nil, fmt.Errorf("serialize compaction message %d: %w", i, err)
		}

		entries[i].Message = message
	}

	return entries, nil
}

func (ms *messageStore) getMessages() []llmwire.Message {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	result := make([]llmwire.Message, len(ms.messages))
	copy(result, ms.messages)

	return result
}

// reloadMessages replaces in-memory messages with active messages from the store.
// No-op when store is nil.
func (ms *messageStore) reloadMessages(ctx context.Context) error {
	if ms.store == nil {
		return nil
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()

	return ms.reloadMessagesLocked(ctx)
}

func (ms *messageStore) reloadMessagesLocked(ctx context.Context) error {
	stored, err := ms.store.LoadActiveMessages(ctx, ms.sessID)
	if err != nil {
		return fmt.Errorf("reload messages: %w", err)
	}

	messages, rowIDs, err := transcript.Decode(stored)
	if err != nil {
		return fmt.Errorf("reload messages: %w", err)
	}

	if ms.frames != nil {
		messages = projectBrowserFrames(messages, ms.frames)
	}

	ms.messages = messages
	ms.rowIDs = rowIDs

	return nil
}

func projectBrowserFrames(messages []llmwire.Message, frames tool.FrameRule) []llmwire.Message {
	out := append([]llmwire.Message(nil), messages...)
	callOwner := make(map[string]int)

	for i, message := range messages {
		if message.Role != llmwire.RoleAssistant {
			continue
		}

		for _, call := range message.ToolCalls {
			callOwner[call.ID] = i
		}
	}

	latestSuccessCall := -1

	for _, message := range messages {
		if message.Role != llmwire.RoleTool || message.ToolError || !frames.Owns(message.ToolName) {
			continue
		}

		if owner, ok := callOwner[message.ToolCallID]; ok && owner > latestSuccessCall {
			latestSuccessCall = owner
		}
	}

	for i := range out {
		if out[i].Role == llmwire.RoleTool && frames.Owns(out[i].ToolName) && latestSuccessCall > i {
			out[i].Content = supersededBrowserFrame
			out[i].Images = nil
		}
	}

	return out
}

func browserResultChangesMeasuredPrefix(
	messages []llmwire.Message,
	results []*transcript.Message,
	prefixLen int,
	frames tool.FrameRule,
) bool {
	owners := make(map[string]int)

	for i, message := range messages {
		if message.Role != llmwire.RoleAssistant {
			continue
		}

		for _, call := range message.ToolCalls {
			owners[call.ID] = i
		}
	}

	latestSuccessCall := -1

	for _, result := range results {
		if result.ToolError || !frames.Owns(result.ToolName) {
			continue
		}

		if owner, ok := owners[result.ToolCallID]; ok && owner > latestSuccessCall {
			latestSuccessCall = owner
		}
	}

	if latestSuccessCall < 0 {
		return false
	}

	for i := range min(prefixLen, latestSuccessCall) {
		message := messages[i]
		if message.Role == llmwire.RoleTool && frames.Owns(message.ToolName) &&
			(message.Content != supersededBrowserFrame || len(message.Images) != 0) {
			return true
		}
	}

	return false
}

func storedMessage(msg *llmwire.Message) (*transcript.Message, error) {
	var toolCallsJSON json.RawMessage

	if len(msg.ToolCalls) > 0 {
		data, err := json.Marshal(msg.ToolCalls)
		if err != nil {
			return nil, fmt.Errorf("marshal tool calls: %w", err)
		}

		toolCallsJSON = data
	}

	var usageJSON json.RawMessage

	if msg.Usage != nil {
		data, err := json.Marshal(msg.Usage)
		if err != nil {
			return nil, fmt.Errorf("marshal usage: %w", err)
		}

		usageJSON = data
	}

	var attachmentsJSON json.RawMessage

	// Images are valid on user/tool rows only (D2); any other role drops them
	// so they can neither render nor inflate the token estimate.
	if len(msg.Images) > 0 && (msg.Role == llmwire.RoleUser || msg.Role == llmwire.RoleTool) {
		data, err := json.Marshal(msg.Images)
		if err != nil {
			return nil, fmt.Errorf("marshal attachments: %w", err)
		}

		attachmentsJSON = data
	}

	return &transcript.Message{
		Role:                 msg.Role,
		Content:              msg.Content,
		ToolCallID:           msg.ToolCallID,
		ToolName:             msg.ToolName,
		ToolError:            msg.ToolError,
		ToolCalls:            toolCallsJSON,
		ReasoningContent:     msg.ReasoningContent,
		ReasoningRaw:         msg.ReasoningRaw,
		Attachments:          attachmentsJSON,
		CostUSD:              msg.CostUSD,
		Usage:                usageJSON,
		FinishType:           msg.FinishType,
		ProviderFinishReason: msg.ProviderFinishReason,
	}, nil
}

func (s *Session) pendingExternalCallIDs() map[string]bool {
	return s.pendingExternalCallIDsLocked(s.ms.getMessages())
}

// pendingExternalCallIDsLocked classifies unresolved calls over an already
// taken message snapshot; compaction passes its ms.mu-held transcript here
// because getMessages would re-lock and deadlock.
func (s *Session) pendingExternalCallIDsLocked(messages []llmwire.Message) map[string]bool {
	calls := transcript.UnresolvedCalls(messages, func(tc llmwire.ToolCall) bool {
		return s.stagedCalls[tc.ID] == tc.Name
	})

	out := make(map[string]bool, len(calls))

	for _, call := range calls {
		out[call.ID] = true
	}

	return out
}

func (s *Session) pendingInLoopCalls() []llmwire.ToolCall {
	pending := unresolvedToolCalls(s.ms.getMessages())
	var calls []llmwire.ToolCall

	for _, message := range s.ms.getMessages() {
		for _, call := range message.ToolCalls {
			if pending[call.ID] == call.Name && s.stagedCalls[call.ID] != call.Name {
				calls = append(calls, call)
			}
		}
	}

	return calls
}

func (s *Session) unansweredWork() bool {
	messages := s.ms.getMessages()
	if len(messages) == 0 {
		return false
	}

	if len(messages) == 1 && strings.HasPrefix(messages[0].Content, agentsMDMessagePrefix) {
		return false
	}

	last := messages[len(messages)-1]

	return last.Role != llmwire.RoleAssistant || len(s.pendingInLoopCalls()) > 0
}

// repairTranscript pairs tool calls and results without fabricating outcomes
// for pending external calls, which must be resolved by their producer.
func repairTranscript(messages []llmwire.Message, pendingCallIDs map[string]bool) []llmwire.Message {
	if len(messages) == 0 {
		return messages
	}

	allToolCallIDs := make(map[string]bool)

	for _, msg := range messages {
		if msg.Role == llmwire.RoleAssistant {
			for _, tc := range msg.ToolCalls {
				if tc.ID != "" {
					allToolCallIDs[tc.ID] = true
				}
			}
		}
	}

	// Index tool results by their ToolCallID for reordering
	resultsByCallID := make(map[string]llmwire.Message)
	seenResultIDs := make(map[string]bool)

	for _, msg := range messages {
		if msg.Role == llmwire.RoleTool && msg.ToolCallID != "" {
			if seenResultIDs[msg.ToolCallID] {
				continue // duplicate — keep first only
			}

			if allToolCallIDs[msg.ToolCallID] {
				resultsByCallID[msg.ToolCallID] = msg
				seenResultIDs[msg.ToolCallID] = true
			}
			// else: orphaned — will be dropped
		}
	}

	// Rebuild: walk messages, emit assistant + ordered results, skip bare tool messages
	result := make([]llmwire.Message, 0, len(messages))
	emittedResults := make(map[string]bool)

	for _, msg := range messages {
		switch {
		case msg.Role == llmwire.RoleAssistant && len(msg.ToolCalls) > 0:
			result = append(result, msg)
			emitToolResults(&result, msg.ToolCalls, resultsByCallID, emittedResults, pendingCallIDs)

		case msg.Role == llmwire.RoleTool && msg.ToolCallID != "":
			// Skip — already handled above (reordered or dropped)
			continue

		case msg.Role == llmwire.RoleTool && msg.ToolCallID == "":
			// Legacy tool results with no ID — preserve as-is
			result = append(result, msg)

		default:
			// User messages, plain assistant messages — keep as-is
			result = append(result, msg)
		}
	}

	return result
}

// emitToolResults appends ordered tool results (or synthetic error stubs) for an assistant message's tool calls.
func emitToolResults(
	result *[]llmwire.Message,
	toolCalls []llmwire.ToolCall,
	resultsByCallID map[string]llmwire.Message,
	emittedResults map[string]bool,
	pendingCallIDs map[string]bool,
) {
	incomplete := hasIncompleteToolCalls(toolCalls)

	for _, tc := range toolCalls {
		if tc.ID == "" || emittedResults[tc.ID] {
			continue
		}

		emittedResults[tc.ID] = true

		if tr, ok := resultsByCallID[tc.ID]; ok {
			*result = append(*result, tr)
			continue
		}

		// A genuinely-pending external call must not be stubbed — leave it
		// unmatched (the loop won't send this transcript while it's pending).
		if pendingCallIDs[tc.ID] {
			continue
		}

		if incomplete {
			continue
		}

		*result = append(*result, llmwire.Message{
			Role:       llmwire.RoleTool,
			ToolCallID: tc.ID,
			ToolName:   tc.Name,
			Content:    fmt.Sprintf("[transcript repair] missing tool result for %s (id: %s)", tc.Name, tc.ID),
		})
	}
}

// hasIncompleteToolCalls returns true if any tool call looks incomplete
// (missing ID or name), indicating the assistant message was likely
// aborted or errored mid-generation.
func hasIncompleteToolCalls(calls []llmwire.ToolCall) bool {
	for _, tc := range calls {
		if tc.ID == "" || tc.Name == "" {
			return true
		}
	}

	return false
}

// estimateSchemas estimates the tool inventory a request carries.
func estimateSchemas(schemas []llmwire.ToolSchema) int {
	total := 0

	for _, schema := range schemas {
		total += transcript.EstimateText(schema.Name)
		total += transcript.EstimateText(schema.Description)
		total += len(schema.Parameters) / 4
	}

	return total
}

// compactionCutoff is the projected size above which compaction fires.
func compactionCutoff(window int) int {
	return int(compactionFraction * float64(window))
}

// projectContextSize is the last measured number plus a len/4 estimate of
// everything appended since. A baseline the transcript shrank under is discarded.
func projectContextSize(messages []llmwire.Message, base *contextBaseline, overhead int) int {
	if base != nil && base.messageCount <= len(messages) {
		return base.promptTokens + transcript.EstimateTokens(messages[base.messageCount:])
	}

	return transcript.EstimateTokens(messages) + overhead
}

// contextParts uses the same estimate as compaction so the reported parts agree.
func (s *Session) contextParts() map[string]int {
	parts := map[string]int{
		transcript.ContextPartSystemPrompt: transcript.EstimateText(s.prompt.SystemPrompt()),
		transcript.ContextPartTools:        estimateSchemas(tool.ToSchemas(s.registry.List())),
	}

	transcript.AddConversationParts(parts, s.ms.getMessages())

	return parts
}

// requestOverhead is what a request carries besides the conversation. Only the
// unmeasured projection needs it — a measured baseline already includes it.
func (s *Session) requestOverhead() int {
	return transcript.EstimateText(s.prompt.SystemPrompt()) + estimateSchemas(tool.ToSchemas(s.registry.List()))
}

// projectContextSize reports the projection and whether it is a pure estimate
// (no provider measurement backing it).
func (s *Session) projectContextSize() (int, bool) {
	messages := s.ms.getMessages()
	overhead := s.requestOverhead()
	base := s.loadContextBaseline()

	return projectContextSize(messages, base, overhead), base == nil
}

func (s *Session) loadContextBaseline() *contextBaseline {
	s.modelMu.RLock()
	defer s.modelMu.RUnlock()

	return s.baseline
}

// modelGeneration identifies the model a request is about to go out under.
func (s *Session) modelGeneration() uint64 {
	s.modelMu.RLock()
	defer s.modelMu.RUnlock()

	return s.modelEpoch
}

// storeContextBaseline installs the measurement in memory when it describes the
// current model generation, returning the model to persist it under.
func (s *Session) storeContextBaseline(promptTokens, sentCount int, generation uint64) (string, bool) {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	if s.modelEpoch != generation {
		return "", false
	}

	s.baseline = &contextBaseline{promptTokens: promptTokens, messageCount: sentCount}

	return s.modelFacts.ID, true
}

// installPersistedBaseline adopts the last measurement across a restart. It is
// discarded when the session's current model differs — a measurement describes
// one model's window and tokenizer, the same rule the in-memory modelEpoch
// encodes for mid-flight switches.
func (s *Session) installPersistedBaseline(b *sessionwire.ContextBaseline) {
	if b == nil || b.Model != s.modelFacts.ID || b.PromptTokens <= 0 {
		return
	}

	s.baseline = &contextBaseline{promptTokens: b.PromptTokens, messageCount: b.MessageCount}
}

// resetContextBaseline drops back to pure estimation.
func (s *Session) resetContextBaseline() {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()

	s.baseline = nil
}

// hasCompactionCandidate reports whether the raw range can yield a checkpoint
// split at all. The tail is never empty (D3), so a transcript whose only legal
// group would have to stay verbatim has nothing to summarize — the automatic
// path must not announce an attempt it can never make. The same head-fit bound
// compactLocked applies is included, so the pre-check and the authoritative
// re-selection inside compact() agree.
func (s *Session) hasCompactionCandidate(window int) bool {
	s.ms.mu.Lock()
	defer s.ms.mu.Unlock()

	headerSize := compactionHeaderSize(s.ms.messages)

	cp := parseCheckpointPrefix(s.ms.messages, headerSize)
	if cp.rawStart >= len(s.ms.messages) {
		return false
	}

	baseEstimate := s.summarizerBaseEstimateLocked()
	minTail := min(window/10, transcript.EstimateTokens(s.ms.messages[cp.rawStart:])/2)

	for _, fraction := range []float64{compactionRequestFraction, llmwire.ContextInputFraction} {
		for _, limit := range tailLevels() {
			args := selectTailSplitArgs{
				messages: s.ms.messages, base: cp.rawStart, minTail: minTail,
				requestBaseEstimate: baseEstimate, window: window, limit: limit, inputFraction: fraction,
			}
			if _, ok := selectTailSplit(args); ok {
				return true
			}
		}
	}

	return false
}

// shouldCompact reports whether the projected request size exceeds
// compactionFraction of the window, or image pressure breaches a high-water
// mark (D1/D5): a byte wall the token projection cannot see.
func (s *Session) shouldCompact(window int) bool {
	size, _ := s.projectContextSize()
	if size > compactionCutoff(window) {
		return true
	}

	totalBytes, count := imagePressure(s.ms.getMessages())

	return totalBytes > imageBytesHighWater || count > imageCountHighWater
}

// imageBase64Bytes is the wire size of one stored attachment, derived from its
// recorded size. No disk access keeps the projection deterministic, and a file
// that vanished mid-session still counts: it cannot free budget or make the
// boundary retreat.
func imageBase64Bytes(size int64) int64 {
	return (size + 2) / 3 * 4
}

// imagePressure sums the base64 wire bytes and the count of every attachment
// the transcript would carry, including refs a driver would degrade —
// conservatism is the point. Both the compaction trigger and the tail ceiling
// read the same projection.
func imagePressure(messages []llmwire.Message) (int64, int) {
	var totalBytes int64

	count := 0

	for _, msg := range messages {
		for _, ref := range msg.Images {
			totalBytes += imageBase64Bytes(ref.Size)
			count++
		}
	}

	return totalBytes, count
}
