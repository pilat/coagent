package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

type operatorReadsFixture struct {
	h         *harness
	root      int64
	outputID  int64
	processID string
}

type appReadControllers struct {
	controllerapi.ManagerControllerFactory
}

// ForManager exercises app authorization through the same in-process API transport.
func (c appReadControllers) ForManager(id string) controllerapi.Controller {
	return c.ForApp(id, nil)
}

func operatorReadHarness(t *testing.T, options harnessOptions) *harness {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	repo := t.TempDir()
	orchestratorGit(t, repo, "init", "-q", "-b", "operator-reads")
	configure := options.configure
	options.configure = func(cfg *config.Config) {
		cfg.WorkDir = repo
		if configure != nil {
			configure(cfg)
		}
	}
	if options.respond == nil {
		options.respond = trivialRespond
	}
	h := newHarness(t, options)
	writeSourcesFile(t, filepath.Join(repo, ".claude", "skills", "read-guide", "SKILL.md"),
		skillDoc("read-guide", "Read guide", "Read the supplied file."))
	return h
}

func seedOperatorReads(t *testing.T, h *harness, root int64) operatorReadsFixture {
	t.Helper()
	file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("sent bytes"))
	require.NoError(t, err)
	_, err = h.store.Commit(h.ctx, sessionwire.Commit{
		SessionID: root,
		Outputs: []sessionwire.Output{{
			Type:       sessionwire.OutputMessage,
			Content:    "report",
			Key:        "operator-read-fixture",
			MessageRef: -1,
			Attributes: map[string]any{sessionwire.OutputAttributeFile: sessionwire.File(file)},
		}},
	})
	require.NoError(t, err)
	rows := h.outbox(root)
	process := seedReadableProcess(t, h, root, root, "operator-process", "call", []byte("process bytes"))
	return operatorReadsFixture{
		h:         h,
		root:      root,
		outputID:  rows[len(rows)-1].ID,
		processID: process.ID,
	}
}

func (f operatorReadsFixture) readAll(ctx context.Context, t *testing.T) {
	t.Helper()
	h := f.h
	factory := newTestController(h.mgr)
	operator := factory.ForManager("alpha")
	control, ok := operator.(controllerapi.ChatFocusController)
	require.True(t, ok)
	file, err := control.OutputFile(ctx, f.root, f.outputID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("sent bytes"), file.Content)
	output, err := control.BackgroundProcessOutput(ctx, f.root, f.processID, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("process bytes"), output.Output)
	status, err := control.SessionStatus(ctx, f.root)
	require.NoError(t, err)
	assert.Equal(t, "operator-reads", status.Environment.Branch)
	skills, err := operator.ListSkills(ctx, controllerapi.ConfigSkillsData{SessionID: f.root})
	require.NoError(t, err)
	assert.Contains(t, skills.Skills, controllerapi.ConfigSkillInfo{
		Name:        "read-guide",
		Description: "Read guide",
	})
	path, err := operator.UploadFile(ctx, f.root, "input.txt", []byte("input bytes"))
	require.NoError(t, err)
	bytes, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []byte("input bytes"), bytes)
	err = factory.ForApp("reader", nil).SendSessionMessage(ctx, controllerapi.SessionMessageData{
		SessionID:      f.root,
		Message:        "inspect the input",
		IdempotencyKey: "read-inspection",
		FilePaths:      []string{path},
	})
	require.NoError(t, err)
	inputs, _, err := h.store.SessionInputs(ctx, f.root, 0, 100)
	require.NoError(t, err)
	var found bool
	for _, input := range inputs {
		if input.Content == "inspect the input" {
			found = true
			assert.Equal(t, []sessionwire.File{{
				Path: path,
				Size: 11,
			}}, input.Files)
		}
	}
	assert.True(t, found)
}

func orchestratorGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}
