package daemon

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectchat"
)

func TestProjectChat_DoesNotSaveOverAReplacementWithTheSameName(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	chat, host := h.openProjectChat(), h.projectChat()
	old := h.savePipeline(onlyAsk("original"))
	text, err := host.ReadPipeline(h.ctx, chat, old.Name)
	require.NoError(t, err)
	require.NoError(t, h.mgr.RemovePipeline(h.ctx, old.ID))
	replacement := h.savePipeline(onlyAsk("replacement"))
	require.Equal(t, old.Revision, replacement.Revision)
	_, foreignRun, _ := h.foreignProject()
	foreign := h.runDetails(foreignRun).Run.PipelineID
	require.Positive(t, foreign)
	for _, id := range []int64{old.ID, foreign, 99999} {
		_, err = host.SavePipeline(h.ctx, chat, projectchat.Save{
			PipelineID: id, Revision: old.Revision, Document: []byte(documentOf(t, text)),
		})
		require.EqualError(t, err, fmt.Sprintf("this project has no pipeline #%d", id))
	}
	assert.Contains(t, text, fmt.Sprintf("pipeline_id %d", old.ID))
	current, err := h.mgr.pipelines.Pipeline(h.ctx, replacement.ID)
	require.NoError(t, err)
	assert.Equal(t, "replacement", current.Blocks[0].Settings().Message)
}

func TestProjectChat_BringsNoNewImage(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	chat, host := h.openProjectChat(), h.projectChat()
	const existingImage = "example.com/known"
	const removedImage = "example.com/removed"
	known := onlyAsk("stay in the default box")
	known.Image = existingImage
	known.Name = "Known"
	h.savePipeline(known)
	removed := known
	removed.Name = "Removed"
	removed.Image = removedImage
	require.NoError(t, h.mgr.RemovePipeline(h.ctx, h.savePipeline(removed).ID))

	foreign, _, _ := h.foreignProject()
	foreignDefinition := known
	foreignDefinition.Image = "example.com/foreign"
	_, problems, err := h.mgr.SavePipeline(h.ctx, foreign, foreignDefinition)
	require.NoError(t, err)
	require.Empty(t, problems)

	save := func(image string, source, revision int64) (string, error) {
		t.Helper()
		definition := onlyAsk("work")
		definition.Name = "New"
		definition.Image = image
		document, err := json.Marshal(definition)
		require.NoError(t, err)
		return host.SavePipeline(h.ctx, chat, projectchat.Save{
			PipelineID: source, Revision: revision, Document: document,
		})
	}
	for _, image := range []string{"example.com/new", removedImage, foreignDefinition.Image} {
		text, err := save(image, 0, 0)
		require.NoError(t, err)
		assert.Contains(t, text, "Only the operator can bring a new image into this project.")
		assert.Contains(t, text, image)
	}
	listed, err := h.mgr.pipelines.Pipelines(h.ctx, h.workDir())
	require.NoError(t, err)
	require.Len(t, listed, 1)

	text, err := save(existingImage, 0, 0)
	require.NoError(t, err)
	assert.Contains(t, text, `Saved pipeline "New"`)
	require.NoError(t, h.mgr.RemovePipeline(h.ctx, listed[0].ID))
	listed, err = h.mgr.pipelines.Pipelines(h.ctx, h.workDir())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	text, err = save(existingImage, listed[0].ID, 1)
	require.NoError(t, err)
	assert.Contains(t, text, "revision 2")
	text, err = save("", listed[0].ID, 2)
	require.NoError(t, err)
	assert.Contains(t, text, "revision 3")

	h.reply(chat, "check the default image", "done")
	h.agentConnections.mu.Lock()
	defer h.agentConnections.mu.Unlock()
	checked := false
	for _, tree := range h.agentConnections.trees {
		if tree.ProjectID == h.projectID {
			assert.Empty(t, tree.Image)
			checked = true
		}
	}
	assert.True(t, checked)
}

func TestProjectChat_RefusesOversizedDocumentsAndPreservesPositions(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	chat, host := h.openProjectChat(), h.projectChat()
	definition := onlyAsk("ask")
	definition.Blocks[0].Position = &controllerapi.BlockPosition{X: 16, Y: 40}
	stored := h.savePipeline(definition)
	text, err := host.ReadPipeline(h.ctx, chat, stored.Name)
	require.NoError(t, err)
	document := documentOf(t, text)
	save := projectchat.Save{PipelineID: stored.ID, Revision: stored.Revision, Document: []byte(document)}
	_, err = host.SavePipeline(h.ctx, chat, save)
	require.NoError(t, err)
	actual, err := h.mgr.pipelines.Pipeline(h.ctx, stored.ID)
	require.NoError(t, err)
	assert.Equal(t, definition.Blocks[0].Position, actual.Blocks[0].Position)

	large := definition
	large.Name = "Large"
	large.Blocks = []controllerapi.Block{bashBlock("Build", strings.Repeat("# check\n", 3000))}
	large.Connections = []controllerapi.Connection{after("", "Build")}
	raw, err := json.Marshal(large)
	require.NoError(t, err)
	_, err = host.SavePipeline(h.ctx, chat, projectchat.Save{Document: raw})
	require.ErrorContains(t, err, "editor")
	large = h.savePipeline(large)
	_, err = host.ReadPipeline(h.ctx, chat, large.Name)
	require.ErrorContains(t, err, "editor")
	save.PipelineID = large.ID
	save.Revision = large.Revision
	_, err = host.SavePipeline(h.ctx, chat, save)
	require.ErrorContains(t, err, "editor")
}
