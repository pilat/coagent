package localapi

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

const unknownID = 999999

// webTree is a root in its own project with one subagent that has a short conversation.
type webTree struct {
	dir         string
	root, child int64
}

func (f *apiFixture) webTree(t *testing.T) webTree {
	t.Helper()
	ctx := t.Context()
	tree := webTree{dir: t.TempDir()}
	project, err := f.store.GetOrCreateProject(ctx, tree.dir)
	require.NoError(t, err)
	tree.root, err = f.backend.CreateSession(ctx, project, "", "", "model", nil)
	require.NoError(t, err)
	tree.child, err = subagent.NewStore(f.db, f.store).Create(ctx, subagent.Create{
		ProjectID: project, ParentID: tree.root, RootID: tree.root, Model: "model",
		TaskCallID: "task-1", State: sessionwire.SubagentStateSpawned, InitialInput: "investigate",
	})
	require.NoError(t, err)
	for _, text := range []string{"one", "two", "three"} {
		_, err = f.store.Commit(ctx, sessionwire.Commit{
			SessionID: tree.child, Messages: []*transcript.Message{{Role: llmwire.RoleAssistant, Content: text}},
		})
		require.NoError(t, err)
	}
	return tree
}

// appClient serves owner as a project-scoped app over the authenticated socket.
func (f *apiFixture) appClient(t *testing.T, owner string, projects ...string) *connect.Client {
	t.Helper()
	for i := range f.entries {
		if f.entries[i].ID == owner {
			f.entries[i].Control = f.factory.ForApp(owner, projects)
		}
	}
	h := f.start(t)
	return h.client(t, "Bearer "+f.tokens[owner])
}

type rootRead struct {
	name string
	call func(context.Context, int64) error
}

func rootReads(conn *connect.Client) []rootRead {
	sessions := coagentv1connect.NewSessionServiceClient(conn)
	outputs := coagentv1connect.NewOutputServiceClient(conn)
	discovery := coagentv1connect.NewDiscoveryServiceClient(conn)
	return []rootRead{
		{"GetOutputFile", func(ctx context.Context, id int64) error {
			_, err := outputs.GetOutputFile(
				ctx,
				&coagentv1.GetOutputFileRequest{SessionId: id, OutputId: 1, MaxBytes: 1},
			)
			return err
		}},
		{"ListSubagents", func(ctx context.Context, id int64) error {
			_, err := sessions.ListSubagents(ctx, &coagentv1.ListSubagentsRequest{SessionId: id})
			return err
		}},
		{"GetSessionStatus", func(ctx context.Context, id int64) error {
			_, err := sessions.GetSessionStatus(ctx, &coagentv1.GetSessionStatusRequest{SessionId: id})
			return err
		}},
		{"ListInputs", func(ctx context.Context, id int64) error {
			_, err := sessions.ListInputs(ctx, &coagentv1.ListInputsRequest{SessionId: id, Limit: 10})
			return err
		}},
		{name: "ListBackgroundProcesses", call: func(ctx context.Context, id int64) error {
			_, err := sessions.ListBackgroundProcesses(
				ctx,
				&coagentv1.ListBackgroundProcessesRequest{SessionId: id, Limit: 10},
			)
			return err
		}},
		{name: "GetBackgroundProcessOutput", call: func(ctx context.Context, id int64) error {
			_, err := sessions.GetBackgroundProcessOutput(ctx, &coagentv1.GetBackgroundProcessOutputRequest{
				SessionId: id, ProcessId: "bgp_test", MaxBytes: 1024,
			})
			return err
		}},
		{name: "GetToolCall", call: func(ctx context.Context, id int64) error {
			_, err := sessions.GetToolCall(ctx, &coagentv1.GetToolCallRequest{
				SessionId: id, ToolCallId: "call-1", MaxBytes: 1024,
			})
			return err
		}},
		{"ListCommands", func(ctx context.Context, id int64) error {
			_, err := discovery.ListCommands(ctx, &coagentv1.ListCommandsRequest{SessionId: id})
			return err
		}},
		{"ListOutput newest", func(ctx context.Context, id int64) error {
			_, err := outputs.ListOutput(ctx, &coagentv1.ListOutputRequest{SessionId: id, Limit: 10, Newest: true})
			return err
		}},
		{"ListOutput before", func(ctx context.Context, id int64) error {
			_, err := outputs.ListOutput(ctx, &coagentv1.ListOutputRequest{SessionId: id, Limit: 10, BeforeId: 1 << 40})
			return err
		}},
	}
}

func refusalMessage(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	refused, ok := errors.AsType[*connect.Error](err)
	require.True(t, ok, "%v", err)
	return refused.Message()
}

// An app reading a root outside its project scope, or a subagent of one, learns nothing: the refusal reads
// exactly as for an id that does not exist. Inside its scope it reads the whole tree.
func TestWebReads_AppScopeHidesForeignTreesAsUnknown(t *testing.T) {
	f := newAPIFixture(t)
	inside, outside := f.webTree(t), f.webTree(t)
	app := f.appClient(t, "beta", inside.dir)
	ctx := t.Context()

	for _, read := range rootReads(app) {
		unknown := refusalMessage(t, read.call(ctx, unknownID))
		foreign := refusalMessage(t, read.call(ctx, outside.root))
		assert.Equal(t, strings.ReplaceAll(unknown, strconv.Itoa(unknownID), strconv.FormatInt(outside.root, 10)),
			foreign, "%s: a foreign root reads as unknown", read.name)
		if read.name != "ListCommands" {
			require.NoError(t, read.call(ctx, inside.root), "%s inside the app's scope", read.name)
		}
	}

	sessions := coagentv1connect.NewSessionServiceClient(app)
	messages := func(id int64) error {
		_, err := sessions.ListSubagentMessages(ctx, &coagentv1.ListSubagentMessagesRequest{SubagentId: id, Limit: 10})
		return err
	}
	unknown := refusalMessage(t, messages(unknownID))
	for _, id := range []int64{outside.child, outside.root, inside.root} {
		assert.Equal(t, strings.ReplaceAll(unknown, strconv.Itoa(unknownID), strconv.FormatInt(id, 10)),
			refusalMessage(t, messages(id)), "subagent %d reads as unknown", id)
	}
	require.NoError(t, messages(inside.child))
	listed, err := sessions.ListSubagents(ctx, &coagentv1.ListSubagentsRequest{SessionId: inside.root})
	require.NoError(t, err)
	require.Len(t, listed.GetSubagents(), 1)
	assert.Equal(t, inside.child, listed.GetSubagents()[0].GetSessionId())

	roots, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{})
	require.NoError(t, err)
	require.Len(t, roots.GetSessions(), 1, "the session list holds only roots in the app's scope")
	assert.Equal(t, inside.root, roots.GetSessions()[0].GetId())

	discovery := coagentv1connect.NewDiscoveryServiceClient(app)
	for _, temporary := range []bool{false, true} {
		_, err := discovery.CreateProject(ctx, &coagentv1.CreateProjectRequest{Name: "p", Temporary: temporary})
		assert.Equal(t, "an app cannot create projects", refusalMessage(t, err), "temporary=%v", temporary)
	}
}

func TestWebReads_OperatorReadsEveryTree(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	first, second := f.webTree(t), f.webTree(t)
	f.backend.status = controllerapi.SessionStatusInfo{PromptTokens: 7, CostUSD: 0.5}
	conn := inProcessClient(t, f, "alpha")
	ctx := t.Context()
	for _, read := range rootReads(conn) {
		if read.name == "ListCommands" {
			continue // Operator discovery is mapped against a stub in TestWebReads_ListCommandsServesTheTable.
		}
		for _, root := range []int64{first.root, second.root} {
			require.NoError(t, read.call(ctx, root), "%s for root %d", read.name, root)
		}
	}
	sessions := coagentv1connect.NewSessionServiceClient(conn)
	status, err := sessions.GetSessionStatus(ctx, &coagentv1.GetSessionStatusRequest{SessionId: second.root})
	require.NoError(t, err)
	assert.Equal(t, second.root, status.GetSessionId())
	assert.EqualValues(t, 7, status.GetPromptTokens())
	listed, err := sessions.ListSubagents(ctx, &coagentv1.ListSubagentsRequest{SessionId: second.root})
	require.NoError(t, err)
	require.Len(t, listed.GetSubagents(), 1)
	row := listed.GetSubagents()[0]
	assert.Equal(t, coagentv1.SubagentState_SUBAGENT_STATE_RUNNING, row.GetState())
	require.Len(t, row.GetRounds(), 1)
	assert.Equal(t, coagentv1.SubagentRoundStart_SUBAGENT_ROUND_START_SPAWN, row.GetRounds()[0].GetStart())
	assert.Equal(t, coagentv1.SubagentRoundEnd_SUBAGENT_ROUND_END_OPEN, row.GetRounds()[0].GetEnd())
	assert.False(t, row.GetRounds()[0].GetReconstructed())
	assert.NotNil(t, row.GetRounds()[0].GetStartedAt())

	_, err = sessions.ListSubagents(ctx, &coagentv1.ListSubagentsRequest{SessionId: second.child})
	assert.Equal(t, "session "+strconv.FormatInt(second.child, 10)+" is not a root session", refusalMessage(t, err))
}

func TestWebReads_ListSubagentsReadsLegacyNullModelAsEmpty(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	tree := f.webTree(t)
	ctx := t.Context()
	_, err := f.db.ExecContext(ctx, `UPDATE sessions SET model = NULL WHERE id = ?`, tree.child)
	require.NoError(t, err)

	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	listed, err := sessions.ListSubagents(ctx, &coagentv1.ListSubagentsRequest{SessionId: tree.root})
	require.NoError(t, err)
	require.Len(t, listed.GetSubagents(), 1)
	assert.Equal(t, tree.child, listed.GetSubagents()[0].GetSessionId())
	assert.Empty(t, listed.GetSubagents()[0].GetModel())
}

func TestWebReads_ListOutputPagesBackwardsAndForwardStaysUnchanged(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	var appended []int64
	for i := range 5 {
		appended = append(appended, f.append(t, id, "row "+strconv.Itoa(i)))
	}
	client := coagentv1connect.NewOutputServiceClient(inProcessClient(t, f, "alpha"))
	control := f.factory.ForManager("alpha").(controllerapi.ChatFocusController)
	all, err := control.ChatOutputs(t.Context(), "", id, 0, 100)
	require.NoError(t, err)
	require.Len(t, all, 6, "the opened row and five messages")

	ids := func(rows []*coagentv1.OutputRow) []int64 {
		out := make([]int64, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.GetId())
		}
		return out
	}
	page, err := client.ListOutput(t.Context(), &coagentv1.ListOutputRequest{SessionId: id, Limit: 2, Newest: true})
	require.NoError(t, err)
	assert.Equal(t, appended[3:], ids(page.GetRows()), "the newest rows, oldest first")
	assert.True(t, page.GetHasMore())
	assert.Equal(t, coagentv1.OutputKind_OUTPUT_KIND_NOTICE, page.GetRows()[0].GetKind())
	assert.NotNil(t, page.GetRows()[0].GetCreatedAt())
	page, err = client.ListOutput(t.Context(), &coagentv1.ListOutputRequest{
		SessionId: id, Limit: 3, BeforeId: page.GetRows()[0].GetId(),
	})
	require.NoError(t, err)
	assert.Equal(t, appended[:3], ids(page.GetRows()))
	assert.True(t, page.GetHasMore(), "the opened row is still below")
	page, err = client.ListOutput(t.Context(), &coagentv1.ListOutputRequest{
		SessionId: id, Limit: 3, BeforeId: appended[0],
	})
	require.NoError(t, err)
	assert.Equal(t, []int64{all[0].ID}, ids(page.GetRows()))
	assert.False(t, page.GetHasMore(), "the first page backwards ends the log")

	forward, err := client.ListOutput(
		t.Context(),
		&coagentv1.ListOutputRequest{SessionId: id, AfterId: all[0].ID, Limit: 4},
	)
	require.NoError(t, err)
	assert.Equal(t, appended[:4], ids(forward.GetRows()), "forward paging still reads above after_id")
	assert.True(t, forward.GetHasMore())
	forward, err = client.ListOutput(
		t.Context(),
		&coagentv1.ListOutputRequest{SessionId: id, AfterId: appended[3], Limit: 4},
	)
	require.NoError(t, err)
	assert.Equal(t, appended[4:], ids(forward.GetRows()))
	assert.False(t, forward.GetHasMore())

	for _, req := range []*coagentv1.ListOutputRequest{
		{SessionId: id, Limit: 2, Newest: true, AfterId: 1},
		{SessionId: id, Limit: 2, Newest: true, BeforeId: appended[2]},
		{SessionId: id, Limit: 2, BeforeId: -1},
	} {
		_, err := client.ListOutput(t.Context(), req)
		require.Error(t, err)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "%v", req)
	}
}

func TestWebReads_ListInputsPagesBackwardsThroughSentInput(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	ctx := t.Context()
	var sent []int64
	for i, key := range []string{"user:alpha:k1", "user:legacy", ""} {
		queued, err := f.store.Enqueue(ctx, sessionstore.Input{
			SessionID: id, Source: sessionwire.InputSourceUser, Content: "input " + strconv.Itoa(i), DeliveryKey: key,
		})
		require.NoError(t, err)
		sent = append(sent, queued.Input.ID)
	}
	_, err := f.store.Enqueue(ctx, sessionstore.Input{
		SessionID: id, Source: sessionwire.InputSourceCallResult, Content: "a call result",
		Attributes: map[string]any{"call_id": "c", "tool_id": "task"}, DeliveryKey: "task:9:1",
	})
	require.NoError(t, err)
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))

	page, err := sessions.ListInputs(ctx, &coagentv1.ListInputsRequest{SessionId: id, Limit: 2})
	require.NoError(t, err)
	require.Len(t, page.GetInputs(), 2, "a call result is not sent input")
	assert.Equal(t, sent[1], page.GetInputs()[0].GetId())
	assert.Equal(t, sent[2], page.GetInputs()[1].GetId())
	assert.True(t, page.GetHasMore())
	assert.Equal(t, coagentv1.InputSender_INPUT_SENDER_HUMAN, page.GetInputs()[0].GetSender())
	assert.Empty(t, page.GetInputs()[0].GetSenderId(), "a legacy key names no author")
	assert.Equal(t, coagentv1.InputState_INPUT_STATE_PENDING, page.GetInputs()[1].GetState())

	page, err = sessions.ListInputs(ctx, &coagentv1.ListInputsRequest{SessionId: id, Limit: 2, BeforeId: sent[1]})
	require.NoError(t, err)
	require.Len(t, page.GetInputs(), 1)
	assert.Equal(t, sent[0], page.GetInputs()[0].GetId())
	assert.Equal(t, "alpha", page.GetInputs()[0].GetSenderId())
	assert.Equal(t, "input 0", page.GetInputs()[0].GetText())
	assert.False(t, page.GetHasMore())

	for _, req := range []*coagentv1.ListInputsRequest{
		{SessionId: id, Limit: 0}, {SessionId: id, Limit: 101}, {SessionId: id, Limit: 1, BeforeId: -1},
	} {
		_, err := sessions.ListInputs(ctx, req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "%v", req)
	}
}

func TestWebReads_ListSubagentMessagesPagesBackwards(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	tree := f.webTree(t)
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	ctx := t.Context()

	page, err := sessions.ListSubagentMessages(ctx, &coagentv1.ListSubagentMessagesRequest{
		SubagentId: tree.child, Limit: 2,
	})
	require.NoError(t, err)
	require.Len(t, page.GetMessages(), 2)
	assert.Equal(
		t,
		[]string{"two", "three"},
		[]string{page.GetMessages()[0].GetText(), page.GetMessages()[1].GetText()},
	)
	assert.True(t, page.GetHasMore())
	assert.Equal(t, coagentv1.SubagentMessageRole_SUBAGENT_MESSAGE_ROLE_ASSISTANT, page.GetMessages()[0].GetRole())
	assert.EqualValues(t, 1, page.GetMessages()[0].GetRound())

	page, err = sessions.ListSubagentMessages(ctx, &coagentv1.ListSubagentMessagesRequest{
		SubagentId: tree.child, Limit: 2, BeforeId: page.GetMessages()[0].GetId(),
	})
	require.NoError(t, err)
	require.Len(t, page.GetMessages(), 1)
	assert.Equal(t, "one", page.GetMessages()[0].GetText())
	assert.False(t, page.GetHasMore())

	for _, req := range []*coagentv1.ListSubagentMessagesRequest{
		{SubagentId: tree.child, Limit: 0}, {SubagentId: tree.child, Limit: 1, BeforeId: -1},
	} {
		_, err := sessions.ListSubagentMessages(ctx, req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "%v", req)
	}
}

func TestWebReads_ListSessionsPagesByActivityAndID(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	var roots []int64
	for range 3 {
		roots = append(roots, inProcessRoot(t, f, "alpha"))
		time.Sleep(10 * time.Millisecond) // distinct activity times keep the order unambiguous
	}
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	ctx := t.Context()

	all, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{})
	require.NoError(t, err)
	require.Len(t, all.GetSessions(), 3)
	assert.False(t, all.GetHasMore(), "no limit lists every live root")
	assert.Equal(t, roots[2], all.GetSessions()[0].GetId(), "newest activity first")

	page, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{Limit: 2})
	require.NoError(t, err)
	require.Len(t, page.GetSessions(), 2)
	assert.True(t, page.GetHasMore())
	last := page.GetSessions()[1]
	require.NotNil(t, last.GetLastActivity())
	assert.NotNil(t, last.GetLatestOutput(), "a root's opened row is its preview")

	next, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{
		Limit: 2, BeforeActivity: last.GetLastActivity(), BeforeId: last.GetId(),
	})
	require.NoError(t, err)
	require.Len(t, next.GetSessions(), 1)
	assert.Equal(t, roots[0], next.GetSessions()[0].GetId())
	assert.False(t, next.GetHasMore())

	beyond, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{
		BeforeActivity: timestamppb.New(time.Unix(0, 0)), BeforeId: 1,
	})
	require.NoError(t, err)
	assert.Empty(t, beyond.GetSessions())

	_, err = sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{Limit: -1})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// A root in a coagent-created worktree is listed under the project registered at its repository, named by its
// worktree; it keeps its own project when none is registered there or when the daemon did not attest the worktree.
func TestWebReads_ListSessionsListsWorktreeRootsUnderTheirRepository(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	ctx := t.Context()
	repo, worktrees := filepath.Join(t.TempDir(), "coagent"), t.TempDir()
	_, err := f.store.GetOrCreateProject(ctx, repo)
	require.NoError(t, err)
	root := func(dir, name string, attrs map[string]any) int64 {
		project, err := f.store.GetOrCreateNamedProject(ctx, filepath.Join(worktrees, dir), name)
		require.NoError(t, err)
		id, err := f.backend.CreateSession(ctx, project, "", "", "model", attrs)
		require.NoError(t, err)
		return id
	}
	attested := func(repoRoot string) map[string]any {
		return map[string]any{
			"repo_root": repoRoot, controllerapi.SessionAttributeWorktreeOrigin: controllerapi.WorktreeOriginController,
		}
	}
	listed := root("coagent-0d5355a4/depcheck", "coagent-0d5355a4/depcheck", attested(repo))
	orphan := root("gone-1a2b3c4d/fix", "gone-1a2b3c4d/fix", attested(filepath.Join(t.TempDir(), "gone")))
	unattested := root("coagent-0d5355a4/manual", "coagent-0d5355a4/manual", map[string]any{"repo_root": repo})

	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	response, err := sessions.ListSessions(ctx, &coagentv1.ListSessionsRequest{})
	require.NoError(t, err)
	type row struct{ name, project, worktree, workDir, projectDir string }
	got := map[int64]row{}
	for _, session := range response.GetSessions() {
		got[session.GetId()] = row{
			name: session.GetName(), project: session.GetProjectName(), worktree: session.GetWorktreeName(),
			workDir: session.GetWorkDir(), projectDir: session.GetProjectWorkDir(),
		}
	}
	assert.Equal(t, map[int64]row{
		listed: {
			name: "coagent-0d5355a4/depcheck", project: "coagent", worktree: "depcheck",
			workDir: filepath.Join(worktrees, "coagent-0d5355a4", "depcheck"), projectDir: repo,
		},
		orphan: {
			name: "gone-1a2b3c4d/fix", project: "gone-1a2b3c4d/fix", worktree: "fix",
			workDir:    filepath.Join(worktrees, "gone-1a2b3c4d", "fix"),
			projectDir: filepath.Join(worktrees, "gone-1a2b3c4d", "fix"),
		},
		unattested: {
			name: "coagent-0d5355a4/manual", project: "coagent-0d5355a4/manual",
			workDir:    filepath.Join(worktrees, "coagent-0d5355a4", "manual"),
			projectDir: filepath.Join(worktrees, "coagent-0d5355a4", "manual"),
		},
	}, got, "name and work_dir stay the worktree's own; only the listing project moves")
}

func TestWebReads_ListCommandsServesTheTable(t *testing.T) {
	t.Parallel()
	stub := &discoveryStub{skills: []controllerapi.ConfigSkillInfo{{Name: "build", Description: "Build it"}}}
	transport, err := NewInProcess(t.Context(), apiStubFactory{control: stub}).Transport("alpha")
	require.NoError(t, err)
	client := coagentv1connect.NewDiscoveryServiceClient(connect.NewClient(transport))
	response, err := client.ListCommands(t.Context(), &coagentv1.ListCommandsRequest{SessionId: 42})
	require.NoError(t, err)
	assert.EqualValues(t, 42, stub.skillID, "the skills read carries the root's authorization")
	require.Len(t, response.GetCommands(), len(controllerapi.SessionCommands))
	for i, command := range controllerapi.SessionCommands {
		got := response.GetCommands()[i]
		assert.Equal(t, command.Name, got.GetText())
		assert.Equal(t, command.ArgumentHint, got.GetArgumentHint())
		assert.Equal(t, command.Description, got.GetDescription())
		assert.Equal(t, command.Arguments, got.GetTakesArguments())
		assert.Equal(t, command.ReadOnly, got.GetReadOnly())
		assert.Equal(t, command.Immediate, got.GetImmediate())
	}
	require.Len(t, response.GetSkills(), 1)
	assert.Equal(t, "/skill build", response.GetSkills()[0].GetText())
	assert.True(t, response.GetSkills()[0].GetTakesArguments())

	created, err := client.CreateProject(t.Context(), &coagentv1.CreateProjectRequest{Temporary: true})
	require.NoError(t, err)
	assert.True(t, stub.temporary, "the temporary flag reaches the controller")
	assert.Empty(t, created.GetName())
}

func TestWebReads_GetSessionStatusLabelsEachPartSource(t *testing.T) {
	t.Parallel()
	remembered := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name  string
		usage controllerapi.ContextUsageInfo
		want  map[coagentv1.ContextPartKind]coagentv1.ContextPartSource
	}{
		{
			name: "live",
			usage: controllerapi.ContextUsageInfo{Live: true, Parts: map[string]int{
				controllerapi.ContextPartSystemPrompt: 1, controllerapi.ContextPartUser: 2,
			}},
			want: map[coagentv1.ContextPartKind]coagentv1.ContextPartSource{
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_SYSTEM_PROMPT: coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_LIVE,
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_USER_MESSAGES: coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_LIVE,
			},
		},
		{
			name: "remembered",
			usage: controllerapi.ContextUsageInfo{RememberedAt: &remembered, Parts: map[string]int{
				controllerapi.ContextPartTools: 1, controllerapi.ContextPartToolResults: 2,
			}},
			want: map[coagentv1.ContextPartKind]coagentv1.ContextPartSource{
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_TOOL_DEFINITIONS: coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMEMBERED,
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_TOOL_RESULTS:     coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_STORED,
			},
		},
		{
			name: "never remembered",
			usage: controllerapi.ContextUsageInfo{Parts: map[string]int{
				controllerapi.ContextPartRemainder: 5, controllerapi.ContextPartAssistant: 2,
			}},
			want: map[coagentv1.ContextPartKind]coagentv1.ContextPartSource{
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_UNMEASURED_OVERHEAD: coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMAINDER,
				coagentv1.ContextPartKind_CONTEXT_PART_KIND_ASSISTANT_MESSAGES:  coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_STORED,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			usage := contextUsage(&tt.usage)
			got := map[coagentv1.ContextPartKind]coagentv1.ContextPartSource{}
			for i, part := range usage.GetParts() {
				got[part.GetKind()] = part.GetSource()
				if i > 0 {
					assert.Less(t, usage.GetParts()[i-1].GetKind(), part.GetKind(), "parts keep a stable order")
				}
				if part.GetSource() == coagentv1.ContextPartSource_CONTEXT_PART_SOURCE_REMEMBERED {
					assert.Equal(t, remembered, part.GetRememberedAt().AsTime())
				}
			}
			assert.Equal(t, tt.want, got)
		})
	}
	assert.Nil(t, contextUsage(nil), "no context figure without a measurement or parts")
}
