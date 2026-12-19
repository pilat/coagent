package session

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestSentFiles_TravelWithTheCommittedResult(t *testing.T) {
	t.Parallel()

	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failed batch"}[failed], func(t *testing.T) {
			t.Parallel()

			s, stub := newImagePlumbAgent(t)
			store := s.store.(*protocolSessionStore)
			file := tool.SentFile{Path: "/kept/report.txt", Size: 7, Text: "📎 report.txt (7B) → /kept/report.txt"}
			stub.result = &tool.Result{
				Output:         "Sent report.txt (7B).\n" + strings.Repeat("long sibling output\n", 10000),
				SentFiles:      []tool.SentFile{file},
				DirectMessages: []string{"direct"},
				IsError:        failed,
			}
			s.callHooks = postFeedbackHooks{feedback: []string{"hook feedback"}}
			calls := []llmwire.ToolCall{{ID: "send", Name: "read", Arguments: []byte(`{}`)}}
			require.NoError(t, appendTestAssistant(t.Context(), s.ms, &llmwire.Response{ToolCalls: calls}))
			items := executeToolCallsInternal(t.Context(), s, calls)
			require.Len(t, items, 1)
			assert.Contains(t, items[0].content, "omitted")
			require.NoError(t, recordToolResults(t.Context(), s, items, actionWarn))
			rows, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			assert.Equal(t, "direct", rows[0].Content)
			assert.Equal(t, file.Text, rows[1].Content)
			assert.Equal(t, &sessionwire.File{Path: file.Path, Size: file.Size}, rows[1].File)
			assert.Equal(t, "notice", rows[1].Kind)
			messages, err := store.LoadActiveMessages(t.Context(), s.id)
			require.NoError(t, err)
			assert.Contains(t, messages[len(messages)-1].Content, "Sent report.txt")
			assert.Equal(t, !failed, strings.Contains(messages[len(messages)-1].Content, "hook feedback"))
			assert.Equal(t, failed, messages[len(messages)-1].ToolError)
		})
	}
}

func TestSentFiles_AnInterruptedCommitNeverSaysSent(t *testing.T) {
	t.Parallel()

	for _, commitErr := range []error{context.Canceled, sessionstore.ErrSessionStopping} {
		t.Run(commitErr.Error(), func(t *testing.T) {
			t.Parallel()

			s, stub := newImagePlumbAgent(t)
			store := s.store.(*protocolSessionStore)
			stub.result = &tool.Result{
				Output: "Sent report.txt (7B).",
				SentFiles: []tool.SentFile{{
					Path: "/kept/report.txt",
					Size: 7,
					Text: "file notice",
				}},
			}
			calls := []llmwire.ToolCall{{ID: "send", Name: "read", Arguments: []byte(`{}`)}}
			require.NoError(t, appendTestAssistant(t.Context(), s.ms, &llmwire.Response{ToolCalls: calls}))
			s.store = &toolResultFailureStore{Store: store, err: commitErr}
			require.ErrorIs(t, executeToolCalls(t.Context(), s, calls), commitErr)
			messages, err := store.LoadActiveMessages(t.Context(), s.id)
			require.NoError(t, err)
			for _, message := range messages {
				assert.NotContains(t, message.Content, "Sent report")
			}

			rows, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			assert.Empty(t, rows)
		})
	}
}

func TestSentFiles_RefusedCallsNeverSaySent(t *testing.T) {
	t.Parallel()

	s, stub := newImagePlumbAgent(t)
	stub.result = &tool.Result{Output: "Sent report.txt (7B).", SentFiles: []tool.SentFile{{Path: "/kept/report.txt"}}}
	stub.err = errors.New("refused")
	items := executeToolCallsInternal(
		t.Context(),
		s,
		[]llmwire.ToolCall{{ID: "send", Name: "read", Arguments: []byte(`{}`)}},
	)
	require.Len(t, items, 1)
	assert.Empty(t, items[0].sentFiles)
	assert.NotContains(t, items[0].content, "Sent")
}
