package llm

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestRejectedAttemptProjectionNeverReachesProviderConverters(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "finish-projection.db")
	db, err := migrate.OpenDB(t.Context(), dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)

	_, err = db.ExecContext(t.Context(), `INSERT INTO projects (id, work_dir, name) VALUES (1, ?, 'p')`, t.TempDir())
	require.NoError(t, err)
	store := sessionstore.NewStore(db)
	session := sessionstoretest.BareRoot(t, db, 1, "model", "", nil)
	_, err = store.Commit(t.Context(), sessionwire.Commit{
		SessionID: session,
		Messages:  []*transcript.Message{{Role: llmwire.RoleUser, Content: "task"}},
	})
	require.NoError(t, err)
	_, err = store.Commit(t.Context(), sessionwire.Commit{
		SessionID: session, RootID: session, State: sessionwire.StatePatch{Iteration: new(1)},
		Messages: []*transcript.Message{{
			Role: llmwire.RoleAssistant, Content: "rejected provider text",
			FinishType: llmwire.FinishLength, RejectedReason: sessionwire.RejectedReasonOutputLength,
		}, {Role: llmwire.RoleUser, Content: sessionwire.OutputLengthRecoveryPrompt}},
	})
	require.NoError(t, err)

	stored, err := store.LoadActiveMessages(t.Context(), session)
	require.NoError(t, err)

	messages := make([]llmwire.Message, len(stored))
	for i, message := range stored {
		messages[i] = llmwire.Message{Role: message.Role, Content: message.Content}
	}

	openAIJSON, err := json.Marshal((&openaiClient{}).convertMessages(messages))
	require.NoError(t, err)
	anthropicJSON, err := json.Marshal((&anthropicClient{}).convertMessages(messages))
	require.NoError(t, err)
	for _, payload := range [][]byte{openAIJSON, anthropicJSON} {
		assert.NotContains(t, string(payload), "rejected provider text")
		assert.Contains(t, string(payload), sessionwire.OutputLengthRecoveryPrompt)
	}
}
