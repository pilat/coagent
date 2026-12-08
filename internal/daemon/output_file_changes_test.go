package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestOutputFile_RefusesChangedCopiesAndLinks(t *testing.T) {
	for _, kind := range []string{"truncated", "different length", "project directory link", "sent directory link", "session directory link", "copy link"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			h := newHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("report"))
			require.NoError(t, err)
			_, err = h.store.Commit(h.ctx, sessionstore.Commit{
				SessionID: root,
				Outputs: []sessionstore.Output{{
					Type:       sessionstore.OutputMessage,
					Content:    "file",
					Key:        "tool:send:file:0",
					MessageRef: -1,
					Attributes: map[string]any{sessionstore.OutputAttributeFile: sessionstore.File(file)},
				}},
			})
			require.NoError(t, err)
			rowID := h.outbox(root)[0].ID
			replaceSentCopy(t, h.projectID, root, file.Path, kind)
			part, err := h.mgr.OutputFile(h.ctx, root, rowID, 0, 100)
			require.EqualError(t, err, fmt.Sprintf("the sent file of output %d has changed on disk", rowID))
			assert.Empty(t, part.Content)
		})
	}
}

func TestOutputFile_LinkedHomeKeepsWorking(t *testing.T) {
	for _, kind := range []string{"home", "coagent", "processes"} {
		t.Run(kind, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "home")
			link := home
			switch kind {
			case "coagent":
				link = filepath.Join(home, coagenthome.DirName)
			case "processes":
				link = filepath.Join(home, coagenthome.DirName, coagenthome.ProcessesDirName)
			}
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
			require.NoError(t, os.Symlink(t.TempDir(), link))
			t.Setenv("HOME", home)
			h := newHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			file, err := sessionfile.SaveSent(h.projectID, root, "report.txt", []byte("report"))
			require.NoError(t, err)
			_, err = h.store.Commit(h.ctx, sessionstore.Commit{
				SessionID: root,
				Outputs: []sessionstore.Output{{
					Type:       sessionstore.OutputMessage,
					Content:    "file",
					Key:        "tool:send:file:0",
					MessageRef: -1,
					Attributes: map[string]any{sessionstore.OutputAttributeFile: sessionstore.File(file)},
				}},
			})
			require.NoError(t, err)
			part, err := h.mgr.OutputFile(h.ctx, root, h.outbox(root)[0].ID, 0, 100)
			require.NoError(t, err)
			assert.Equal(t, "report", string(part.Content))
			assert.Zero(t, part.OmittedBytes)
		})
	}
}

func replaceSentCopy(t *testing.T, projectID, root int64, path, kind string) {
	t.Helper()
	if kind == "truncated" || kind == "different length" {
		content := []byte("re")
		if kind == "different length" {
			content = []byte("a longer replacement")
		}
		require.NoError(t, os.WriteFile(path, content, 0o600))
		return
	}
	project, err := coagenthome.ProcessProjectDir(projectID)
	require.NoError(t, err)
	sent := filepath.Join(project, coagenthome.SentFilesDirName)
	rel, err := filepath.Rel(sent, path)
	require.NoError(t, err)
	var target string
	var link string
	switch kind {
	case "project directory link":
		foreign, locateErr := coagenthome.ProcessProjectDir(projectID + 1)
		require.NoError(t, locateErr)
		link = project
		target = foreign
		rel, err = filepath.Rel(link, path)
		require.NoError(t, err)
	case "sent directory link":
		foreign, locateErr := coagenthome.ProcessProjectDir(projectID + 1)
		require.NoError(t, locateErr)
		link = sent
		target = filepath.Join(foreign, coagenthome.SentFilesDirName)
	case "session directory link":
		link = filepath.Join(
			sent,
			strconv.FormatInt(root, 10),
		)
		target = filepath.Join(
			sent,
			strconv.FormatInt(root+1, 10),
		)
		rel, err = filepath.Rel(link, path)
		require.NoError(t, err)
	case "copy link":
		link = path
		target = filepath.Join(sent, strconv.FormatInt(root+1, 10), "other", "report.txt")
		rel = "."
	}
	copyPath := filepath.Join(target, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(copyPath), 0o700))
	require.NoError(t, os.WriteFile(copyPath, []byte("secret"), 0o600))
	require.NoError(t, os.Rename(link, link+".kept"))
	relativeTarget, err := filepath.Rel(filepath.Dir(link), target)
	require.NoError(t, err)
	require.NoError(t, os.Symlink(relativeTarget, link))
}
