package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectchat"
	"github.com/pilat/coagent/internal/sessionwire"
)

var projectChatTools = []string{
	projectchat.IDListPipelines, projectchat.IDReadPipeline, projectchat.IDSavePipeline, projectchat.IDListRuns,
	projectchat.IDReadRun, projectchat.IDStartRun, projectchat.IDStopRun, projectchat.IDSendToBlock,
}

func (h *harness) openProjectChat() int64 {
	h.t.Helper()
	h.startInboxWake()
	id, err := h.mgr.OpenProjectChat(h.ctx, h.projectID)
	require.NoError(h.t, err)
	return id
}

func (h *harness) projectChat() agentserver.ProjectTools { return projectChatHost{s: h.mgr} }

// chatRun starts a run as the chat does and returns its number.
func (h *harness) chatRun(chat int64, pipeline string, inputs map[string]string) int64 {
	h.t.Helper()
	_, err := h.projectChat().StartRun(h.ctx, chat, pipeline, inputs)
	require.NoError(h.t, err)
	runs, _, err := h.mgr.pipelines.Runs(h.ctx, controllerapi.RunQuery{Limit: 1})
	require.NoError(h.t, err)
	require.Equal(h.t, controllerapi.StartedByChat, runs[0].StartedBy)
	return runs[0].ID
}

// signals counts the lines about ends of runs that a session has received, read or not.
func (h *harness) signals(sessionID int64) int {
	h.t.Helper()
	var count int
	require.NoError(h.t, h.db.QueryRowContext(h.ctx, `SELECT COUNT(*) FROM session_inbox
		WHERE session_id = ? AND source = ? AND raw_content LIKE '[Signal from coagent: run #%'`,
		sessionID, sessionwire.InputSourceSubagent).Scan(&count))
	return count
}

// foreignProject has a pipeline, a run and a session that no other project's chat may know.
func (h *harness) foreignProject() (int64, int64, int64) {
	h.t.Helper()
	own := h.projectID
	defer func() { h.projectID = own }()
	folder := filepath.Join(h.t.TempDir(), "foreign")
	require.NoError(h.t, os.Mkdir(folder, 0o700))
	var err error
	h.projectID, err = h.store.GetOrCreateProject(h.ctx, folder)
	require.NoError(h.t, err)
	definition := onlyAsk("secret plan")
	definition.Name = "Foreign"
	return h.projectID, h.startRun(definition, nil), h.createRoot(nil)
}

func assertProjectTools(t *testing.T, offered []string, want bool) {
	t.Helper()
	for _, id := range projectChatTools {
		if want {
			assert.Contains(t, offered, id)
		} else {
			assert.NotContains(t, offered, id)
		}
	}
}

// documentOf returns the JSON below the first line that read_pipeline answers with.
func documentOf(t *testing.T, text string) string {
	t.Helper()
	_, document, found := strings.Cut(text, "\n\n")
	require.True(t, found, text)
	return document
}
