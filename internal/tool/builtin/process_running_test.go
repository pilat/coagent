package builtin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestTailTool_RepeatedMistypedProcessIDKeepsTheErrorIdentical(t *testing.T) {
	bash, service := newTestBashTool(t)
	process := startProcessFactsCommand(t, bash, service, "sleep 30")
	tail := newTailTool(bash.workDir, nil, service.Processes)
	params := json.RawMessage(`{"file_path":"bgp_mistyped.output"}`)
	_, first := tail.Execute(t.Context(), params)
	require.Error(t, first)
	require.NoError(t, service.Store().UpdateOutputSize(t.Context(), process.ID, 456))
	_, second := tail.Execute(t.Context(), params)
	require.Error(t, second)
	assert.Equal(t, first.Error(), second.Error())
	assert.Contains(t, first.Error(), "; this agent's running background processes:\n- process "+process.ID)
}

func TestTailTool_UnopenableProcessOutputListsRunningProcesses(t *testing.T) {
	bash, service := newTestBashTool(t)
	process := startProcessFactsCommand(t, bash, service, "sleep 30")
	project := bash.workDir
	policy := sandboxpolicy.Policy{ProjectRoot: project, WorkDir: project, Entries: []sandboxpolicy.Entry{
		{
			Path:    "/",
			Action:  sandboxpolicy.ActionAllow,
			Mode:    sandboxpolicy.ModeReadOnly,
			Kind:    sandboxpolicy.KindDir,
			Present: true,
		},
		{
			Path:    project,
			Action:  sandboxpolicy.ActionAllow,
			Mode:    sandboxpolicy.ModeReadWrite,
			Kind:    sandboxpolicy.KindDir,
			Present: true,
		},
	}}
	access, err := safefile.New(policy, project)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })
	tail := newTailTool(project, access, service.Processes)
	for _, path := range []string{"bgp_1.output", filepath.Join(t.TempDir(), "bgp_1.output")} {
		t.Run(path, func(t *testing.T) {
			params, err := json.Marshal(tailParams{FilePath: path})
			require.NoError(t, err)
			_, err = tail.Execute(t.Context(), params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "; this agent's running background processes:\n- process "+process.ID)
			if filepath.IsAbs(path) {
				assert.ErrorIs(t, err, os.ErrNotExist)
			} else {
				assert.ErrorIs(t, err, safefile.ErrOutsideProject)
			}
		})
	}
}

func TestTailTool_OtherMissingFilesKeepTheirError(t *testing.T) {
	bash, service := newTestBashTool(t)
	startProcessFactsCommand(t, bash, service, "sleep 30")
	for _, path := range []string{"notes.txt", "bgp_unknown.output"} {
		params, err := json.Marshal(tailParams{FilePath: path})
		require.NoError(t, err)
		_, original := newTailTool(bash.workDir, nil, nil).Execute(t.Context(), params)
		require.Error(t, original)
		assert.NotContains(t, original.Error(), "running background processes")
		if path == "notes.txt" {
			_, current := newTailTool(bash.workDir, nil, service.Processes).Execute(t.Context(), params)
			require.Error(t, current)
			assert.Equal(t, original.Error(), current.Error())
		}
	}
}

func TestCancelProcessTool_UnknownIDListsRunningProcesses(t *testing.T) {
	service, db := newTestProcessServiceAt(t, t.TempDir())
	_, err := db.ExecContext(
		t.Context(),
		`INSERT INTO sessions (id, project_id, model, agent_type) VALUES (2, 1, 'm', 'build')`,
	)
	require.NoError(t, err)
	bash := newBashToolWithAccess(t.TempDir(), &shellProviderStub{}, service.Processes, nil, nil)
	otherBash := newBashToolWithAccess(t.TempDir(), &shellProviderStub{}, service.forSession(2), nil, nil)
	own := startProcessFactsCommand(t, bash, service, "sleep 30")
	foreign := startProcessFactsCommand(t, otherBash, service, "sleep 30")
	var first string
	for _, id := range []string{"bgp_unknown", foreign.ID} {
		params, err := json.Marshal(cancelProcessParams{ProcessID: id})
		require.NoError(t, err)
		_, err = newCancelProcessTool(service.Processes).Execute(t.Context(), params)
		require.Error(t, err)
		assert.Contains(
			t,
			err.Error(),
			"background process not found for this agent; this agent's running background processes:\n- process "+own.ID,
		)
		assert.NotContains(t, err.Error(), foreign.ID)
		if first == "" {
			first = err.Error()
		} else {
			assert.Equal(t, first, err.Error())
		}
	}
	_, err = service.Cancel(t.Context(), own.ID, sessionwire.ProcessIntentAgentCancelled)
	require.NoError(t, err)
	_, err = newCancelProcessTool(
		service.Processes,
	).Execute(t.Context(), json.RawMessage(`{"process_id":"bgp_unknown"}`))
	require.EqualError(
		t,
		err,
		"background process not found for this agent; this agent has no running background processes",
	)
}

func TestBashTool_BackgroundStartListsTheOthers(t *testing.T) {
	bash, service := newTestBashTool(t)
	params, err := json.Marshal(bashParams{Command: "sleep 30", Background: true})
	require.NoError(t, err)
	first, err := bash.Execute(tool.WithCallID(t.Context(), "first-start"), params)
	require.NoError(t, err)
	assert.NotContains(t, first.Output, "Other background processes")
	firstID, ok := first.Metadata[metaKeyProcessID].(string)
	require.True(t, ok)
	process, err := service.Store().GetProcess(t.Context(), firstID)
	require.NoError(t, err)
	assert.Equal(t, bash.backgroundedResult(process, false).Output, first.Output)
	second, err := bash.Execute(tool.WithCallID(t.Context(), "second-start"), params)
	require.NoError(t, err)
	paragraph := "Other background processes of this agent are still running; if this command repeats one of them, cancel one:\n"
	require.Contains(t, second.Output, paragraph)
	list := strings.SplitN(second.Output, paragraph, 2)[1]
	assert.Contains(t, list, "- process "+firstID+" (started ")
	assert.Contains(t, list, "): sleep 30; output file "+process.OutputPath)
	assert.NotContains(t, list, second.Metadata[metaKeyProcessID].(string))
	assert.Equal(t, 1, strings.Count(list, "- process "))
}

func TestBashTool_SlotLimitListsTheRunningProcesses(t *testing.T) {
	bash, service := newTestBashTool(t)
	var ids []string
	for range processsupervisor.BackgroundProcessLimit {
		process := startProcessFactsCommand(t, bash, service, "sleep 30")
		ids = append(ids, process.ID)
	}
	_, err := bash.Execute(
		tool.WithCallID(t.Context(), "slot-limit"),
		json.RawMessage(`{"command":"sleep 30","background":true}`),
	)
	require.Error(t, err)
	require.ErrorIs(t, err, processsupervisor.ErrSlotLimit)
	assert.Contains(t, err.Error(), "; this agent's running background processes:\n")
	assert.Equal(t, processsupervisor.BackgroundProcessLimit, strings.Count(err.Error(), "- process "))
	for _, id := range ids {
		assert.Contains(t, err.Error(), fmt.Sprintf("- process %s (started ", id))
	}
}
