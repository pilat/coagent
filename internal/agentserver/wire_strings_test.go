package agentserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAnswer_SurvivesBytesThatAreNotUTF8(t *testing.T) {
	server, _, token, ctx := controlFixture(t)
	message := &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_GetBranch{GetBranch: &agentv1.GetBranch{}},
	}
	pending := server.treeControl(1).requestAnswer(message)
	client := agentclient.New(socketTransport(t, server), token)
	err := client.Answer(ctx, &agentv1.AnswerRequest{
		RequestId: message.GetRequestId(),
		Error:     "error \xff",
		Path:      "path \xff",
		Branch:    "branch \xff",
		File:      &agentv1.FileContent{Content: []byte{0xff}},
		Previews: []*agentv1.ProcessPreview{{
			ProcessId: "process \xff",
			Text:      "preview \xff",
			Status:    "status \xff",
		}},
		Files:  []*agentv1.InspectedFile{{Refusal: "refusal \xff"}},
		Skills: []*agentv1.Skill{{Name: "skill \xff", Description: "description \xff"}},
	})
	require.NoError(t, err)
	require.EqualError(t, <-pending.done, "error \uFFFD")
	response := pending.response
	assert.Equal(t, "path \uFFFD", response.GetPath())
	assert.Equal(t, "branch \uFFFD", response.GetBranch())
	assert.Equal(t, []byte{0xff}, response.GetFile().GetContent())
	require.Len(t, response.GetPreviews(), 1)
	assert.Equal(t, "process \uFFFD", response.GetPreviews()[0].GetProcessId())
	assert.Equal(t, "preview \uFFFD", response.GetPreviews()[0].GetText())
	assert.Equal(t, "status \uFFFD", response.GetPreviews()[0].GetStatus())
	assert.Equal(t, "refusal \uFFFD", response.GetFiles()[0].GetRefusal())
	assert.Equal(t, "skill \uFFFD", response.GetSkills()[0].GetName())
	assert.Equal(t, "description \uFFFD", response.GetSkills()[0].GetDescription())
}

func TestReadPaths_SurviveBytesThatAreNotUTF8(t *testing.T) {
	store, _, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	record := sessionwire.FileReadRecord{Size: 1, Hash: "read-hash"}
	invalid := "/p/file\xff"
	valid := "/p/file\uFFFD"
	require.NoError(t, client.RecordRead(t.Context(), root, invalid, record))
	_, found, err := client.LookupRead(t.Context(), root, valid)
	require.NoError(t, err)
	require.False(t, found, "an invalid-byte path must not authorize its UTF-8 replacement")
	got, found, err := client.LookupRead(t.Context(), root, invalid)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, record, got)
	other := sessionwire.FileReadRecord{Size: 1, Hash: "other-hash"}
	require.NoError(t, client.RecordRead(t.Context(), root, valid, other))
	got, found, err = client.LookupRead(t.Context(), root, invalid)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, record, got)
	got, found, err = client.LookupRead(t.Context(), root, valid)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, other, got)
	got, found, err = store.LookupRead(t.Context(), root, valid)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, other, got, "valid paths must retain their exact ledger key")
}

func TestSkillPrompt_SurvivesBytesThatAreNotUTF8(t *testing.T) {
	owner := &protocolToolOwner{}
	server := New(&protocolStore{}, nil, nil, owner, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, 1))
	_, err := client.Spawn(t.Context(), sessionwire.SubagentSpawn{ParentID: 1, Prompt: "skill \xff"})
	require.NoError(t, err)
	calls := owner.recorded()
	require.Len(t, calls, 1)
	assert.Equal(t, "skill \uFFFD", calls[0].spawn.Prompt)
}

func TestReadConfig_SurvivesBytesThatAreNotUTF8(t *testing.T) {
	server := configurationProtocolServer(&protocolConfiguration{read: "document \xff"})
	server.OpenRun(2, grantModelChoice("m"))
	defer endRun(server, 2)
	server.openGrant(2, 1, "/config")
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, 2))
	document, err := client.ReadConfig(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, "document \uFFFD", document)
}
