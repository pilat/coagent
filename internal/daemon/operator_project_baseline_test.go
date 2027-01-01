package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func TestSaveInputFile_FollowsAReplacedRoot(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	replacement := clearScenarioRoot(t, h, root)
	client := baselineSessionClient(t, h)
	response, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: root,
		Name:      "report.txt",
		Content:   []byte("uploaded report"),
	})
	require.NoError(t, err)
	path := response.GetPath()
	assert.Contains(t, path, filepath.Join("input-files", fmt.Sprint(replacement))+string(filepath.Separator))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []byte("uploaded report"), data)
	_, err = client.SendInput(t.Context(), &coagentv1.SendInputRequest{
		SessionId:      root,
		Text:           "review",
		FilePaths:      []string{path},
		IdempotencyKey: "replacement-upload",
	})
	require.NoError(t, err)
	var raw string
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT raw_content FROM session_inbox WHERE session_id = ? AND delivery_key = ?",
		replacement, "user:alpha:replacement-upload").Scan(&raw))
	assert.Contains(t, raw, "- path: "+path)
	killed := h.createRoot(nil)
	_, err = newTestController(h.mgr).ForManager("alpha").KillSession(h.ctx,
		controllerapi.SessionKillData{SessionID: killed})
	require.NoError(t, err)
	child := h.createUnlinkedChild(replacement)
	for _, test := range []struct {
		id   int64
		text string
	}{
		{
			id:   killed,
			text: fmt.Sprintf("session #%d is killed", killed),
		},
		{
			id:   999_999,
			text: "session 999999 not found",
		},
		{
			id:   child,
			text: fmt.Sprintf("session %d is not a root session", child),
		},
	} {
		_, err := client.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
			SessionId: test.id,
			Name:      "refused.txt",
			Content:   []byte("refused"),
		})
		require.Error(t, err)
		refused, ok := errors.AsType[*connect.Error](err)
		require.True(t, ok)
		assert.Equal(t, connect.CodeFailedPrecondition, refused.Code())
		assert.Equal(t, test.text, refused.Message())
	}
}

func TestSessionStatus_BranchOfADetachedHead(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := statusTestHarness(t)
	repo := t.TempDir()
	orchestratorGit(t, repo, "init", "-q", "-b", "fixture")
	orchestratorGit(t, repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgSign=false", "commit", "--allow-empty", "-qm", "fixture")
	orchestratorGit(t, repo, "checkout", "-q", "--detach")
	root := sessionstoretest.BareRoot(t, h.db, testProject(t, h.store, repo), "fake-model", "", nil)
	status, err := baselineSessionClient(t, h).GetSessionStatus(t.Context(), &coagentv1.GetSessionStatusRequest{
		SessionId: root,
	})
	require.NoError(t, err)
	assert.Equal(t, "detached HEAD", status.GetEnvironment().GetBranch())
	assert.Equal(t, repo, status.GetEnvironment().GetWorkDir())
	assert.NotContains(t, status.GetEnvironment().GetBranch(), "fixture")
}
